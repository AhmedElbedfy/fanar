package expiry

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fanar/internal/checks"
	"fanar/internal/core"
	"fanar/internal/snmp"
)

func setup(t *testing.T, path string) (*Watch, *[]core.Event, *core.Config) {
	c := core.DefaultConfig()
	c.Devices = []core.Device{
		{ID: "fw", Name: "HQ firewall", Addr: "192.0.2.1", TCP: []int{443, 22}, HTTP: "https://192.0.2.1:10443/"},
		{ID: "sw", Name: "Switch", Addr: "192.0.2.2", Dates: []core.Due{{ID: "d1", What: "Support contract", On: "2027-01-10"}}},
	}
	if err := c.Clean(); err != nil {
		t.Fatal(err)
	}
	w := New(path)
	var evs []core.Event
	w.Report = func(ev core.Event, alert bool) { evs = append(evs, ev) }
	w.Read = func(host string, port int, sni string, _ time.Duration) (checks.Cert, error) {
		if port == 10443 {
			return checks.Cert{}, errors.New("refused")
		}
		return checks.Cert{Subject: host, Issuer: host, NotAfter: time.Date(2027, 1, 2, 0, 0, 0, 0, time.Local).Unix(), SelfSigned: true}, nil
	}
	w.Licenses = func() map[string][]snmp.License {
		return map[string][]snmp.License{"fw": {{Name: "Webfilter", Expires: time.Date(2027, 6, 1, 0, 0, 0, 0, time.Local).Unix()}, {Name: "Firmware"}}}
	}
	w.Sync(c)
	return w, &evs, c
}

func TestItemsAndStages(t *testing.T) {
	path := filepath.Join(t.TempDir(), "expiry.json")
	w, evs, c := setup(t, path)
	w.Scan()
	items, checked := w.Items()
	if checked == 0 || len(items) != 4 {
		t.Fatalf("items: %+v", items)
	}
	if items[0].What != "Certificate on 192.0.2.1:443" || items[0].Detail != "for 192.0.2.1, self-signed" || items[1].Kind != Date || items[2].What != "Webfilter license" || items[3].Error != "refused" {
		t.Errorf("order or words: %+v", items)
	}

	// 40 days before the certificate: nothing. Then the 30-day, 7-day and expired alerts, once each.
	w.Review(time.Date(2026, 11, 23, 9, 0, 0, 0, time.Local))
	if len(*evs) != 0 {
		t.Fatalf("too early: %+v", *evs)
	}
	day := time.Date(2026, 12, 5, 9, 0, 0, 0, time.Local)
	w.Review(day)
	w.Review(day.Add(time.Hour))
	if len(*evs) != 1 || !strings.HasPrefix((*evs)[0].Reason, "expires in 27 days") {
		t.Fatalf("30 days: %+v", *evs)
	}
	w.Review(time.Date(2026, 12, 28, 9, 0, 0, 0, time.Local))
	w.Review(time.Date(2027, 1, 3, 9, 0, 0, 0, time.Local))
	w.Review(time.Date(2027, 1, 3, 10, 0, 0, 0, time.Local))
	// cert at 7 days and support at 30, then cert expired and support at 7.
	if n := len(*evs); n != 5 || (*evs)[3].Reason != "expired on 2 Jan 2027" || (*evs)[3].Dev != "fw" || (*evs)[4].What != "Support contract" {
		t.Fatalf("stages: %+v", *evs)
	}

	// After a restart, nothing is sent twice.
	w2, evs2, _ := setup(t, path)
	w2.Scan()
	w2.Review(time.Date(2027, 1, 3, 11, 0, 0, 0, time.Local))
	if len(*evs2) != 0 {
		t.Errorf("sent again after a restart: %+v", *evs2)
	}
	// A renewed date starts again.
	c.Devices[1].Dates[0].On = "2027-12-10"
	w2.Sync(c)
	w2.Review(time.Date(2027, 11, 20, 9, 0, 0, 0, time.Local))
	if n := len(*evs2); n != 2 || (*evs2)[1].What != "Support contract" || (*evs2)[1].Reason != "expires in 19 days (10 Dec 2027)" {
		t.Errorf("renewed: %+v", *evs2)
	}
}

func TestWords(t *testing.T) {
	now := time.Date(2026, 12, 19, 9, 0, 0, 0, time.Local)
	for exp, want := range map[time.Time]string{
		now.Add(3 * time.Hour):       "expires today (12:00)",
		now.Add(30 * time.Hour):      "expires tomorrow (20 Dec 2026)",
		now.Add(-time.Hour):          "expired on 19 Dec 2026",
		now.Add(40 * 24 * time.Hour): "expires in 40 days (28 Jan 2027)",
	} {
		if got := Words(exp.Unix(), now); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestWarrantyIsARenewal(t *testing.T) {
	w, _, c := setup(t, filepath.Join(t.TempDir(), "expiry.json"))
	c.Devices[1].Asset = core.Asset{Serial: "FOC1234X0AB", Warranty: "2027-02-01"}
	if err := c.Clean(); err != nil {
		t.Fatal(err)
	}
	w.Sync(c)
	items, _ := w.Items()
	found := false
	for _, it := range items {
		if it.Kind == Warranty && it.Dev == "sw" && time.Unix(it.Expires, 0).Format("2006-01-02") == "2027-02-01" {
			found = true
		}
	}
	if !found {
		t.Errorf("no warranty item: %+v", items)
	}
	c.Devices[1].Asset.Warranty = "next year"
	if c.Clean() == nil {
		t.Error("a bad warranty date was accepted")
	}
}
