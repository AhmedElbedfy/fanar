package monitor

import (
	"strings"
	"testing"

	"fanar/internal/core"
)

func TestReportAlertsAndMaintenance(t *testing.T) {
	c := shop(2)
	w := newWorld(c)
	w.e.Report(core.Event{Kind: "wan", Dev: "br0", What: "WAN1", From: "ok", To: "poor", Reason: "12% lost"}, true)
	a := w.alerts(t)
	if len(a) != 1 || a[0].Name == "" {
		t.Fatalf("alerts: %+v", a)
	}
	title, text, bad := alertText(a, nil)
	if !bad || title != "ISP link in trouble" || !strings.Contains(text, "WAN1: 12% lost") {
		t.Errorf("got %q %q %v", title, text, bad)
	}

	devByID(c, "br1").Maint = core.Maint{On: true}
	w.e.SetConfig(c, w.now)
	w.e.Report(core.Event{Kind: "expiry", Dev: "br1", What: "Webfilter license", Reason: "expires in 7 days"}, true)
	if a := w.alerts(t); len(a) != 0 {
		t.Errorf("alerted during maintenance: %+v", a)
	}
	last := w.e.events[len(w.e.events)-1]
	if !last.Maint || last.Kind != "expiry" {
		t.Errorf("logged %+v", last)
	}
}

func TestAlertTextMixes(t *testing.T) {
	evs := []core.Event{
		{Kind: "dev", Name: "br0", To: stDown},
		{Kind: "wan", Name: "br1", What: "WAN2", To: "ok"},
		{Kind: "expiry", Name: "fw", What: "Certificate for fw:443", Reason: "expires in 30 days"},
	}
	title, text, bad := alertText(evs, nil)
	if title != "br0 is down" || !bad || !strings.Contains(text, "ISP links good again: br1 WAN2") || !strings.Contains(text, "Renewals: fw: Certificate") {
		t.Errorf("got %q %q", title, text)
	}
}
