package monitor

import (
	"strings"
	"testing"
	"time"

	"fanar/internal/core"
)

// bounce makes id answer for up, then go silent for down, again and again,
// starting now.
func bounce(w *world, id string, up, down time.Duration) {
	from := w.now
	w.alive = func(d string, t time.Time) bool {
		if d != id {
			return true
		}
		return t.Sub(from)%(up+down) < up
	}
}

func alertKinds(e *Engine) map[string]int {
	m := map[string]int{}
	for _, v := range e.alerts {
		k := v.Kind
		if k == "dev" {
			k = v.To
		}
		m[k]++
	}
	return m
}

func TestFlappingIsOneAlert(t *testing.T) {
	w := newWorld(shop(10))
	w.run(2 * time.Minute)
	bounce(w, "br4", 2*time.Minute, 2*time.Minute)
	w.run(45 * time.Minute)

	r := w.e.devs["br4"]
	if !r.flapping || !r.live().Flap {
		t.Fatal("br4 should be flapping")
	}
	k := kinds(w.e)
	if k["flap"] != 1 {
		t.Errorf("want one flap event, got %v", k)
	}
	if k[stDown] < 6 {
		t.Errorf("every outage must still be logged, got %v", k)
	}
	// Two outages and their recoveries alert, then the third is the flap alert.
	a := alertKinds(w.e)
	if a[stDown] != 2 || a["flap"] != 1 || a[stUp] != 2 || len(w.e.alerts) != 5 {
		t.Errorf("alerts: %v", a)
	}
	for id := range w.e.devs {
		if id != "br4" && w.e.devs[id].flapping {
			t.Errorf("%s flags as flapping", id)
		}
	}

	// It settles: after the quiet time, one "steady" alert and back to normal.
	w.alive = func(string, time.Time) bool { return true }
	w.run(20 * time.Minute)
	w.want(t, "br4", stUp)
	if r.flapping || len(r.drops) != 0 {
		t.Error("br4 is still flapping after 20 quiet minutes")
	}
	if a := alertKinds(w.e); a["steady"] != 1 || len(w.e.alerts) != 6 {
		t.Errorf("alerts after it settled: %v", a)
	}
	title, _, bad := alertText(w.e.alerts[5:], nil)
	if bad || !strings.Contains(title, "Back up") {
		t.Errorf("steady alert reads %q bad=%v", title, bad)
	}

	// A later single outage alerts as normal again.
	w.alive = func(id string, _ time.Time) bool { return id != "br4" }
	w.run(time.Minute)
	if a := alertKinds(w.e); a[stDown] != 3 {
		t.Errorf("a new outage after it settled should alert: %v", a)
	}
}

func TestFlappingThenStaysDown(t *testing.T) {
	w := newWorld(shop(5))
	w.run(2 * time.Minute)
	bounce(w, "br1", 90*time.Second, 90*time.Second)
	w.run(12 * time.Minute)
	if !w.e.devs["br1"].flapping {
		t.Fatal("br1 should be flapping")
	}
	n := len(w.e.alerts)
	w.alive = func(id string, _ time.Time) bool { return id != "br1" }
	w.run(20 * time.Minute)
	w.want(t, "br1", stDown)
	if w.e.devs["br1"].flapping {
		t.Error("still flapping after 20 minutes down")
	}
	rest := w.e.alerts[n:]
	if len(rest) != 1 || rest[0].Kind != "steady" || rest[0].To != stDown {
		t.Fatalf("want one steady-down alert, got %v", rest)
	}
	if title, _, bad := alertText(rest, nil); !bad || title != "br1 is down" {
		t.Errorf("alert reads %q bad=%v", title, bad)
	}
}

func TestTwoOutagesAreNotFlapping(t *testing.T) {
	w := newWorld(shop(5))
	w.run(2 * time.Minute)
	bounce(w, "br2", 3*time.Minute, 2*time.Minute)
	w.run(9 * time.Minute) // two drops
	w.alive = func(string, time.Time) bool { return true }
	w.run(10 * time.Minute)
	if w.e.devs["br2"].flapping || kinds(w.e)["flap"] != 0 {
		t.Errorf("two outages flagged as flapping: %v", kinds(w.e))
	}
	if a := alertKinds(w.e); a[stDown] != 2 {
		t.Errorf("alerts: %v", a)
	}
}

func TestOutagesFarApartAreNotFlapping(t *testing.T) {
	w := newWorld(shop(5))
	w.run(2 * time.Minute)
	bounce(w, "br3", 40*time.Minute, 2*time.Minute) // one outage every 42 minutes
	w.run(3 * time.Hour)
	if w.e.devs["br3"].flapping || kinds(w.e)["flap"] != 0 {
		t.Errorf("outages %v apart flagged as flapping", 42*time.Minute)
	}
	if a := alertKinds(w.e); a[stDown] < 4 {
		t.Errorf("each outage should alert: %v", a)
	}
}

func TestEditingADeviceEndsFlapping(t *testing.T) {
	c := shop(3)
	w := newWorld(c)
	w.run(time.Minute)
	bounce(w, "br0", 90*time.Second, 90*time.Second)
	w.run(12 * time.Minute)
	if !w.e.devs["br0"].flapping {
		t.Fatal("br0 should be flapping")
	}
	c2 := *c
	c2.Devices = append([]core.Device(nil), c.Devices...)
	for i := range c2.Devices {
		if c2.Devices[i].ID == "br0" {
			c2.Devices[i].Addr = "10.99.0.1" // a new address is a new target
		}
	}
	w.e.SetConfig(&c2, w.now)
	if w.e.devs["br0"].flapping {
		t.Error("a new address should start clean")
	}
}

func TestFlapAlertText(t *testing.T) {
	title, text, bad := alertText([]core.Event{{Kind: "flap", Name: "Branch 7"}}, nil)
	if !bad || title != "Branch 7 keeps going down and up" || !strings.Contains(text, "on hold") {
		t.Errorf("one: %q %q %v", title, text, bad)
	}
	title, text, _ = alertText([]core.Event{{Kind: "flap", Name: "A"}, {Kind: "flap", Name: "B"}}, nil)
	if title != "2 devices keep going down and up" || !strings.HasPrefix(text, "A, B\n") {
		t.Errorf("two: %q %q", title, text)
	}
	title, text, _ = alertText([]core.Event{{Kind: "dev", To: stDown, Name: "FW"}, {Kind: "flap", Name: "B"}}, nil)
	if title != "FW is down" || !strings.Contains(text, "Going down and up: B") {
		t.Errorf("mixed: %q %q", title, text)
	}
}
