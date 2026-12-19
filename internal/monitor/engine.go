package monitor

import (
	"encoding/json"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"fanar/internal/checks"
	"fanar/internal/core"
)

const (
	stUnknown = "unknown" // not checked yet
	stUp      = "up"
	stWarn    = "warn"    // answers, but slow or a service check fails
	stDown    = "down"    // no answer, and the path to it works
	stUnreach = "unreach" // no answer, because everything upstream of it is down
	stPaused  = "paused"

	bucketSec  = 300            // history resolution: 5 minutes
	bucketKeep = 8 * 24 * 12    // 8 days of it
	dayKeep    = 400            // daily totals
	rawKeep    = 2 * 3600       // seconds of every single check
	msFail     = math.MaxUint16 // a missed check, in tenths of a ms

	// A device that goes down flapCount times within flapWindow is flapping:
	// it raises one alert, then stays quiet until it has been steady, up or
	// down, for flapCalm.
	flapCount  = 3
	flapWindow = 30 * time.Minute
	flapCalm   = 15 * time.Minute
)

type Sample struct {
	T  uint32
	Ms uint16 // tenths of a millisecond, msFail = no answer
}

type Bucket struct {
	T             uint32
	N, Lost, Down uint16
	Avg, Max      uint16 // tenths of a ms
}

type Day struct {
	T             uint32 // local midnight
	N, Lost, Down uint32
}

// Run is the live state of one device.
type Run struct {
	d      core.Device
	status string
	since  time.Time
	reason string
	parts  []checks.Part
	ms     float64 // last latency, -1 = none

	last      time.Time // last check finished
	lastOK    time.Time // last time anything answered
	firstFail time.Time // start of the current run of failures
	fails     int
	warns     int
	goods     int
	holds     int
	next      time.Time
	busy      bool

	drops      []time.Time // when it went down, within flapWindow
	flapping   bool
	maint      bool  // in planned maintenance: checked, but no alerts
	maintUntil int64 // when it ends, 0 = when someone turns it off

	ackBy     string // who acknowledged this outage ("you" in PC mode)
	ackAt     int64
	escalated bool // the escalation for this outage was sent

	raw     []Sample
	buckets []Bucket
	days    []Day
}

func (r *Run) failing() bool { return r.fails > 0 }

type Engine struct {
	mu    sync.Mutex
	cfg   *core.Config
	devs  map[string]*Run
	ups   map[string][]string // device -> upstream neighbours
	downs map[string][]string
	store *core.Store

	events     []core.Event
	blind      bool
	blindSince time.Time
	lastTick   time.Time

	probe    func(core.Device, time.Duration) []checks.Part
	slots    chan struct{}
	dirty    map[string]bool // devices changed since the last push
	newEvs   []core.Event
	cfgDirty bool
	subs     map[chan []byte]bool

	onAlert    func(title, text string, bad bool) // Windows notification
	onRemote   func(title, text string, bad bool) // Telegram, Discord and email
	onEscalate func(title, text string)           // nobody acknowledged an outage
	onTally    func(Tally)
	onEvent    func(core.Event) // every event, for the Wazuh link; must not block

	area     map[string]string // device id -> the area it is in, for grouping
	quiet    bool              // inside quiet hours at the last flush
	quietEnd time.Time         // when the last quiet hours ended
	held     []string          // alerts held during quiet hours

	maintOn   map[string]bool // maintenance switches seen on: "m:"+map, "d:"+device
	maintSeen bool
	alerts    []core.Event
	alertAt   time.Time
	tally     Tally
}

type Tally struct {
	Up, Warn, Down, Unreach, Paused, Unknown int
	Blind                                    bool
}

func NewEngine(s *core.Store) *Engine {
	return &Engine{
		cfg: core.DefaultConfig(), devs: map[string]*Run{}, store: s, probe: checks.Probe,
		slots: make(chan struct{}, 64), dirty: map[string]bool{}, subs: map[chan []byte]bool{},
		maintOn: map[string]bool{},
	}
}

// SetConfig swaps in a new drawing and keeps the state of devices that stay.
func (e *Engine) SetConfig(c *core.Config, now time.Time) {
	e.cfg = c
	e.area = map[string]string{}
	for _, d := range c.Devices {
		if a := c.AreaOf(d); a != "" {
			e.area[d.ID] = a
		}
	}
	e.ups, e.downs = map[string][]string{}, map[string][]string{}
	for _, l := range c.Links {
		if l.Dep {
			e.ups[l.B] = append(e.ups[l.B], l.A)
			e.downs[l.A] = append(e.downs[l.A], l.B)
		}
	}
	keep := map[string]bool{}
	fresh := 0
	for _, d := range c.Devices {
		keep[d.ID] = true
		r := e.devs[d.ID]
		if r == nil {
			r = &Run{d: d, status: stUnknown, since: now, ms: -1, next: now.Add(time.Duration(fresh) * 40 * time.Millisecond)}
			fresh++
			e.devs[d.ID] = r
			if d.Paused {
				r.status = stPaused
			}
			e.dirty[d.ID] = true
			continue
		}
		old := r.d
		r.d = d
		if d.Paused != old.Paused {
			r.reset()
			if d.Paused {
				e.set(r, stPaused, "", now, now)
			} else {
				e.set(r, stUnknown, "", now, now)
				r.next = now
			}
		} else if d.Addr != old.Addr || d.HTTP != old.HTTP || d.Ping != old.Ping || !sameInts(d.TCP, old.TCP) {
			r.reset()
			r.next = now
			if d.Addr != old.Addr && !d.Paused { // a different target starts clean
				r.status, r.since, r.reason = stUnknown, now, ""
				r.raw = nil
			}
		}
		if lim := now.Add(e.interval(r)); r.next.After(lim) {
			r.next = lim
		}
		e.dirty[d.ID] = true
	}
	for id := range e.devs {
		if !keep[id] {
			delete(e.devs, id)
		}
	}
	e.cfgDirty = true
}

func sameInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (r *Run) reset() {
	r.drops, r.flapping = nil, false
	r.fails, r.warns, r.goods, r.holds = 0, 0, 0, 0
	r.firstFail, r.lastOK, r.last = time.Time{}, time.Time{}, time.Time{}
	r.parts, r.ms = nil, -1
}

func (r *Run) checkable() bool {
	d := r.d
	return !d.Paused && ((d.Addr != "" && (d.Ping || len(d.TCP) > 0)) || d.HTTP != "")
}

func (r *Run) target() string {
	if r.d.Addr == "" && r.d.HTTP != "" {
		h := strings.TrimPrefix(strings.TrimPrefix(r.d.HTTP, "https://"), "http://")
		h, _, _ = strings.Cut(h, "/")
		h, _, _ = strings.Cut(h, ":")
		return h
	}
	return r.d.Addr
}

func (e *Engine) timeout(d core.Device) time.Duration {
	ms := d.Timeout
	if ms == 0 {
		ms = e.cfg.Settings.Timeout
	}
	return time.Duration(ms) * time.Millisecond
}

func (e *Engine) fails(r *Run) int {
	if r.d.Fails > 0 {
		return r.d.Fails
	}
	return e.cfg.Settings.Fails
}

func (e *Engine) interval(r *Run) time.Duration {
	s := r.d.Interval
	if s == 0 {
		s = e.cfg.Settings.Interval
	}
	return time.Duration(s) * time.Second
}

// Loop runs until stop is closed.
func (e *Engine) Loop(stop <-chan struct{}) {
	t := time.NewTicker(250 * time.Millisecond)
	save := time.NewTicker(5 * time.Minute)
	defer t.Stop()
	defer save.Stop()
	n := 0
	for {
		select {
		case <-stop:
			return
		case <-save.C:
			e.SaveHistory()
		case <-t.C:
			now := time.Now()
			e.mu.Lock()
			due := e.tick(now)
			waits := make([]time.Duration, len(due))
			for i, d := range due {
				waits[i] = e.timeout(d)
			}
			e.mu.Unlock()
			for i, d := range due {
				go func() {
					e.slots <- struct{}{}
					began := time.Now()
					parts := e.probe(d, waits[i])
					<-e.slots
					e.mu.Lock()
					e.apply(d, parts, began, time.Now())
					e.mu.Unlock()
				}()
			}
			if n++; n%2 == 0 {
				e.flush(now)
			}
		}
	}
}

// tick returns the devices whose turn it is.
func (e *Engine) tick(now time.Time) []core.Device {
	// Round(0) drops the monotonic clock, so a sleeping PC shows as a jump.
	if !e.lastTick.IsZero() {
		if gap := now.Round(0).Sub(e.lastTick.Round(0)); gap > 45*time.Second {
			e.log(core.Event{T: e.lastTick.Unix(), Kind: "sleep", Dur: int64(gap.Seconds())})
			for _, r := range e.devs {
				r.fails, r.warns, r.goods, r.holds = 0, 0, 0, 0
				r.firstFail, r.lastOK = time.Time{}, time.Time{}
				r.next = now.Add(10 * time.Second) // let Wi-Fi or VPN come back first
			}
		}
	}
	e.lastTick = now
	e.maintTick(now)
	var due []core.Device
	for _, r := range e.devs {
		if !r.busy && !now.Before(r.next) && r.checkable() {
			r.busy = true
			r.next = now.Add(e.interval(r))
			due = append(due, r.d)
		}
	}
	return due
}

// apply takes the result of one round of checks.
func (e *Engine) apply(d core.Device, parts []checks.Part, began, now time.Time) {
	r := e.devs[d.ID]
	if r == nil {
		return
	}
	r.busy = false
	if r.d.Paused || r.d.Addr != d.Addr || r.d.HTTP != d.HTTP || len(parts) == 0 {
		r.next = now
		return
	}
	// A check that was in flight while the PC slept says nothing.
	if now.Round(0).Sub(began.Round(0)) > 40*time.Second {
		return
	}
	r.last, r.parts = now, parts
	e.dirty[r.d.ID] = true

	alive, ms := false, -1.0
	var bad []string
	for _, p := range parts {
		if p.OK {
			if !alive {
				ms = p.Ms
			}
			alive = true
		} else {
			bad = append(bad, p.Name+": "+p.Note)
		}
	}
	r.ms = ms
	// Strict: a server whose service is closed is down, even if it pings.
	strict := r.d.Strict && len(bad) > 0 && alive
	if strict {
		alive = false
		r.lastOK = now // it answered, so the path to it works
		if e.blind && (core.IsPrivate(r.target()) || !e.privateWitness()) {
			e.endBlind(now)
		}
	}

	if alive {
		r.lastOK, r.fails, r.holds, r.firstFail = now, 0, 0, time.Time{}
		if e.blind && (core.IsPrivate(r.target()) || !e.privateWitness()) {
			e.endBlind(now)
		}
		slow := r.d.SlowMs
		if slow == 0 {
			slow = e.cfg.Settings.SlowMs
		}
		why := strings.Join(bad, ", ")
		if why == "" && ms >= float64(slow) {
			why = "slow"
		}
		if why != "" {
			r.warns++
			r.goods = 0
		} else {
			r.goods++
			r.warns = 0
		}
		switch r.status {
		case stUnknown, stDown, stUnreach:
			to := stUp
			if len(bad) > 0 {
				to = stWarn
			}
			was := r.status
			e.set(r, to, pick(to == stWarn, why, ""), now, now)
			if was != stUnknown {
				e.hurry(e.downs[r.d.ID], now, 400)
			}
		case stUp:
			if r.warns >= 3 {
				e.set(r, stWarn, why, now, now)
			} else if r.warns > 0 && len(bad) > 0 {
				r.next = now.Add(e.retryGap(r))
			}
		case stWarn:
			if r.goods >= 2 {
				e.set(r, stUp, "", now, now)
			} else if why != "" {
				r.reason = why
			}
		}
		e.calm(r, now)
	} else {
		r.fails++
		r.warns, r.goods = 0, 0
		if r.firstFail.IsZero() {
			r.firstFail = began
		}
		need := e.fails(r)
		switch {
		case r.status == stDown:
			r.reason = strings.Join(bad, ", ")
			e.calm(r, now)
		case r.fails < need:
			r.next = now.Add(e.retryGap(r))
		default:
			e.judge(r, strings.Join(bad, ", "), now)
		}
	}
	if !e.blind || alive || strict {
		r.record(now, alive, ms)
	}
}

func pick[T any](c bool, a, b T) T {
	if c {
		return a
	}
	return b
}

// retryGap re-checks a suspect quickly instead of waiting a whole interval.
func (e *Engine) retryGap(r *Run) time.Duration { return min(e.interval(r), 3*time.Second) }

// judge decides what a silent device means: down, unreachable, or that this
// PC itself cannot see the network.
func (e *Engine) judge(r *Run, why string, now time.Time) {
	hold := func(ids []string) {
		e.hurry(ids, now, 25)
		r.holds++
		r.next = now.Add(2 * time.Second)
	}

	if ups := e.activeUps(r.d.ID); len(ups) > 0 {
		dead, names := 0, []string{}
		var ask []string
		for _, u := range ups {
			if u.lastOK.After(r.firstFail) {
				e.down(r, why, now) // the path to it works, so the device itself is down
				return
			}
			if u.status == stDown || u.status == stUnreach {
				dead++
				names = append(names, u.d.Name)
			} else {
				ask = append(ask, u.d.ID)
			}
		}
		if dead == len(ups) {
			sort.Strings(names)
			e.set(r, stUnreach, "behind "+strings.Join(names, " and "), r.firstFail, now)
			return
		}
		if e.blind {
			return
		}
		if r.holds < 12 {
			hold(ask)
			return
		}
		e.down(r, why, now)
		return
	}

	// Top of the tree. Before calling it down, make sure this PC can still
	// see something else on the same side of the network.
	if e.blind {
		return
	}
	private := core.IsPrivate(r.target())
	onlyPrivate := e.privateWitness()
	var ask []string
	others, silent := 0, 0
	for _, o := range e.devs {
		if o == r || !o.checkable() || (onlyPrivate && !core.IsPrivate(o.target())) {
			continue
		}
		if o.lastOK.After(r.firstFail) && (!private || core.IsPrivate(o.target())) {
			e.down(r, why, now)
			return
		}
		others++
		if o.failing() && o.last.After(r.firstFail) {
			silent++
		} else {
			ask = append(ask, o.d.ID)
		}
	}
	if others < 2 {
		e.down(r, why, now)
		return
	}
	if silent == others {
		e.blind, e.blindSince = true, r.firstFail
		e.log(core.Event{T: r.firstFail.Unix(), Kind: "blind"})
		if !e.allMaint() {
			e.alerts = append(e.alerts, core.Event{Kind: "blind"})
		}
		return
	}
	if r.holds < 60 {
		hold(ask)
		return
	}
	e.down(r, why, now)
}

// privateWitness: with three or more devices on private addresses, only those
// prove that this PC can see the work network. 8.8.8.8 also answers from home.
func (e *Engine) privateWitness() bool {
	n := 0
	for _, o := range e.devs {
		if o.checkable() && core.IsPrivate(o.target()) {
			if n++; n >= 3 {
				return true
			}
		}
	}
	return false
}

func (e *Engine) endBlind(now time.Time) {
	e.blind = false
	e.log(core.Event{T: now.Unix(), Kind: "sight", Dur: int64(now.Sub(e.blindSince).Seconds())})
	if !e.allMaint() {
		e.alerts = append(e.alerts, core.Event{Kind: "sight"})
	}
	i := 0
	for _, r := range e.devs {
		r.fails, r.holds, r.firstFail = 0, 0, time.Time{}
		if r.checkable() {
			r.next = now.Add(time.Second + time.Duration(i)*20*time.Millisecond)
			i++
		}
		e.dirty[r.d.ID] = true
	}
}

// activeUps lists the monitored devices directly upstream. It looks through
// devices that are paused or have no address, such as an unmanaged switch.
func (e *Engine) activeUps(id string) []*Run {
	var out []*Run
	seen := map[string]bool{id: true}
	var walk func(string)
	walk = func(at string) {
		for _, u := range e.ups[at] {
			r := e.devs[u]
			if r == nil || seen[u] {
				continue
			}
			seen[u] = true
			if r.checkable() {
				out = append(out, r)
			} else {
				walk(u)
			}
		}
	}
	walk(id)
	return out
}

func (e *Engine) hurry(ids []string, now time.Time, limit int) {
	for i, id := range ids {
		if i >= limit {
			return
		}
		if r := e.devs[id]; r != nil {
			if at := now.Add(time.Duration(i) * 20 * time.Millisecond); r.next.After(at) {
				r.next = at
			}
		}
	}
}

func (e *Engine) down(r *Run, why string, now time.Time) {
	e.set(r, stDown, why, r.firstFail, now)
	e.hurry(e.downs[r.d.ID], now, 400)
}

// set moves a device to a new state. at is when the change really began.
func (e *Engine) set(r *Run, to, reason string, at, now time.Time) {
	r.reason = reason
	e.dirty[r.d.ID] = true
	if r.status == to {
		return
	}
	from, since := r.status, r.since
	if at.Before(since) || at.IsZero() {
		at = now
	}
	r.status, r.since = to, at
	if to != stDown {
		r.ackBy, r.ackAt, r.escalated = "", 0, false
	}

	// Right after a start or an un-pause: say nothing about what is fine.
	if from == stUnknown && (to == stUp || to == stPaused) || to == stUnknown {
		return
	}
	ev := core.Event{T: at.Unix(), Kind: "dev", Dev: r.d.ID, Name: r.d.Name, From: from, To: to, Reason: reason}
	if from != stUnknown {
		ev.Dur = int64(at.Sub(since).Seconds())
	}
	// Planned work: log it, but no alert, and it does not count as flapping.
	if e.inMaint(r.d, now) {
		ev.Maint = true
		e.log(ev)
		return
	}
	e.log(ev)
	if to == stDown && e.drop(r, at, now) {
		return // the flap alert stands for this drop
	}
	if !r.flapping && (to == stDown || (from == stDown && (to == stUp || to == stWarn))) {
		e.alerts = append(e.alerts, ev)
	}
}

// drop counts a fall to down, and reports whether it starts flapping.
func (e *Engine) drop(r *Run, at, now time.Time) bool {
	keep := r.drops[:0]
	for _, t := range r.drops {
		if now.Sub(t) < flapWindow {
			keep = append(keep, t)
		}
	}
	r.drops = append(keep, at)
	if r.flapping || len(r.drops) < flapCount {
		return false
	}
	r.flapping = true
	ev := core.Event{T: now.Unix(), Kind: "flap", Dev: r.d.ID, Name: r.d.Name, Reason: core.Itoa(len(r.drops)) + " times in " + core.Span(int64(flapWindow.Seconds()))}
	e.log(ev)
	e.alerts = append(e.alerts, ev)
	return true
}

// calm ends flapping once a device has kept one state for flapCalm. If that
// state is down, it is alerted as an outage after all.
func (e *Engine) calm(r *Run, now time.Time) {
	if !r.flapping || now.Sub(r.since) < flapCalm || (r.status != stUp && r.status != stWarn && r.status != stDown) {
		return
	}
	r.flapping, r.drops = false, nil
	ev := core.Event{T: now.Unix(), Kind: "steady", Dev: r.d.ID, Name: r.d.Name, To: r.status, Reason: r.reason}
	if e.inMaint(r.d, now) {
		ev.Maint = true
		e.log(ev)
	} else {
		e.log(ev)
		e.alerts = append(e.alerts, ev)
	}
	e.dirty[r.d.ID] = true
}

func (e *Engine) log(ev core.Event) {
	e.events = append(e.events, ev)
	if len(e.events) > 6000 {
		e.events = append([]core.Event(nil), e.events[1000:]...)
	}
	e.newEvs = append(e.newEvs, ev)
	if e.onEvent != nil {
		e.onEvent(ev)
	}
	if e.store != nil {
		e.store.AppendEvent(ev)
	}
}

func tenth(ms float64) uint16 { return uint16(min(math.Max(ms, 0)*10, msFail-1)) }

func (r *Run) record(now time.Time, alive bool, ms float64) {
	t := uint32(now.Unix())
	v := uint16(msFail)
	if alive {
		v = tenth(ms)
	}
	r.raw = append(r.raw, Sample{t, v})
	if n := 0; len(r.raw) > 0 && r.raw[0].T+rawKeep+600 < t {
		for n < len(r.raw) && r.raw[n].T+rawKeep < t {
			n++
		}
		r.raw = append([]Sample(nil), r.raw[n:]...)
	}

	// Downtime during planned maintenance does not lower uptime.
	isDown := (r.status == stDown || r.status == stUnreach) && !r.maint
	bt := t - t%bucketSec
	if len(r.buckets) == 0 || r.buckets[len(r.buckets)-1].T < bt {
		r.buckets = append(r.buckets, Bucket{T: bt})
		if len(r.buckets) > bucketKeep+288 {
			r.buckets = append([]Bucket(nil), r.buckets[288:]...)
		}
	}
	b := &r.buckets[len(r.buckets)-1]
	if b.N < math.MaxUint16 {
		b.N++
		if alive {
			k := uint32(b.N - b.Lost) // answered so far, this one included
			b.Avg = uint16((uint32(b.Avg)*(k-1) + uint32(v)) / k)
			b.Max = max(b.Max, v)
		} else {
			b.Lost++
		}
		if isDown {
			b.Down++
		}
	}

	y, m, dd := now.Date()
	mid := uint32(time.Date(y, m, dd, 0, 0, 0, 0, now.Location()).Unix())
	if len(r.days) == 0 || r.days[len(r.days)-1].T < mid {
		r.days = append(r.days, Day{T: mid})
		if len(r.days) > dayKeep {
			r.days = append([]Day(nil), r.days[len(r.days)-dayKeep:]...)
		}
	}
	y2 := &r.days[len(r.days)-1]
	y2.N++
	if !alive {
		y2.Lost++
	}
	if isDown {
		y2.Down++
	}
}

// Stats holds percentages, or -1 when there is nothing to measure yet.
type Stats struct {
	Up24   float64 `json:"up24"`
	Up7    float64 `json:"up7"`
	Up30   float64 `json:"up30"`
	Loss24 float64 `json:"loss24"`
	Avg24  float64 `json:"avg24"`
}

func (r *Run) stats(now time.Time) Stats {
	t := now.Unix()
	var n1, l1, d1, n7, d7, n30, d30 uint64
	var sum, cnt float64
	for i := len(r.buckets) - 1; i >= 0; i-- {
		b := r.buckets[i]
		age := t - int64(b.T)
		if age > 7*86400 {
			break
		}
		n7 += uint64(b.N)
		d7 += uint64(b.Down)
		if age <= 86400 {
			n1 += uint64(b.N)
			l1 += uint64(b.Lost)
			d1 += uint64(b.Down)
			k := float64(b.N - b.Lost)
			sum += float64(b.Avg) / 10 * k
			cnt += k
		}
	}
	for i := len(r.days) - 1; i >= 0 && t-int64(r.days[i].T) <= 30*86400; i-- {
		n30 += uint64(r.days[i].N)
		d30 += uint64(r.days[i].Down)
	}
	pct := func(part, all uint64) float64 {
		if all == 0 {
			return -1
		}
		return 100 * float64(part) / float64(all)
	}
	s := Stats{Up24: pct(n1-d1, n1), Up7: pct(n7-d7, n7), Up30: pct(n30-d30, n30), Loss24: pct(l1, n1), Avg24: -1}
	if cnt > 0 {
		s.Avg24 = sum / cnt
	}
	return s
}

// ---------- Pushing changes to the window and the tray ----------

type Live struct {
	ID     string        `json:"id"`
	Status string        `json:"s"`
	Since  int64         `json:"since"`
	Reason string        `json:"why,omitempty"`
	Ms     float64       `json:"ms"`
	Last   int64         `json:"last"`
	Sus    bool          `json:"sus,omitempty"`   // missed a check, being verified
	Flap   bool          `json:"flap,omitempty"`  // keeps going down and up; alerts on hold
	Maint  bool          `json:"maint,omitempty"` // planned maintenance: no alerts
	Until  int64         `json:"until,omitempty"` // when maintenance ends, 0 = when turned off
	Ack    string        `json:"ack,omitempty"`   // who acknowledged this outage
	AckAt  int64         `json:"ackAt,omitempty"`
	Esc    bool          `json:"esc,omitempty"` // escalated: nobody acknowledged in time
	Parts  []checks.Part `json:"parts,omitempty"`
}

func (r *Run) live() Live {
	l := Live{ID: r.d.ID, Status: r.status, Since: r.since.Unix(), Reason: r.reason, Ms: math.Round(r.ms*10) / 10, Parts: r.parts}
	if !r.last.IsZero() {
		l.Last = r.last.Unix()
	}
	l.Sus = r.fails > 0 && r.status != stDown && r.status != stUnreach
	l.Flap = r.flapping
	l.Maint = r.maint
	l.Ack, l.AckAt, l.Esc = r.ackBy, r.ackAt, r.escalated
	if r.maint {
		l.Until = r.maintUntil
	}
	return l
}

type push struct {
	Now    int64        `json:"now"`
	Live   []Live       `json:"live,omitempty"`
	Events []core.Event `json:"events,omitempty"`
	Rev    int          `json:"rev,omitempty"`
	Blind  int64        `json:"blind"` // unix time, 0 = can see the network
}

func (e *Engine) blindAt() int64 {
	if e.blind {
		return e.blindSince.Unix()
	}
	return 0
}

func (e *Engine) flush(now time.Time) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if len(e.dirty) > 0 || len(e.newEvs) > 0 || e.cfgDirty {
		p := push{Now: now.Unix(), Events: e.newEvs, Blind: e.blindAt()}
		for id := range e.dirty {
			if r := e.devs[id]; r != nil {
				p.Live = append(p.Live, r.live())
			}
		}
		if e.cfgDirty {
			p.Rev = e.cfg.Rev
		}
		e.dirty, e.newEvs, e.cfgDirty = map[string]bool{}, nil, false
		if len(e.subs) > 0 {
			b, _ := json.Marshal(p)
			for ch := range e.subs {
				select {
				case ch <- b:
				default: // window stopped reading: drop it, it will reconnect
					delete(e.subs, ch)
					close(ch)
				}
			}
		}
		if t := e.count(); t != e.tally {
			e.tally = t
			if e.onTally != nil {
				e.onTally(t)
			}
		}
	}

	st := e.cfg.Settings
	wasQuiet := e.quiet
	e.quiet = st.Quiet(now)
	if wasQuiet && !e.quiet {
		e.quietEnd = now
		e.sendHeld()
	}

	// Group alerts that arrive together into one popup and one message.
	if len(e.alerts) == 0 {
		e.alertAt = time.Time{}
	} else if e.alertAt.IsZero() {
		e.alertAt = now.Add(4 * time.Second)
	} else if now.After(e.alertAt) {
		var area map[string]string
		if st.GroupAreas {
			area = e.area
		}
		if title, text, bad := alertText(e.alerts, area); title != "" {
			if e.onAlert != nil && st.Popups {
				go e.onAlert(title, text, bad)
			}
			if e.onRemote != nil {
				if e.quiet && (st.QuietBreak == 0 || downs(e.alerts) < st.QuietBreak) {
					e.hold(now, title, text)
				} else {
					e.onRemote(title, text, bad) // queues, never blocks
				}
			}
		}
		e.alerts, e.alertAt = nil, time.Time{}
	}
	e.escalate(now)
}

// downs counts the devices an alert batch says went down.
func downs(evs []core.Event) int {
	n := 0
	for _, v := range evs {
		if v.Kind == "stilldown" || (v.Kind == "dev" || v.Kind == "steady") && v.To == stDown {
			n++
		}
	}
	return n
}

// hold keeps an alert for the summary at the end of quiet hours.
func (e *Engine) hold(now time.Time, title, text string) {
	line := now.Format("15:04") + " " + title
	if first, _, _ := strings.Cut(text, "\n"); first != "" {
		line += ": " + first
	}
	if len(e.held) < 30 {
		e.held = append(e.held, line)
	} else if len(e.held) == 30 {
		e.held = append(e.held, "and more")
	}
}

// sendHeld sends one summary of what happened during quiet hours.
func (e *Engine) sendHeld() {
	if len(e.held) == 0 || e.onRemote == nil {
		e.held = nil
		return
	}
	t := e.count()
	now := "Now everything is up."
	if t.Down > 0 {
		var names []string
		for _, r := range e.devs {
			if r.status == stDown {
				names = append(names, r.d.Name)
			}
		}
		sort.Strings(names)
		if len(names) > 8 {
			names = append(names[:8], "and "+core.Itoa(len(names)-8)+" more")
		}
		now = "Still down now: " + strings.Join(names, ", ")
	}
	n := len(e.held)
	if e.held[n-1] == "and more" {
		n--
	}
	e.onRemote(pick(n == 1, "1 alert during quiet hours", core.Itoa(n)+" alerts during quiet hours"), strings.Join(e.held, "\n")+"\n"+now, t.Down > 0)
	e.held = nil
}

// escalate sends once for each device that has been down longer than the
// setting, with nobody acknowledging it. Quiet hours, maintenance, flapping
// and a PC that sees nothing hold it back; after quiet hours the time starts
// again from their end.
func (e *Engine) escalate(now time.Time) {
	m := e.cfg.Settings.EscalateMin
	if m <= 0 || e.onEscalate == nil || e.quiet || e.blind {
		return
	}
	var names []string
	var ids []string
	for id, r := range e.devs {
		if r.status != stDown || r.maint || r.flapping || r.ackBy != "" || r.escalated {
			continue
		}
		start := r.since
		if e.quietEnd.After(start) {
			start = e.quietEnd
		}
		if now.Sub(start) >= time.Duration(m)*time.Minute {
			r.escalated = true
			e.dirty[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return
	}
	sort.Slice(ids, func(i, j int) bool { return e.devs[ids[i]].since.Before(e.devs[ids[j]].since) })
	for _, id := range ids {
		r := e.devs[id]
		names = append(names, r.d.Name+" (down "+core.Span(int64(now.Sub(r.since).Seconds()))+")")
		e.log(core.Event{T: now.Unix(), Kind: "escalate", Dev: id, Name: r.d.Name, Dur: int64(now.Sub(r.since).Seconds())})
	}
	title := pick(len(names) == 1, "Still down, nobody acknowledged: "+e.devs[ids[0]].d.Name, core.Itoa(len(names))+" devices still down, nobody acknowledged")
	text := strings.Join(names, "\n") + "\nAcknowledge it in Fanar to stop this message."
	e.onEscalate(title, text) // queues, never blocks
}

func alertText(evs []core.Event, area map[string]string) (title, text string, bad bool) {
	var down, up, flap, wanBad, wanOK, due, saved []string
	var downIDs []string
	after := false // a device is still down when its maintenance ended
	for _, v := range evs {
		switch {
		case v.Kind == "blind":
			return "No device answers", "This PC may be off the work network. Fanar is not recording outages until something answers.", true
		case v.Kind == "sight":
			title, text = "Devices answer again", "Fanar is recording again."
		case v.Kind == "wan" && v.To == "ok":
			wanOK = append(wanOK, v.Name+" "+v.What)
		case v.Kind == "wan":
			wanBad = append(wanBad, v.Name+" "+v.What+": "+v.Reason)
		case v.Kind == "expiry":
			due = append(due, v.Name+": "+v.What+" "+v.Reason)
		case v.Kind == "backup":
			saved = append(saved, v.Name+": "+v.Reason)
		case v.Kind == "flap":
			flap = append(flap, v.Name)
		case v.Kind == "steady" && v.To == stDown:
			down, downIDs = append(down, v.Name), append(downIDs, v.Dev)
		case v.Kind == "stilldown":
			down, downIDs = append(down, v.Name), append(downIDs, v.Dev)
			after = true
		case v.Kind == "steady":
			up = append(up, v.Name+" (steady again)")
		case v.To == stDown:
			down, downIDs = append(down, v.Name), append(downIDs, v.Dev)
		default:
			up = append(up, v.Name+" (was down "+core.Span(v.Dur)+")")
		}
	}
	list := func(a []string) string {
		if len(a) > 5 {
			return strings.Join(a[:5], ", ") + " and " + core.Itoa(len(a)-5) + " more"
		}
		return strings.Join(a, ", ")
	}
	lines := func(a []string) string {
		if len(a) > 8 {
			return strings.Join(a[:8], "\n") + "\nand " + core.Itoa(len(a)-8) + " more"
		}
		return strings.Join(a, "\n")
	}
	groups, one := byArea(down, downIDs, area)
	switch {
	case len(down) == 1:
		title, text = down[0]+" is down", ""
	case one != "":
		title, text = one+": "+core.Itoa(len(down))+" devices are down", list(down)
	case len(down) > 1 && len(groups) < len(down):
		title, text = core.Itoa(len(down))+" devices are down", list(groups)
	case len(down) > 1:
		title, text = core.Itoa(len(down))+" devices are down", list(down)
	}
	if len(up) > 0 {
		if title == "" || len(down) == 0 {
			title, text = pick(len(up) == 1, "Back up", core.Itoa(len(up))+" devices are back up"), list(up)
		} else {
			text = strings.TrimSpace(text + "\nBack up: " + list(up))
		}
	}
	if len(down) > 0 && text == "" {
		text = pick(after, "Its maintenance has ended, and it still does not answer.", "No answer to its checks.")
	} else if after {
		text = strings.TrimSpace(text + "\nMaintenance has ended for some of them.")
	}
	if len(flap) > 0 {
		hold := "Alerts for it are on hold until it stays up or down for " + core.Span(int64(flapCalm.Seconds())) + "."
		if len(flap) > 1 {
			hold = "Alerts for them are on hold until they stay up or down for " + core.Span(int64(flapCalm.Seconds())) + "."
		}
		if title == "" {
			title = pick(len(flap) == 1, flap[0]+" keeps going down and up", core.Itoa(len(flap))+" devices keep going down and up")
			text = pick(len(flap) == 1, hold, list(flap)+"\n"+hold)
		} else {
			text = strings.TrimSpace(text + "\nGoing down and up: " + list(flap))
		}
	}
	if len(wanBad) > 0 {
		if title == "" {
			title, text = pick(len(wanBad) == 1, "ISP link in trouble", core.Itoa(len(wanBad))+" ISP links in trouble"), lines(wanBad)
		} else {
			text = strings.TrimSpace(text + "\nISP links: " + list(wanBad))
		}
	}
	if len(wanOK) > 0 {
		if title == "" {
			title, text = pick(len(wanOK) == 1, "ISP link good again", core.Itoa(len(wanOK))+" ISP links good again"), list(wanOK)
		} else {
			text = strings.TrimSpace(text + "\nISP links good again: " + list(wanOK))
		}
	}
	if len(due) > 0 {
		if title == "" {
			title, text = pick(len(due) == 1, "Renewal coming up", core.Itoa(len(due))+" renewals coming up"), lines(due)
		} else {
			text = strings.TrimSpace(text + "\nRenewals: " + list(due))
		}
	}
	if len(saved) > 0 {
		if title == "" {
			title, text = pick(len(saved) == 1, "Configuration backup failed", core.Itoa(len(saved))+" configuration backups failed"), lines(saved)
		} else {
			text = strings.TrimSpace(text + "\nBackups failed: " + list(saved))
		}
	}
	return title, text, len(down) > 0 || len(flap) > 0 || len(wanBad) > 0 || len(due) > 0 || len(saved) > 0
}

// byArea folds devices of one area into one line, "Branch 7 (6 devices)".
// one is the area's name when every device is in the same area.
func byArea(names, ids []string, area map[string]string) (lines []string, one string) {
	if area == nil || len(names) < 2 {
		return names, ""
	}
	count, order := map[string]int{}, []string{}
	for _, id := range ids {
		a := area[id]
		if a != "" && count[a] == 0 {
			order = append(order, a)
		}
		count[a]++
	}
	if len(order) == 1 && count[""] == 0 {
		return names, order[0]
	}
	for _, a := range order {
		if count[a] == 1 {
			for i, id := range ids {
				if area[id] == a {
					lines = append(lines, names[i])
				}
			}
		} else {
			lines = append(lines, a+" ("+core.Itoa(count[a])+" devices)")
		}
	}
	for i, id := range ids {
		if area[id] == "" {
			lines = append(lines, names[i])
		}
	}
	return lines, ""
}

func (e *Engine) count() Tally {
	t := Tally{Blind: e.blind}
	for _, r := range e.devs {
		switch r.status {
		case stUp:
			t.Up++
		case stWarn:
			t.Warn++
		case stDown:
			t.Down++
		case stUnreach:
			t.Unreach++
		case stPaused:
			t.Paused++
		default:
			if r.checkable() {
				t.Unknown++
			}
		}
	}
	return t
}

// ---------- Planned maintenance ----------

// maintSource reports whether d is in maintenance, and until when. 0 means
// until someone turns it off.
func (e *Engine) maintSource(d core.Device, now time.Time) (bool, int64) {
	on, open := false, false
	var until int64
	add := func(m core.Maint) {
		if !m.Active(now) {
			return
		}
		on = true
		if m.Until == 0 {
			open = true
		}
		until = max(until, m.Until)
	}
	add(d.Maint)
	for _, m := range e.cfg.Maps {
		if _, ok := d.Pos[m.ID]; ok {
			add(m.Maint)
		}
	}
	if open {
		until = 0
	}
	return on, until
}

func (e *Engine) inMaint(d core.Device, now time.Time) bool {
	on, _ := e.maintSource(d, now)
	return on
}

// allMaint: every checked device is in maintenance, so "no device answers"
// is expected and needs no alert.
func (e *Engine) allMaint() bool {
	n := 0
	for _, r := range e.devs {
		if r.checkable() {
			if !r.maint {
				return false
			}
			n++
		}
	}
	return n > 0
}

// maintTick logs maintenance that starts or ends, and alerts for a device
// that is still down when its maintenance is over.
func (e *Engine) maintTick(now time.Time) {
	want := map[string]core.Event{}
	for _, m := range e.cfg.Maps {
		if m.Maint.Active(now) {
			want["m:"+m.ID] = core.Event{Kind: "maint", Map: m.ID, Name: m.Name, Until: m.Maint.Until}
		}
	}
	for _, r := range e.devs {
		if r.d.Maint.Active(now) {
			want["d:"+r.d.ID] = core.Event{Kind: "maint", Dev: r.d.ID, Name: r.d.Name, Until: r.d.Maint.Until}
		}
	}
	if e.maintSeen { // after a restart, carry on without logging it again
		keys := make([]string, 0, len(want))
		for k := range want {
			if !e.maintOn[k] {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		for _, k := range keys {
			ev := want[k]
			ev.T, ev.To = now.Unix(), "on"
			e.log(ev)
		}
		var gone []string
		for k := range e.maintOn {
			if _, ok := want[k]; !ok {
				gone = append(gone, k)
			}
		}
		sort.Strings(gone)
		for _, k := range gone {
			ev := core.Event{T: now.Unix(), Kind: "maint", To: "off"}
			id := k[2:]
			if k[0] == 'm' {
				ev.Map = id
				for _, m := range e.cfg.Maps {
					if m.ID == id {
						ev.Name = m.Name
					}
				}
			} else {
				ev.Dev = id
				if r := e.devs[id]; r != nil {
					ev.Name = r.d.Name
				}
			}
			e.log(ev)
		}
	}
	e.maintSeen = true
	e.maintOn = map[string]bool{}
	for k := range want {
		e.maintOn[k] = true
	}

	for _, r := range e.devs {
		on, until := e.maintSource(r.d, now)
		if on == r.maint && until == r.maintUntil {
			continue
		}
		was := r.maint
		r.maint, r.maintUntil = on, until
		e.dirty[r.d.ID] = true
		// Blind, this PC cannot tell, so it says nothing until it can see again.
		if was && !on && r.status == stDown && !e.blind {
			ev := core.Event{T: now.Unix(), Kind: "stilldown", Dev: r.d.ID, Name: r.d.Name, Reason: r.reason}
			e.log(ev)
			e.alerts = append(e.alerts, ev)
		}
	}
}

func (e *Engine) CheckNow(ids []string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(ids) == 0 {
		for id := range e.devs {
			ids = append(ids, id)
		}
	}
	e.hurry(ids, time.Now(), len(ids))
}
