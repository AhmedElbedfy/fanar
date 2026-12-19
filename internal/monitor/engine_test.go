package monitor

import (
	"fmt"
	"math/rand"
	"net"
	"reflect"
	"strings"
	"testing"
	"time"

	"fanar/internal/checks"
	"fanar/internal/core"
)

// world is a fake network with its own clock, so days of monitoring run in
// milliseconds. alive decides what answers at a given moment.
type world struct {
	e     *Engine
	now   time.Time
	alive func(id string, t time.Time) bool
	ms    float64
	extra func(id string) []checks.Part // more checks besides the ping
	air   []flight                      // checks still waiting for an answer
}

func newWorld(c *core.Config) *world {
	if err := c.Clean(); err != nil {
		panic(err)
	}
	w := &world{e: NewEngine(nil), now: time.Date(2026, 12, 16, 9, 0, 0, 0, time.Local), ms: 4}
	w.alive = func(string, time.Time) bool { return true }
	w.e.SetConfig(c, w.now)
	return w
}

type flight struct {
	d     core.Device
	parts []checks.Part
	began time.Time
	done  time.Time
}

func (w *world) run(d time.Duration) {
	end := w.now.Add(d)
	air := w.air
	for w.now.Before(end) {
		for _, dev := range w.e.tick(w.now) {
			ok := w.alive(dev.ID, w.now)
			p := checks.Part{Kind: "ping", Name: "Ping", OK: ok, Ms: w.ms, Note: pick(ok, "", "no answer")}
			wait := pick(ok, 5*time.Millisecond, 1500*time.Millisecond)
			parts := []checks.Part{p}
			if w.extra != nil {
				parts = append(parts, w.extra(dev.ID)...)
			}
			air = append(air, flight{dev, parts, w.now, w.now.Add(wait + time.Duration(rand.Intn(40))*time.Millisecond)})
		}
		w.now = w.now.Add(250 * time.Millisecond)
		var left []flight
		for _, f := range air {
			if f.done.After(w.now) {
				left = append(left, f)
			} else {
				w.e.apply(f.d, f.parts, f.began, w.now)
			}
		}
		air = left
	}
	w.air = air
}

func (w *world) want(t *testing.T, id, status string) {
	t.Helper()
	if got := w.e.devs[id].status; got != status {
		t.Errorf("%s: got %s, want %s", id, got, status)
	}
}

// shop: one firewall, n branches behind it, a printer on this PC's own LAN,
// and a public address.
func shop(n int) *core.Config {
	c := core.DefaultConfig()
	add := func(id, addr string) {
		c.Devices = append(c.Devices, core.Device{ID: id, Name: id, Addr: addr, Ping: true, Pos: map[string][2]float64{"main": {}}})
	}
	add("fw", "10.0.0.1")
	add("google", "8.8.8.8")
	add("printer", "10.0.5.9")
	for i := range n {
		id := fmt.Sprintf("br%d", i)
		add(id, fmt.Sprintf("10.%d.0.1", i+10))
		c.Links = append(c.Links, core.Link{ID: "l" + id, A: "fw", B: id, Dep: true})
	}
	return c
}

func kinds(e *Engine) map[string]int {
	m := map[string]int{}
	for _, v := range e.events {
		k := v.Kind
		if k == "dev" {
			k = v.To
		}
		m[k]++
	}
	return m
}

func TestAllUpIsQuiet(t *testing.T) {
	w := newWorld(shop(40))
	w.run(10 * time.Minute)
	for id := range w.e.devs {
		w.want(t, id, stUp)
	}
	if len(w.e.events) != 0 || len(w.e.alerts) != 0 {
		t.Errorf("expected silence, got %v", w.e.events)
	}
}

func TestOneBranchDown(t *testing.T) {
	w := newWorld(shop(40))
	w.run(2 * time.Minute)
	cut := w.now
	w.alive = func(id string, _ time.Time) bool { return id != "br7" }
	w.run(50 * time.Second)
	w.want(t, "br7", stDown)
	w.want(t, "br8", stUp)
	if late := w.e.devs["br7"].since.Sub(cut); late < 0 || late > 31*time.Second {
		t.Errorf("outage start is %v after the cut", late)
	}
	w.run(10 * time.Minute)
	w.alive = func(string, time.Time) bool { return true }
	w.run(time.Minute)
	w.want(t, "br7", stUp)
	if k := kinds(w.e); k[stDown] != 1 || k[stUp] != 1 || len(w.e.events) != 2 {
		t.Errorf("events: %v", w.e.events)
	}
	if d := w.e.events[1].Dur; d < 600 || d > 720 {
		t.Errorf("outage length %d s", d)
	}
}

func TestSingleLostPingIsNotAnOutage(t *testing.T) {
	w := newWorld(shop(10))
	n := 0
	w.alive = func(id string, _ time.Time) bool {
		if id == "br3" {
			n++
			return n%4 != 0
		}
		return true
	}
	w.run(30 * time.Minute)
	w.want(t, "br3", stUp)
	if len(w.e.events) != 0 {
		t.Errorf("events: %v", w.e.events)
	}
	if s := w.e.devs["br3"].stats(w.now); s.Loss24 < 15 || s.Loss24 > 35 || s.Up24 != 100 {
		t.Errorf("stats: %+v", s)
	}
}

func TestFirewallDownIsOneAlert(t *testing.T) {
	w := newWorld(shop(150))
	w.run(2 * time.Minute)
	w.alive = func(id string, _ time.Time) bool { return id == "printer" || id == "google" }
	w.run(3 * time.Minute)
	w.want(t, "fw", stDown)
	for i := range 150 {
		w.want(t, fmt.Sprintf("br%d", i), stUnreach)
	}
	if k := kinds(w.e); k[stDown] != 1 || k["blind"] != 0 {
		t.Errorf("events: %v", k)
	}
	if len(w.e.alerts) != 1 {
		t.Errorf("want 1 alert, got %d", len(w.e.alerts))
	}
	// The firewall returns, one branch does not: that one is a real outage.
	w.alive = func(id string, _ time.Time) bool { return id != "br9" }
	w.run(3 * time.Minute)
	w.want(t, "fw", stUp)
	w.want(t, "br9", stDown)
	w.want(t, "br10", stUp)
}

func TestLaptopAtHome(t *testing.T) {
	w := newWorld(shop(60))
	w.run(2 * time.Minute)
	w.alive = func(id string, _ time.Time) bool { return id == "google" } // home Wi-Fi: only the internet answers
	w.run(8 * time.Hour)
	if !w.e.blind {
		t.Fatal("should know it cannot see the work network")
	}
	k := kinds(w.e)
	if k[stDown] != 0 || k[stUnreach] != 0 || k["blind"] != 1 {
		t.Errorf("events: %v", k)
	}
	w.alive = func(string, time.Time) bool { return true }
	w.run(2 * time.Minute)
	if w.e.blind {
		t.Error("still blind")
	}
	for id, r := range w.e.devs {
		w.want(t, id, stUp)
		if s := r.stats(w.now); s.Up24 != 100 {
			t.Errorf("%s: uptime %v after a night at home", id, s.Up24)
		}
	}
}

func TestStartedAtHome(t *testing.T) {
	w := newWorld(shop(30))
	w.alive = func(id string, _ time.Time) bool { return id == "google" }
	w.run(5 * time.Minute)
	if k := kinds(w.e); !w.e.blind || k[stDown] != 0 {
		t.Errorf("blind=%v events=%v", w.e.blind, k)
	}
}

func TestTwoUplinks(t *testing.T) {
	c := shop(0)
	for _, id := range []string{"core1", "core2", "sw"} {
		c.Devices = append(c.Devices, core.Device{ID: id, Name: id, Addr: "10.0.1." + id[len(id)-1:], Ping: true})
	}
	c.Devices[3].Addr, c.Devices[4].Addr, c.Devices[5].Addr = "10.0.1.1", "10.0.1.2", "10.0.1.3"
	c.Links = []core.Link{{ID: "a", A: "core1", B: "sw", Dep: true}, {ID: "b", A: "core2", B: "sw", Dep: true}, {ID: "ha", A: "core1", B: "core2"}}
	w := newWorld(c)
	w.run(time.Minute)
	dead := map[string]bool{"core1": true, "sw": true}
	w.alive = func(id string, _ time.Time) bool { return !dead[id] }
	w.run(2 * time.Minute)
	w.want(t, "core1", stDown)
	w.want(t, "core2", stUp)
	w.want(t, "sw", stDown) // core2 still works, so the switch itself is at fault

	w = newWorld(c)
	w.run(time.Minute)
	dead = map[string]bool{"core1": true, "core2": true, "sw": true}
	w.alive = func(id string, _ time.Time) bool { return !dead[id] }
	w.run(2 * time.Minute)
	w.want(t, "sw", stUnreach)
}

func TestDependencyLoopStillResolves(t *testing.T) {
	c := shop(0)
	c.Devices = append(c.Devices, core.Device{ID: "x", Name: "x", Addr: "10.1.1.1", Ping: true}, core.Device{ID: "y", Name: "y", Addr: "10.1.1.2", Ping: true})
	c.Links = []core.Link{{ID: "a", A: "x", B: "y", Dep: true}, {ID: "b", A: "fw", B: "x", Dep: true}}
	c.Links = append(c.Links, core.Link{ID: "c", A: "y", B: "fw", Dep: true})
	w := newWorld(c)
	w.run(time.Minute)
	w.alive = func(id string, _ time.Time) bool { return id == "printer" || id == "google" }
	w.run(5 * time.Minute)
	for _, id := range []string{"x", "y", "fw"} {
		if s := w.e.devs[id].status; s != stDown && s != stUnreach {
			t.Errorf("%s stuck at %s", id, s)
		}
	}
}

func TestSlowIsAWarning(t *testing.T) {
	w := newWorld(shop(3))
	w.run(time.Minute)
	w.ms = 350
	w.run(3 * time.Minute)
	w.want(t, "br1", stWarn)
	w.ms = 4
	w.run(3 * time.Minute)
	w.want(t, "br1", stUp)
	if len(w.e.alerts) != 0 {
		t.Error("slowness must not raise a popup")
	}
}

func TestSleepingPC(t *testing.T) {
	w := newWorld(shop(20))
	w.run(5 * time.Minute)
	w.now = w.now.Add(9 * time.Hour)
	from := w.now
	w.alive = func(_ string, n time.Time) bool { return n.Sub(from) > 8*time.Second } // Wi-Fi takes a moment
	w.run(3 * time.Minute)
	for id := range w.e.devs {
		w.want(t, id, stUp)
	}
	if k := kinds(w.e); k["sleep"] != 1 || len(w.e.events) != 1 {
		t.Errorf("events: %v", w.e.events)
	}
}

func TestPauseAndEdit(t *testing.T) {
	c := shop(5)
	w := newWorld(c)
	w.run(time.Minute)
	c2 := *c
	c2.Devices = append([]core.Device(nil), c.Devices...)
	c2.Devices[4].Paused = true
	id := c2.Devices[4].ID
	w.e.SetConfig(&c2, w.now)
	w.alive = func(d string, _ time.Time) bool { return d != id }
	w.run(5 * time.Minute)
	w.want(t, id, stPaused)
	if k := kinds(w.e); len(w.e.events) != 1 || k[stPaused] != 1 {
		t.Errorf("events: %v", w.e.events)
	}
	w.e.SetConfig(c, w.now)
	w.run(2 * time.Minute)
	w.want(t, id, stDown)
}

func TestHistoryRoundTrip(t *testing.T) {
	w := newWorld(shop(8))
	w.run(time.Hour)
	w.alive = func(id string, _ time.Time) bool { return id != "br2" }
	w.run(time.Hour)
	b := encodeHistory(w.e.devs)
	w2 := newWorld(shop(8))
	if err := decodeHistory(b, w2.e.devs); err != nil {
		t.Fatal(err)
	}
	for id, r := range w.e.devs {
		q := w2.e.devs[id]
		if !reflect.DeepEqual(r.buckets, q.buckets) || !reflect.DeepEqual(r.days, q.days) || !reflect.DeepEqual(r.raw, q.raw) {
			t.Errorf("%s differs after reload", id)
		}
	}
	if s := w2.e.devs["br2"]; s.status != stDown || s.since.Unix() != w.e.devs["br2"].since.Unix() {
		t.Errorf("outage did not survive the restart: %s %v", s.status, s.since)
	}
	for n := range len(b) { // a cut file must be refused, never crash
		if n%97 == 0 {
			if decodeHistory(b[:n], newWorld(shop(8)).e.devs) == nil {
				t.Fatalf("accepted a file cut at %d", n)
			}
		}
	}
}

func TestThirtyDays(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	w := newWorld(shop(2))
	w.alive = func(id string, n time.Time) bool { return !(id == "br1" && n.Hour() == 3) } // one hour down each night
	w.run(20 * 24 * time.Hour)
	r := w.e.devs["br1"]
	s := r.stats(w.now)
	if want := 100 * 23.0 / 24; s.Up30 < want-1.5 || s.Up30 > want+1.5 || s.Up7 < want-1.5 || s.Up7 > want+1.5 {
		t.Errorf("uptime %+v, want about %.2f", s, want)
	}
	if len(r.buckets) > bucketKeep+300 || len(r.raw) > 400 {
		t.Errorf("history grows without limit: %d buckets, %d samples", len(r.buckets), len(r.raw))
	}
}

// One open port among closed ones keeps a device up, with a warning.
func TestEnginePartialAnswerIsAWarning(t *testing.T) {
	c := core.DefaultConfig()
	up, down := listening(t), notListening(t)
	c.Devices = []core.Device{{ID: "srv", Name: "srv", Addr: "127.0.0.1", TCP: []int{up, down}}}
	w := newWorld(c)
	for range 4 {
		w.e.apply(c.Devices[0], checks.Probe(c.Devices[0], 1500*time.Millisecond), w.now, w.now)
		w.now = w.now.Add(30 * time.Second)
	}
	w.want(t, "srv", stWarn)
	if r := w.e.devs["srv"].reason; !strings.Contains(r, "refused") {
		t.Errorf("reason %q", r)
	}
}

// listening returns a local port that accepts connections.
func listening(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

// notListening returns a port that nothing listens on.
func notListening(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	return p
}
