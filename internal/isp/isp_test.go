package isp

import (
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"fanar/internal/core"
)

// line is a fake ISP link: it answers in ms, and loses every lose-th ping.
type line struct {
	mu   sync.Mutex
	ms   float64
	lose int
	n    int
}

func (l *line) ping(string, time.Duration) (float64, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.n++
	if l.lose == 1 || (l.lose > 1 && l.n%l.lose == 0) {
		return 0, errors.New("no answer")
	}
	return l.ms + float64(l.n%2), nil
}

func branch() *core.Config {
	c := core.DefaultConfig()
	c.Devices = []core.Device{{ID: "br", Name: "Branch 7", Addr: "192.0.2.7", Ping: true,
		Wans: []core.Wan{{ID: "w1", Name: "WAN1", Addr: "198.51.100.7"}}}}
	if err := c.Clean(); err != nil {
		panic(err)
	}
	return c
}

func TestBurst(t *testing.T) {
	l := &line{ms: 20, lose: 4}
	r := Burst("x", 8, time.Second, l.ping)
	if r.Sent != 8 || r.Got != 6 || r.Loss() != 25 || r.Avg < 20 || r.Avg > 21 || r.Jitter != 1 {
		t.Errorf("%+v loss %v", r, r.Loss())
	}
	if r := Burst("x", 3, time.Second, (&line{lose: 1}).ping); r.Got != 0 || r.Avg != -1 || r.Loss() != 100 {
		t.Errorf("dead: %+v", r)
	}
}

func TestStatesAndAlerts(t *testing.T) {
	c := New("", nil)
	c.Sync(branch())
	var evs []core.Event
	var alerts []bool
	c.Report = func(ev core.Event, alert bool) { evs = append(evs, ev); alerts = append(alerts, alert) }
	r := c.runs[key("br", "w1")]
	round := func(x Round) {
		x.T = time.Now().Unix()
		if ev, alert := c.apply(r, x); ev != nil {
			c.Report(*ev, alert)
		}
	}
	good := Round{Sent: 5, Got: 5, Avg: 30, Max: 40}
	lossy := Round{Sent: 5, Got: 3, Avg: 30, Max: 40}
	dead := Round{Sent: 5, Got: 0, Avg: -1}
	round(good)
	if r.state != OK || len(evs) != 0 {
		t.Fatalf("a link that starts fine says nothing: %s %v", r.state, evs)
	}
	round(lossy)
	round(lossy)
	if r.state != OK {
		t.Fatal("two poor rounds are not enough")
	}
	round(lossy)
	if r.state != Poor || len(evs) != 1 || evs[0].Reason != "40% lost" || evs[0].What != "WAN1" || !alerts[0] {
		t.Fatalf("poor: %s %+v", r.state, evs)
	}
	round(dead)
	round(dead)
	round(dead)
	if r.state != Down || len(evs) != 2 {
		t.Fatalf("down: %s %+v", r.state, evs)
	}
	round(good)
	round(good)
	if r.state != OK || len(evs) != 3 || evs[2].Reason != "good again" {
		t.Fatalf("back: %s %+v", r.state, evs)
	}
	slow := Round{Sent: 5, Got: 5, Avg: 400, Max: 500}
	for range 3 {
		round(slow)
	}
	if r.state != Poor || evs[3].Reason != "400 ms average" {
		t.Errorf("slow: %+v", evs)
	}
}

func TestQuietWhenTheDeviceIsDown(t *testing.T) {
	l := &line{lose: 1}
	c := New("", l.ping)
	c.Sync(branch())
	got := make(chan bool, 4)
	c.Report = func(ev core.Event, alert bool) { got <- alert }
	c.Quiet = func(dev string) bool { return dev == "br" }
	r := c.runs[key("br", "w1")]
	c.mu.Lock()
	c.pings = 3
	c.mu.Unlock()
	for range 3 {
		c.round(r)
	}
	select {
	case a := <-got:
		if a {
			t.Error("alerted while the device itself is down")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no event")
	}
}

func TestHistorySavedAndFollowsTheAddress(t *testing.T) {
	path := filepath.Join(t.TempDir(), "isp-history.bin")
	c := New(path, nil)
	cfg := branch()
	c.Sync(cfg)
	r := c.runs[key("br", "w1")]
	now := time.Now().Unix()
	for i := int64(0); i < 8; i++ {
		c.apply(r, Round{T: now - 3600 + i*60, Sent: 4, Got: 3, Avg: 20, Max: 25, Jitter: 2})
	}
	if pts, _, ok := c.Points("br", "w1", "24h"); !ok || len(pts) != 8 || pts[0][3] != 25 {
		t.Fatalf("24h points: %v", pts)
	}
	if pts, _, _ := c.Points("br", "w1", "7d"); len(pts) == 0 || pts[0][1] != 20 {
		t.Fatalf("7d points: %v", pts)
	}
	if up, loss := c.Uptime("br", "w1", now-86400); up != 100 || loss != 25 {
		t.Errorf("uptime %v loss %v", up, loss)
	}
	c.SaveHistory()

	c2 := New(path, nil)
	c2.Sync(cfg)
	if n := len(c2.runs[key("br", "w1")].hist.Rounds); n != 8 {
		t.Fatalf("loaded %d rounds", n)
	}
	cfg.Devices[0].Wans[0].Addr = "203.0.113.7"
	c2.Sync(cfg)
	if n := len(c2.runs[key("br", "w1")].hist.Rounds); n != 0 {
		t.Errorf("another address kept %d rounds", n)
	}
	v := c2.View()
	if len(v) != 1 || v[0].Addr != "203.0.113.7" || v[0].Limits != [2]int{5, 150} || v[0].Avg != -1 {
		t.Errorf("view: %+v", v)
	}
	cfg.Devices[0].Wans = nil
	c2.Sync(cfg)
	if len(c2.View()) != 0 {
		t.Error("a removed link stays")
	}
	if !strings.HasSuffix(path, ".bin") {
		t.Fatal()
	}
}
