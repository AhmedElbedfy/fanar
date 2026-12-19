package monitor

import (
	"strings"
	"testing"
	"time"

	"fanar/internal/core"
)

// sent records what the engine sends to Telegram, Discord and email.
type sent struct {
	remote, escalated []string
}

func (w *world) wire() *sent {
	s := &sent{}
	w.e.onRemote = func(title, text string, bad bool) { s.remote = append(s.remote, title+"|"+text) }
	w.e.onEscalate = func(title, text string) { s.escalated = append(s.escalated, title+"|"+text) }
	return s
}

// runFlush runs the world and flushes every 2 seconds, as Loop does.
func (w *world) runFlush(d time.Duration) {
	for end := w.now.Add(d); w.now.Before(end); {
		w.run(2 * time.Second)
		w.e.flush(w.now)
	}
}

func atClock(c *core.Config, h, m int) *world {
	w := newWorld(c)
	w.now = time.Date(2026, 12, 16, h, m, 0, 0, time.Local)
	w.e.SetConfig(c, w.now)
	return w
}

func TestGroupByArea(t *testing.T) {
	area := map[string]string{"a": "Branch 7", "b": "Branch 7", "c": "Branch 7", "d": "Branch 9", "e": "Branch 9"}
	ev := func(id string) core.Event {
		return core.Event{Kind: "dev", Dev: id, Name: strings.ToUpper(id), To: stDown}
	}
	title, text, _ := alertText([]core.Event{ev("a"), ev("b"), ev("c")}, area)
	if title != "Branch 7: 3 devices are down" || text != "A, B, C" {
		t.Errorf("one area: %q %q", title, text)
	}
	title, text, _ = alertText([]core.Event{ev("a"), ev("b"), ev("d"), ev("e"), ev("x")}, area)
	if title != "5 devices are down" || text != "Branch 7 (2 devices), Branch 9 (2 devices), X" {
		t.Errorf("two areas: %q %q", title, text)
	}
	if title, _, _ = alertText([]core.Event{ev("a"), ev("d")}, area); title != "2 devices are down" {
		t.Errorf("one each: %q", title)
	}

	c := core.DefaultConfig()
	c.Zones = []core.Zone{{ID: "z1", Map: "main", Label: "Branch 7", X: 0, Y: 0, W: 100, H: 100}, {ID: "z2", Map: "main", Label: "Racks", X: 10, Y: 10, W: 20, H: 20}}
	in := core.Device{ID: "a", Pos: map[string][2]float64{"main": {50, 50}}}
	rack := core.Device{ID: "b", Pos: map[string][2]float64{"main": {15, 15}}}
	out := core.Device{ID: "c", Pos: map[string][2]float64{"main": {500, 50}}}
	if c.AreaOf(in) != "Branch 7" || c.AreaOf(rack) != "Racks" || c.AreaOf(out) != "" {
		t.Error("AreaOf")
	}
}

func TestQuietHoursHoldThenSummarise(t *testing.T) {
	c := shop(2)
	c.Settings.QuietOn, c.Settings.QuietFrom, c.Settings.QuietTo = true, "22:00", "07:00"
	w := atClock(c, 22, 1)
	s := w.wire()
	w.runFlush(time.Minute)
	w.alive = func(id string, _ time.Time) bool { return id != "br0" }
	w.runFlush(2 * time.Minute)
	w.want(t, "br0", stDown)
	if len(s.remote) != 0 {
		t.Fatalf("sent during quiet hours: %v", s.remote)
	}
	w.alive = func(string, time.Time) bool { return true }
	w.runFlush(time.Minute)
	w.alive = func(id string, _ time.Time) bool { return id != "br1" }
	w.runFlush(2 * time.Minute)
	w.e.mu.Lock()
	held := len(w.e.held)
	w.e.mu.Unlock()
	if held != 3 {
		t.Fatalf("held %d alerts", held)
	}
	w.now = time.Date(2026, 12, 17, 6, 59, 0, 0, time.Local)
	w.runFlush(2 * time.Minute)
	if len(s.remote) != 1 || !strings.HasPrefix(s.remote[0], "3 alerts during quiet hours|") || !strings.Contains(s.remote[0], "Still down now: br1") {
		t.Fatalf("summary: %v", s.remote)
	}
}

func TestQuietHoursLetABigOutageThrough(t *testing.T) {
	c := shop(3)
	c.Settings.QuietOn, c.Settings.QuietBreak = true, 3
	c.Links = nil // no upstream: each branch is down on its own
	w := atClock(c, 23, 0)
	s := w.wire()
	w.runFlush(time.Minute)
	w.alive = func(id string, _ time.Time) bool { return !strings.HasPrefix(id, "br") }
	w.runFlush(2 * time.Minute)
	if len(s.remote) != 1 || !strings.HasPrefix(s.remote[0], "3 devices are down") {
		t.Fatalf("a big outage was held: %v", s.remote)
	}
}

func TestEscalationAndAck(t *testing.T) {
	c := shop(2)
	c.Settings.EscalateMin = 10
	w := newWorld(c)
	s := w.wire()
	w.runFlush(time.Minute)
	w.alive = func(id string, _ time.Time) bool { return id != "br0" && id != "br1" }
	w.runFlush(time.Minute)
	if n := w.e.Ack([]string{"br1", "fw", "nope"}, "junior"); n != 1 {
		t.Fatalf("acked %d", n)
	}
	w.runFlush(9 * time.Minute)
	if len(s.escalated) != 0 {
		t.Fatalf("too early: %v", s.escalated)
	}
	w.runFlush(2 * time.Minute)
	if len(s.escalated) != 1 || !strings.HasPrefix(s.escalated[0], "Still down, nobody acknowledged: br0|br0 (down 1") {
		t.Fatalf("escalation: %v", s.escalated)
	}
	w.runFlush(20 * time.Minute)
	if len(s.escalated) != 1 {
		t.Fatalf("escalated twice: %v", s.escalated)
	}
	if l := w.e.devs["br1"].live(); l.Ack != "junior" || l.AckAt == 0 {
		t.Errorf("live ack: %+v", l)
	}
	k := kinds(w.e)
	if k["ack"] != 1 || k["escalate"] != 1 {
		t.Errorf("events: %v", k)
	}
	// Back up clears the acknowledgement; the next outage starts fresh.
	w.alive = func(string, time.Time) bool { return true }
	w.runFlush(time.Minute)
	if r := w.e.devs["br1"]; r.ackBy != "" || r.escalated {
		t.Error("ack kept after the outage ended")
	}
}

func TestQuietSettings(t *testing.T) {
	s := core.Settings{QuietOn: true, QuietFrom: "22:00", QuietTo: "07:00"}
	at := func(h, m int) time.Time { return time.Date(2026, 1, 1, h, m, 0, 0, time.Local) }
	if !s.Quiet(at(23, 0)) || !s.Quiet(at(3, 0)) || s.Quiet(at(7, 0)) || s.Quiet(at(12, 0)) {
		t.Error("over midnight")
	}
	s.QuietFrom, s.QuietTo = "13:00", "14:00"
	if !s.Quiet(at(13, 30)) || s.Quiet(at(14, 0)) {
		t.Error("same day")
	}
	s.QuietOn = false
	if s.Quiet(at(13, 30)) {
		t.Error("off")
	}
}
