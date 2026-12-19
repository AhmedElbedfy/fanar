package monitor

import (
	"encoding/json"
	"errors"
	"slices"
	"time"

	"fanar/internal/core"
)

// What the rest of the app may ask of the engine. Every method here takes
// the engine's lock itself, so callers never touch its fields.

// ErrChanged means the map was saved from another window since this one
// loaded it.
var ErrChanged = errors.New("the map was changed in another window")

// OnRemote sets where alerts go besides the Windows popup (Telegram and
// Discord). Call it before Loop starts.
func (e *Engine) OnRemote(fn func(title, text string, bad bool)) {
	e.mu.Lock()
	e.onRemote = fn
	e.mu.Unlock()
}

// OnEscalate sets where escalations go: an outage nobody acknowledged in
// time. Call it before Loop starts.
func (e *Engine) OnEscalate(fn func(title, text string)) {
	e.mu.Lock()
	e.onEscalate = fn
	e.mu.Unlock()
}

// OnEvent sets a function that gets every event as it is logged, such as
// the Wazuh link. It must not block.
func (e *Engine) OnEvent(fn func(core.Event)) {
	e.mu.Lock()
	e.onEvent = fn
	e.mu.Unlock()
}

// Config returns a copy of the map in use now. Its slices are shared, so
// treat it as read-only.
func (e *Engine) Config() core.Config {
	e.mu.Lock()
	defer e.mu.Unlock()
	return *e.cfg
}

// Totals counts checks for each device between two local midnights, from
// the daily totals: [checks, checks while down, checks missed].
// Maintenance time is not in them.
func (e *Engine) Totals(from, to int64) map[string][3]uint64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := map[string][3]uint64{}
	for id, r := range e.devs {
		var t [3]uint64
		for _, d := range r.days {
			if int64(d.T) >= from && int64(d.T) < to {
				t[0] += uint64(d.N)
				t[1] += uint64(d.Down)
				t[2] += uint64(d.Lost)
			}
		}
		if t[0] > 0 {
			out[id] = t
		}
	}
	return out
}

// Ack records that someone has seen these outages, so they are not
// escalated. Only devices that are down now count. It returns how many.
func (e *Engine) Ack(ids []string, by string) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	if by == "" {
		by = "you"
	}
	now := time.Now()
	n := 0
	for _, id := range ids {
		r := e.devs[id]
		if r == nil || r.status != stDown || r.ackBy != "" {
			continue
		}
		r.ackBy, r.ackAt = core.Cut(by, 80), now.Unix()
		e.dirty[id] = true
		e.log(core.Event{T: now.Unix(), Kind: "ack", Dev: id, Name: r.d.Name, By: r.ackBy})
		n++
	}
	return n
}

// Watch sets the tray's callbacks and returns the counts as they are now.
func (e *Engine) Watch(onTally func(Tally), onAlert func(title, text string, bad bool)) Tally {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.onTally, e.onAlert = onTally, onAlert
	return e.count()
}

// Restore puts back the event log read from disk at start.
func (e *Engine) Restore(evs []core.Event) {
	e.mu.Lock()
	e.events = evs
	e.mu.Unlock()
}

// Report logs an event from another feature, such as an ISP link that got
// worse or a license about to run out, with the device events. It also
// alerts, unless alert is false or the device is in maintenance.
func (e *Engine) Report(ev core.Event, alert bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	now := time.Now()
	if ev.T == 0 {
		ev.T = now.Unix()
	}
	if r := e.devs[ev.Dev]; r != nil {
		if ev.Name == "" {
			ev.Name = r.d.Name
		}
		if e.inMaint(r.d, now) {
			ev.Maint, alert = true, false
		}
	}
	e.log(ev)
	if alert {
		e.alerts = append(e.alerts, ev)
	}
}

// Quiet reports whether an alert about this device would only repeat what
// is known: the device is down or unreachable, or this PC sees nothing.
func (e *Engine) Quiet(id string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	r := e.devs[id]
	return e.blind || (r != nil && (r.status == stDown || r.status == stUnreach))
}

// InMaint reports whether a device is in planned maintenance now.
func (e *Engine) InMaint(id string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	r := e.devs[id]
	return r != nil && e.inMaint(r.d, time.Now())
}

// Note logs an app event such as "start" or "stop".
func (e *Engine) Note(kind string) {
	e.mu.Lock()
	e.log(core.Event{T: time.Now().Unix(), Kind: kind})
	e.mu.Unlock()
}

// MarshalState adds the map, live states, recent events and the blind time
// to extra, and returns it all as JSON for the window.
func (e *Engine) MarshalState(extra map[string]any) []byte {
	e.mu.Lock()
	defer e.mu.Unlock()
	live := make([]Live, 0, len(e.devs))
	for _, d := range e.devs {
		live = append(live, d.live())
	}
	extra["config"] = e.cfg
	extra["live"] = live
	extra["events"] = slices.Clone(e.events[max(0, len(e.events)-1500):])
	extra["blind"] = e.blindAt()
	b, _ := json.Marshal(extra)
	return b
}

// Live gives every device's state now, and whether this PC sees nothing.
func (e *Engine) Live() ([]Live, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]Live, 0, len(e.devs))
	for _, d := range e.devs {
		out = append(out, d.live())
	}
	return out, e.blindAt() > 0
}

// Settings returns the settings in use now.
func (e *Engine) Settings() core.Settings {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.cfg.Settings
}

// Events returns a copy of the whole event log.
func (e *Engine) Events() []core.Event {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.events)
}

// Subscribe returns a channel of live changes as JSON, and a function that
// ends the subscription.
func (e *Engine) Subscribe() (chan []byte, func()) {
	ch := make(chan []byte, 32)
	e.mu.Lock()
	e.subs[ch] = true
	e.mu.Unlock()
	return ch, func() {
		e.mu.Lock()
		delete(e.subs, ch)
		e.mu.Unlock()
	}
}

// AllStats returns uptime and latency figures for every device.
func (e *Engine) AllStats() map[string]Stats {
	now := time.Now()
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make(map[string]Stats, len(e.devs))
	for id, d := range e.devs {
		out[id] = d.stats(now)
	}
	return out
}

// History returns [time, avg ms, max ms, share lost, share down] points for
// one device over "2h", "24h" or "7d". ok is false when the device is not on
// any map.
func (e *Engine) History(id, rng string) (map[string]any, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	d := e.devs[id]
	if d == nil {
		return nil, false
	}
	now := time.Now()
	pts := [][5]float64{}
	var step int64
	switch rng {
	case "2h":
		step = int64(e.interval(d).Seconds())
		from := uint32(now.Unix() - rawKeep)
		for _, v := range d.raw {
			if v.T < from {
				continue
			}
			if v.Ms == msFail {
				pts = append(pts, [5]float64{float64(v.T), -1, -1, 1, 1})
			} else {
				ms := float64(v.Ms) / 10
				pts = append(pts, [5]float64{float64(v.T), ms, ms, 0, 0})
			}
		}
	default:
		length := int64(86400)
		step = bucketSec
		if rng == "7d" {
			length, step = 7*86400, 1800
		}
		var cur Bucket
		var n, lost, down, sum float64
		put := func() {
			if n == 0 {
				return
			}
			p := [5]float64{float64(cur.T), -1, -1, lost / n, down / n}
			if n > lost {
				p[1], p[2] = sum/(n-lost)/10, float64(cur.Max)/10
			}
			pts = append(pts, p)
			n, lost, down, sum, cur.Max = 0, 0, 0, 0, 0
		}
		for _, b := range d.buckets {
			if int64(b.T) < now.Unix()-length {
				continue
			}
			if t := b.T - b.T%uint32(step); t != cur.T {
				put()
				cur.T = t
			}
			n += float64(b.N)
			lost += float64(b.Lost)
			down += float64(b.Down)
			sum += float64(b.Avg) * float64(b.N-b.Lost)
			cur.Max = max(cur.Max, b.Max)
		}
		put()
	}
	return map[string]any{"step": step, "now": now.Unix(), "points": pts, "stats": d.stats(now)}, true
}

// ApplyConfig saves a cleaned map and starts using it. It returns the new
// revision, ErrChanged when c is based on an older revision, or the save
// error.
func (e *Engine) ApplyConfig(c *core.Config) (int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if c.Rev != e.cfg.Rev {
		return 0, ErrChanged
	}
	c.Rev++
	if err := e.store.SaveConfig(c); err != nil {
		c.Rev--
		return 0, err
	}
	e.SetConfig(c, time.Now())
	return c.Rev, nil
}
