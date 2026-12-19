package monitor

import (
	"strings"
	"testing"
	"time"

	"fanar/internal/checks"
	"fanar/internal/core"
)

func devByID(c *core.Config, id string) *core.Device {
	for i := range c.Devices {
		if c.Devices[i].ID == id {
			return &c.Devices[i]
		}
	}
	return nil
}

// cfgWith returns a copy of the engine's config with fn applied, as the
// window would save it.
func cfgWith(w *world, fn func(c *core.Config)) {
	c := *w.e.cfg
	c.Devices = append([]core.Device(nil), c.Devices...)
	c.Maps = append([]core.Map(nil), c.Maps...)
	fn(&c)
	if err := c.Clean(); err != nil {
		panic(err)
	}
	w.e.SetConfig(&c, w.now)
}

func TestMaintenanceIsQuiet(t *testing.T) {
	w := newWorld(shop(5))
	w.run(time.Minute)
	cfgWith(w, func(c *core.Config) { devByID(c, "br2").Maint = core.Maint{On: true} })
	w.run(time.Second)
	if !w.e.devs["br2"].live().Maint {
		t.Fatal("br2 should show as in maintenance")
	}
	w.alerts(t) // drop the alerts so far
	w.alive = func(id string, _ time.Time) bool { return id != "br2" }
	w.run(10 * time.Minute)
	w.want(t, "br2", stDown)
	if len(w.e.alerts) != 0 {
		t.Errorf("no alerts during maintenance, got %v", alertKinds(w.e))
	}
	down := false
	for _, ev := range w.e.events {
		if ev.Kind == "dev" && ev.Dev == "br2" && ev.To == stDown {
			down = true
			if !ev.Maint {
				t.Error("the outage should be marked as during maintenance")
			}
		}
	}
	if !down {
		t.Error("the outage must still be logged")
	}
	// It comes back: still quiet.
	w.alive = func(string, time.Time) bool { return true }
	w.run(2 * time.Minute)
	w.want(t, "br2", stUp)
	if len(w.e.alerts) != 0 {
		t.Errorf("no back-up alert during maintenance, got %v", alertKinds(w.e))
	}
	// Downtime in maintenance does not lower uptime.
	if s := w.e.devs["br2"].stats(w.now); s.Up24 != 100 {
		t.Errorf("uptime %v, want 100", s.Up24)
	}
}

func TestMaintenanceIsNotFlapping(t *testing.T) {
	w := newWorld(shop(3))
	w.run(time.Minute)
	cfgWith(w, func(c *core.Config) { devByID(c, "br1").Maint = core.Maint{On: true} })
	bounce(w, "br1", 2*time.Minute, 2*time.Minute)
	w.run(40 * time.Minute)
	if w.e.devs["br1"].flapping {
		t.Error("restarts during planned work are not flapping")
	}
	if len(w.e.alerts) != 0 {
		t.Errorf("alerts: %v", alertKinds(w.e))
	}
}

func TestMaintenanceEndsStillDown(t *testing.T) {
	w := newWorld(shop(3))
	w.now = time.Now().Truncate(time.Second) // clean() drops maintenance that ended by the real clock
	w.run(time.Minute)
	end := w.now.Add(20 * time.Minute)
	cfgWith(w, func(c *core.Config) { devByID(c, "br0").Maint = core.Maint{On: true, Until: end.Unix()} })
	w.run(time.Second)
	if l := w.e.devs["br0"].live(); !l.Maint || l.Until != end.Unix() {
		t.Fatalf("live: %+v", l)
	}
	w.alive = func(id string, _ time.Time) bool { return id != "br0" }
	w.run(10 * time.Minute)
	if len(w.e.alerts) != 0 {
		t.Fatalf("alerts: %v", alertKinds(w.e))
	}
	w.run(11 * time.Minute) // maintenance is over, and it is still down
	if w.e.devs["br0"].maint {
		t.Fatal("maintenance should have ended")
	}
	a := alertKinds(w.e)
	if a["stilldown"] != 1 || len(w.e.alerts) != 1 {
		t.Errorf("want one still-down alert, got %v", a)
	}
	title, text, bad := alertText(w.e.alerts, nil)
	if title != "br0 is down" || text != "Its maintenance has ended, and it still does not answer." || !bad {
		t.Errorf("alert: %q %q", title, text)
	}
	k := kinds(w.e)
	if k["maint"] != 2 {
		t.Errorf("want maintenance start and end in the log, got %v", k)
	}
}

func TestMapMaintenance(t *testing.T) {
	c := shop(4)
	c.Maps = append(c.Maps, core.Map{ID: "other", Name: "Other"})
	c.Devices = append(c.Devices, core.Device{ID: "far", Name: "far", Addr: "10.99.0.1", Ping: true, Pos: map[string][2]float64{"other": {}}})
	w := newWorld(c)
	w.run(time.Minute)
	cfgWith(w, func(c *core.Config) { c.Maps[0].Maint = core.Maint{On: true} })
	w.run(time.Second)
	for id, r := range w.e.devs {
		if r.maint != (id != "far") {
			t.Errorf("%s maint=%v", id, r.maint)
		}
	}
	w.alive = func(id string, _ time.Time) bool { return id == "far" || id == "google" || id == "printer" }
	w.run(5 * time.Minute)
	w.want(t, "fw", stDown)
	if len(w.e.alerts) != 0 {
		t.Errorf("alerts: %v", alertKinds(w.e))
	}
	// The other map still alerts.
	w.alive = func(id string, _ time.Time) bool { return id == "google" || id == "printer" }
	w.run(2 * time.Minute)
	a := alertKinds(w.e)
	if a[stDown] != 1 || w.e.alerts[0].Dev != "far" {
		t.Errorf("want one alert for far, got %v", w.e.alerts)
	}
}

func TestOldMaintenanceIsCleared(t *testing.T) {
	c := shop(1)
	c.Devices[0].Maint = core.Maint{On: true, Until: time.Now().Add(-time.Hour).Unix()}
	c.Maps[0].Maint = core.Maint{On: true, Until: time.Now().Add(time.Hour).Unix()}
	if err := c.Clean(); err != nil {
		t.Fatal(err)
	}
	if c.Devices[0].Maint.On {
		t.Error("ended maintenance should be cleared")
	}
	if !c.Maps[0].Maint.On {
		t.Error("running maintenance must stay")
	}
}

// alerts empties the alert queue, as flush would.
func (w *world) alerts(t *testing.T) []core.Event {
	t.Helper()
	a := w.e.alerts
	w.e.alerts = nil
	return a
}

func TestOwnMissedChecks(t *testing.T) {
	c := shop(2)
	devByID(c, "br0").Fails = 8
	w := newWorld(c)
	w.run(time.Minute)
	w.alive = func(id string, _ time.Time) bool { return id != "br0" && id != "br1" }
	for i := 0; i < 120 && w.e.devs["br1"].status != stDown; i++ {
		w.run(time.Second)
	}
	w.want(t, "br1", stDown)
	w.want(t, "br0", stUp)
	if f := w.e.devs["br0"].fails; f < 2 || f >= 8 {
		t.Errorf("br0 has %d misses", f)
	}
	w.run(time.Minute)
	w.want(t, "br0", stDown)
}

func TestStrictCountsAFailedServiceAsDown(t *testing.T) {
	c := shop(2)
	devByID(c, "br0").Strict = true
	w := newWorld(c)
	w.run(time.Minute)
	// Both answer ping, but their Remote Desktop port is closed.
	w.extra = func(id string) []checks.Part {
		if id == "br0" || id == "br1" {
			return []checks.Part{{Kind: "tcp", Name: "TCP 3389", Note: "refused"}}
		}
		return nil
	}
	w.run(3 * time.Minute)
	w.want(t, "br0", stDown)
	w.want(t, "br1", stWarn)
	if w.e.blind {
		t.Error("a strict device that pings proves the network is visible")
	}
	w.extra = nil
	w.run(2 * time.Minute)
	w.want(t, "br0", stUp)
}

func TestOwnTimeout(t *testing.T) {
	c := shop(1)
	devByID(c, "br0").Timeout = 4000
	w := newWorld(c)
	if got := w.e.timeout(*devByID(w.e.cfg, "br0")); got != 4*time.Second {
		t.Errorf("own timeout %v", got)
	}
	if got := w.e.timeout(*devByID(w.e.cfg, "fw")); got != 1500*time.Millisecond {
		t.Errorf("default timeout %v", got)
	}
}

// Telegram and Discord get the same grouped alert as the popup, even with
// popups turned off, and nothing while a device is in maintenance.
func TestRemoteAlertsFollowThePopup(t *testing.T) {
	c := shop(3)
	c.Settings.Popups = false
	w := newWorld(c)
	var got []string
	w.e.onRemote = func(title, _ string, bad bool) { got = append(got, title) }
	popups := 0
	w.e.onAlert = func(string, string, bool) { popups++ }
	step := func(d time.Duration) {
		for end := w.now.Add(d); w.now.Before(end); {
			w.run(time.Second)
			w.e.flush(w.now)
		}
	}
	step(time.Minute)
	cfgWith(w, func(c *core.Config) { devByID(c, "br1").Maint = core.Maint{On: true} })
	w.alive = func(id string, _ time.Time) bool { return id != "br1" }
	step(2 * time.Minute)
	if len(got) != 0 {
		t.Fatalf("alerts during maintenance: %v", got)
	}
	w.alive = func(id string, _ time.Time) bool { return id != "br2" }
	step(2 * time.Minute)
	if len(got) != 1 || !strings.Contains(got[0], "br2") {
		t.Fatalf("want one alert for br2, got %v", got)
	}
	if popups != 0 {
		t.Errorf("popups are off but %d showed", popups)
	}
}
