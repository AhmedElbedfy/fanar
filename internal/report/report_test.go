package report

import (
	"bytes"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"fanar/internal/core"
	"fanar/internal/incident"
)

func source(t *testing.T, now time.Time) (Source, int64, int64) {
	from, to := Period(now, 7)
	c := core.DefaultConfig()
	c.Zones = []core.Zone{{ID: "z", Map: "main", Label: "Branch 7", X: 0, Y: 0, W: 100, H: 100}}
	at := func(x float64) map[string][2]float64 { return map[string][2]float64{"main": {x, 10}} }
	c.Devices = []core.Device{
		{ID: "fw", Name: "Branch 7 FW", Addr: "192.0.2.1", Ping: true, Pos: at(10), Wans: []core.Wan{{ID: "w1", Name: "WAN1", Addr: "198.51.100.1"}}},
		{ID: "sw", Name: "Branch 7 SW", Addr: "192.0.2.2", Ping: true, Pos: at(20)},
		{ID: "srv", Name: "Mail server", Addr: "192.0.2.10", Ping: true, Pos: at(500)},
		{ID: "new", Name: "Not checked", Addr: "192.0.2.11", Ping: true, Pos: at(600)},
	}
	if err := c.Clean(); err != nil {
		t.Fatal(err)
	}
	h := int64(3600)
	evs := []core.Event{
		{T: from - 2*h, Kind: "dev", Dev: "fw", To: "down"},           // began before the period
		{T: from + h, Kind: "dev", Dev: "fw", From: "down", To: "up"}, // counts from the start: 1 h
		{T: from + 30*h, Kind: "dev", Dev: "fw", From: "up", To: "down"},
		{T: from + 30*h + 600, Kind: "dev", Dev: "fw", From: "down", To: "up"}, // 10 min
		{T: from + 50*h, Kind: "dev", Dev: "sw", From: "up", To: "down", Maint: true},
		{T: from + 51*h, Kind: "dev", Dev: "sw", From: "down", To: "up", Maint: true}, // maintenance: not an outage
		{T: to - h, Kind: "dev", Dev: "srv", From: "up", To: "down"},                  // still down at the end: 1 h
		{T: to + h, Kind: "dev", Dev: "srv", From: "down", To: "up"},
	}
	return Source{
		Config: func() core.Config { return *c },
		Totals: func(f, tt int64) map[string][3]uint64 {
			if f != from || tt != to {
				t.Errorf("totals asked for %d..%d", f, tt)
			}
			return map[string][3]uint64{"fw": {10000, 80, 90}, "sw": {10000, 0, 0}, "srv": {10000, 7, 7}}
		},
		Events: func() []core.Event { return evs },
		ISP:    func(dev, wan string, f int64) (float64, float64) { return 99.5, 2.25 },
	}, from, to
}

func TestBuild(t *testing.T) {
	now := time.Date(2026, 12, 20, 9, 0, 0, 0, time.Local)
	src, from, to := source(t, now)
	r := Build(src, from, to)
	if r.Days != 7 || r.Devices != 3 || r.Outages != 3 || r.DownSec != 3600+600+3600 {
		t.Fatalf("totals: %+v", r)
	}
	if len(r.Areas) != 2 || r.Areas[0].Name != "Branch 7" || r.Areas[1].Name != Other || r.Areas[0].Up != 99.6 {
		t.Fatalf("areas: %+v", r.Areas)
	}
	fw := r.Areas[0].Rows[0]
	if fw.ID != "fw" || fw.Outages != 2 || fw.Longest != 3600 || fw.Up != 99.2 {
		t.Errorf("fw: %+v", fw)
	}
	if r.Worst[0].ID != "fw" || !r.Worst[1].StillOut || len(r.Worst) != 2 {
		t.Errorf("worst: %+v", r.Worst)
	}
	if len(r.Links) != 1 || r.Links[0].Loss != 2.25 {
		t.Errorf("links: %+v", r.Links)
	}
	txt := Text(r)
	for _, want := range []string{"Uptime report, 13 to 19 Dec 2026", "3 devices, 99.71% up on average, 3 outages", "- Branch 7 FW (Branch 7): 99.2%, 2 outages", "Mail server: 99.93%, 1 outages, 1 h 0 min down, still down", "Branch 7 FW WAN1 2.25% lost"} {
		if !strings.Contains(txt, want) {
			t.Errorf("text lacks %q:\n%s", want, txt)
		}
	}
}

func TestPDFIsWellFormed(t *testing.T) {
	now := time.Date(2026, 12, 20, 9, 0, 0, 0, time.Local)
	src, from, to := source(t, now)
	r := Build(src, from, to)
	for i := range 60 { // enough rows for a second page
		r.Areas[1].Rows = append(r.Areas[1].Rows, Row{Name: fmt.Sprintf("Device (%d) \\ فرع", i), Up: 100})
	}
	b := PDF(r)
	if !bytes.HasPrefix(b, []byte("%PDF-1.4")) || !bytes.HasSuffix(b, []byte("%%EOF\n")) {
		t.Fatal("not a PDF")
	}
	// Every xref entry points at its object.
	x := bytes.LastIndex(b, []byte("startxref\n"))
	start, _ := strconv.Atoi(strings.Fields(string(b[x+10:]))[0])
	lines := strings.Split(string(b[start:]), "\n")
	n, _ := strconv.Atoi(strings.Fields(lines[1])[1])
	for i := 1; i < n; i++ {
		off, _ := strconv.Atoi(lines[2+i][:10])
		if !bytes.HasPrefix(b[off:], []byte(strconv.Itoa(i)+" 0 obj")) {
			t.Fatalf("object %d is not at %d", i, off)
		}
	}
	if !regexp.MustCompile(`/Count 2 `).Match(b) {
		t.Error("expected two pages")
	}
	if !bytes.Contains(b, []byte(`Device \(3\) \\ ???`)) {
		t.Error("brackets, backslashes and other letters are not escaped")
	}
	// Stream lengths match.
	for _, m := range regexp.MustCompile(`(?s)/Length (\d+) >>\nstream\n(.*?)\nendstream`).FindAllSubmatch(b, -1) {
		if l, _ := strconv.Atoi(string(m[1])); l != len(m[2]) {
			t.Errorf("length %d, stream %d", l, len(m[2]))
		}
	}
}

func TestWeeklyOnce(t *testing.T) {
	now := time.Date(2026, 12, 20, 9, 30, 0, 0, time.Local) // a Sunday
	src, _, _ := source(t, now)
	base := src.Config
	src.Config = func() core.Config {
		c := base()
		c.Settings.ReportOn, c.Settings.ReportDay, c.Settings.ReportHour = true, 0, 8
		return c
	}
	src.Totals = func(int64, int64) map[string][3]uint64 { return nil }
	path := filepath.Join(t.TempDir(), "report.json")
	var got []string
	w := NewWeekly(path, src, func(title, text, file string, pdf []byte) { got = append(got, title+"|"+file) })
	w.now = func() time.Time { return now }
	if !w.Check() || w.Check() {
		t.Fatal("sent not once")
	}
	if got[0] != "Uptime report, 13 to 19 Dec 2026|fanar-uptime-2026-12-19.pdf" {
		t.Errorf("sent %v", got)
	}
	w2 := NewWeekly(path, src, func(string, string, string, []byte) { t.Error("sent again after a restart") })
	w2.now = func() time.Time { return now.Add(time.Hour) }
	w2.Check()
	w2.now = func() time.Time { return now.AddDate(0, 0, 7).Add(-2 * time.Hour) } // next Sunday, 07:30
	w2.Check()
	w3 := NewWeekly(path, src, func(string, string, string, []byte) { got = append(got, "next") })
	w3.now = func() time.Time { return now.AddDate(0, 0, 7) }
	if !w3.Check() || got[len(got)-1] != "next" {
		t.Error("next week not sent")
	}
	if PctText(99.999) != "99.99%" || PctText(100) != "100%" || PctText(-1) != "no data" || PctText(98.5) != "98.5%" {
		t.Error("PctText")
	}
}

func TestNotesInReport(t *testing.T) {
	now := time.Date(2026, 12, 20, 9, 0, 0, 0, time.Local)
	src, from, to := source(t, now)
	src.Notes = func(f int64) []incident.Outage {
		return []incident.Outage{
			{Dev: "fw", Start: from + 30*3600, Name: "old name", Notes: []incident.Note{{By: "mona", Text: "Power cut at the mall", Cause: "power"}, {By: "sameh", Text: "UPS replaced"}}},
			{Dev: "srv", Start: to + 10, Notes: []incident.Note{{By: "x", Text: "after the period"}}},
		}
	}
	r := Build(src, from, to)
	if len(r.Notes) != 1 || r.Notes[0].Device != "Branch 7 FW" || r.Notes[0].Cause != "power" || r.Notes[0].Text != "Power cut at the mall / UPS replaced" || r.Notes[0].By != "sameh" {
		t.Fatalf("notes: %+v", r.Notes)
	}
	if txt := Text(r); !strings.Contains(txt, "Notes on outages:") || !strings.Contains(txt, "Power: Power cut at the mall") {
		t.Errorf("text:\n%s", txt)
	}
	if p := string(PDF(r)); !strings.Contains(p, "Notes on outages") || !strings.Contains(p, "UPS replaced") {
		t.Error("the PDF has no notes")
	}
}
