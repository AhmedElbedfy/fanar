package isp

import (
	"encoding/gob"
	"math"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"fanar/internal/core"
)

// States of a link.
const (
	Unknown = "unknown" // no round finished yet
	OK      = "ok"
	Poor    = "poor" // loses more packets, or is slower, than its limits
	Down    = "down" // nothing answers
)

const (
	badRounds  = 3 // poor or down this many rounds in a row before it counts
	goodRounds = 2 // fine this many rounds in a row before it is ok again
	rawKeep    = 24 * 3600
	bucketSec  = 15 * 60
	bucketKeep = 31 * 24 * 4 // 31 days of 15-minute buckets
	gap        = 200 * time.Millisecond
	workers    = 16
	saveEvery  = 10 * time.Minute
)

// Round is one burst of pings. Times are in ms; Avg is -1 when nothing
// answered.
type Round struct {
	T      int64
	Sent   int
	Got    int
	Avg    float64
	Max    float64
	Jitter float64 // the mean change between answers that follow each other
}

// Loss is the share lost in percent.
func (r Round) Loss() float64 {
	if r.Sent == 0 {
		return 0
	}
	return 100 * float64(r.Sent-r.Got) / float64(r.Sent)
}

// Bucket sums 15 minutes of rounds. Times are tenths of a ms.
type Bucket struct {
	T                uint32
	Sent, Got        uint32
	SumAvg, Max, Jit uint32 // SumAvg is the sum of round averages, for Got rounds
	Rounds           uint16
	Answered         uint16 // rounds with at least one answer
}

// Hist is what is kept for one link.
type Hist struct {
	Addr    string
	Rounds  []Round
	Buckets []Bucket
}

type run struct {
	dev, devName string
	w            core.Wan
	state        string
	since        int64
	poorRun      int
	goodRun      int
	next         time.Time
	busy         bool
	gen          int
	paused       bool
	last         Round
	hist         *Hist
}

// Checker runs the rounds. Create it with New, call Sync with the map, then
// Loop.
type Checker struct {
	mu      sync.Mutex
	runs    map[string]*run
	every   time.Duration
	pings   int
	timeout time.Duration
	hpath   string
	saved   map[string]*Hist
	dirty   bool
	slots   chan struct{}

	// Ping is one echo request. Tests replace it.
	Ping func(addr string, timeout time.Duration) (float64, error)
	// Report logs a change of state and alerts. alert is false when the
	// device itself is down or this PC is off the network (see Quiet).
	Report func(ev core.Event, alert bool)
	// Quiet says the device is down, unreachable or can't be seen, so a
	// link alert would only repeat it.
	Quiet func(dev string) bool
}

func New(hpath string, ping func(string, time.Duration) (float64, error)) *Checker {
	c := &Checker{runs: map[string]*run{}, every: time.Minute, pings: 5, timeout: 1500 * time.Millisecond,
		hpath: hpath, saved: map[string]*Hist{}, slots: make(chan struct{}, workers), Ping: ping}
	c.load()
	return c
}

func key(dev, wan string) string { return dev + "/" + wan }

// Sync follows the map: which links to check, how often and how hard.
func (c *Checker) Sync(cfg *core.Config) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := cfg.Settings
	c.every = time.Duration(max(s.WanEvery, 30)) * time.Second
	c.pings = max(s.WanPings, 1)
	c.timeout = time.Duration(max(s.Timeout, 200)) * time.Millisecond
	keep := map[string]bool{}
	now := time.Now()
	n := 0
	for _, d := range cfg.Devices {
		for _, w := range d.Wans {
			k := key(d.ID, w.ID)
			keep[k] = true
			r := c.runs[k]
			if r == nil {
				r = &run{dev: d.ID, w: w, state: Unknown, since: now.Unix(), next: now.Add(time.Duration(n) * 300 * time.Millisecond)}
				n++
				if h := c.saved[k]; h != nil && h.Addr == w.Addr {
					r.hist = h
				}
				delete(c.saved, k)
				c.runs[k] = r
			}
			if r.w.Addr != w.Addr {
				r.hist, r.state, r.since, r.poorRun, r.goodRun, r.last = nil, Unknown, now.Unix(), 0, 0, Round{}
				r.gen++
				r.next = now
			}
			if r.hist == nil {
				r.hist = &Hist{Addr: w.Addr}
			}
			r.devName, r.w, r.paused = d.Name, w, d.Paused
			if lim := now.Add(c.every); r.next.After(lim) {
				r.next = lim
			}
		}
	}
	for k := range c.runs {
		if !keep[k] {
			delete(c.runs, k)
		}
	}
}

// Loop runs rounds until stop is closed.
func (c *Checker) Loop(stop <-chan struct{}) {
	t := time.NewTicker(time.Second)
	save := time.NewTicker(saveEvery)
	defer t.Stop()
	defer save.Stop()
	for {
		select {
		case <-stop:
			return
		case <-save.C:
			c.SaveHistory()
		case now := <-t.C:
			for _, r := range c.due(now) {
				go c.round(r)
			}
		}
	}
}

func (c *Checker) due(now time.Time) []*run {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []*run
	for _, r := range c.runs {
		if !r.busy && !r.paused && !now.Before(r.next) {
			r.busy, r.next = true, now.Add(c.every)
			out = append(out, r)
		}
	}
	return out
}

// CheckNow runs a round soon for every link of the device, or all links.
func (c *Checker) CheckNow(dev string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, r := range c.runs {
		if dev == "" || r.dev == dev {
			r.next = time.Now()
		}
	}
}

func (c *Checker) round(r *run) {
	c.slots <- struct{}{}
	defer func() { <-c.slots }()
	c.mu.Lock()
	addr, n, wait, gen := r.w.Addr, c.pings, c.timeout, r.gen
	c.mu.Unlock()
	res := Burst(addr, n, wait, c.Ping)
	c.mu.Lock()
	r.busy = false
	if c.runs[key(r.dev, r.w.ID)] != r || r.gen != gen {
		c.mu.Unlock()
		return
	}
	ev, alert := c.apply(r, res)
	c.mu.Unlock()
	if ev != nil && c.Report != nil {
		if alert && c.Quiet != nil && c.Quiet(ev.Dev) {
			alert = false
		}
		c.Report(*ev, alert)
	}
}

// Burst sends n pings to addr, one after another, and sums them up.
func Burst(addr string, n int, timeout time.Duration, ping func(string, time.Duration) (float64, error)) Round {
	r := Round{T: time.Now().Unix(), Sent: n, Avg: -1}
	var sum, jit, prev float64
	jits := 0
	for i := 0; i < n; i++ {
		if i > 0 {
			time.Sleep(gap)
		}
		ms, err := ping(addr, timeout)
		if err != nil {
			prev = -1
			continue
		}
		if r.Got > 0 && prev >= 0 {
			jit += math.Abs(ms - prev)
			jits++
		}
		r.Got++
		sum += ms
		r.Max = math.Max(r.Max, ms)
		prev = ms
	}
	if r.Got > 0 {
		r.Avg = round1(sum / float64(r.Got))
		r.Max = round1(r.Max)
	}
	if jits > 0 {
		r.Jitter = round1(jit / float64(jits))
	}
	return r
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// verdict is what one round says about the link.
func verdict(w core.Wan, x Round) (string, string) {
	if x.Got == 0 {
		return Down, "no answer to " + core.Itoa(x.Sent) + " pings"
	}
	loss := x.Loss()
	why := []string{}
	if loss > float64(w.LossLimit()) {
		why = append(why, core.Itoa(int(math.Round(loss)))+"% lost")
	}
	if x.Avg > float64(w.MsLimit()) {
		why = append(why, core.Itoa(int(math.Round(x.Avg)))+" ms average")
	}
	if len(why) > 0 {
		return Poor, strings.Join(why, ", ")
	}
	return OK, ""
}

// apply keeps a round and decides the state. It returns an event when the
// state changes. c.mu is held.
func (c *Checker) apply(r *run, x Round) (*core.Event, bool) {
	r.last = x
	r.hist.add(x)
	c.dirty = true
	v, why := verdict(r.w, x)
	to := r.state
	if v == OK {
		r.poorRun, r.goodRun = 0, r.goodRun+1
		if r.state == Unknown || r.goodRun >= goodRounds {
			to = OK
		}
	} else {
		r.goodRun, r.poorRun = 0, r.poorRun+1
		if r.poorRun >= badRounds {
			to = v
		}
	}
	if to == r.state {
		return nil, false
	}
	from := r.state
	r.state, r.since = to, x.T
	if from == Unknown && to == OK {
		return nil, false // a link that starts fine says nothing
	}
	if to == OK {
		why = "good again"
	}
	ev := &core.Event{T: x.T, Kind: "wan", Dev: r.dev, Name: r.devName, What: r.w.Name, From: from, To: to, Reason: why}
	return ev, true
}

func (h *Hist) add(x Round) {
	h.Rounds = append(h.Rounds, x)
	cut := 0
	for cut < len(h.Rounds) && h.Rounds[cut].T < x.T-rawKeep {
		cut++
	}
	if cut > 0 {
		h.Rounds = append([]Round(nil), h.Rounds[cut:]...)
	}
	t := uint32(x.T - x.T%bucketSec)
	if len(h.Buckets) == 0 || h.Buckets[len(h.Buckets)-1].T != t {
		h.Buckets = append(h.Buckets, Bucket{T: t})
		if len(h.Buckets) > bucketKeep {
			h.Buckets = append([]Bucket(nil), h.Buckets[len(h.Buckets)-bucketKeep:]...)
		}
	}
	b := &h.Buckets[len(h.Buckets)-1]
	b.Sent += uint32(x.Sent)
	b.Got += uint32(x.Got)
	b.Rounds++
	if x.Got > 0 {
		b.Answered++
		b.SumAvg += uint32(x.Avg * 10)
		b.Max = max(b.Max, uint32(x.Max*10))
		b.Jit += uint32(x.Jitter * 10)
	}
}

// ---------- What the window sees ----------

// Live is the state of one link now.
type Live struct {
	Dev    string  `json:"dev"`
	Wan    string  `json:"wan"`
	Name   string  `json:"name"`
	Addr   string  `json:"addr"`
	State  string  `json:"state"`
	Since  int64   `json:"since"`
	Why    string  `json:"why,omitempty"`
	T      int64   `json:"t,omitempty"` // last round
	Loss   float64 `json:"loss"`        // percent, last round
	Avg    float64 `json:"avg"`         // ms, -1 = no answer
	Max    float64 `json:"max"`
	Jitter float64 `json:"jitter"`
	Loss24 float64 `json:"loss24"` // percent over 24 hours, -1 = no data
	Avg24  float64 `json:"avg24"`  // ms over 24 hours, -1 = no data
	Paused bool    `json:"paused,omitempty"`
	Limits [2]int  `json:"limits"` // loss %, ms
}

// View lists every link with its state now and its last 24 hours.
func (c *Checker) View() []Live {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := []Live{}
	for _, r := range c.runs {
		l := Live{Dev: r.dev, Wan: r.w.ID, Name: r.w.Name, Addr: r.w.Addr, State: r.state, Since: r.since, T: r.last.T,
			Loss: round1(r.last.Loss()), Avg: r.last.Avg, Max: r.last.Max, Jitter: r.last.Jitter, Loss24: -1, Avg24: -1, Paused: r.paused,
			Limits: [2]int{r.w.LossLimit(), r.w.MsLimit()}}
		if r.last.T == 0 {
			l.Avg = -1
		}
		if r.state == Poor || r.state == Down {
			_, l.Why = verdict(r.w, r.last)
		}
		var sent, got, n int
		var sum float64
		for _, x := range r.hist.Rounds {
			sent += x.Sent
			got += x.Got
			if x.Got > 0 {
				sum += x.Avg
				n++
			}
		}
		if sent > 0 {
			l.Loss24 = round1(100 * float64(sent-got) / float64(sent))
		}
		if n > 0 {
			l.Avg24 = round1(sum / float64(n))
		}
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Dev+out[i].Name < out[j].Dev+out[j].Name })
	return out
}

// Points gives a graph for one link: [time, avg ms, max ms, loss %, jitter ms],
// with -1 for no answer. rng is "24h", "7d" or "30d".
func (c *Checker) Points(dev, wan, rng string) ([][5]float64, int64, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	r := c.runs[key(dev, wan)]
	if r == nil {
		return nil, 0, false
	}
	now := time.Now().Unix()
	pts := [][5]float64{}
	if rng == "24h" || rng == "" {
		for _, x := range r.hist.Rounds {
			pts = append(pts, [5]float64{float64(x.T), x.Avg, pick(x.Got > 0, x.Max, -1), round1(x.Loss()), pick(x.Got > 1, x.Jitter, -1)})
		}
		return pts, int64(c.every.Seconds()), true
	}
	length, step := int64(7*86400), int64(bucketSec)
	if rng == "30d" {
		length, step = 30*86400, 3600
	}
	var cur Bucket
	put := func() {
		if cur.Rounds == 0 {
			return
		}
		p := [5]float64{float64(cur.T), -1, -1, round1(100 * float64(cur.Sent-cur.Got) / float64(max(cur.Sent, 1))), -1}
		if cur.Answered > 0 {
			p[1] = round1(float64(cur.SumAvg) / float64(cur.Answered) / 10)
			p[2] = float64(cur.Max) / 10
			p[4] = round1(float64(cur.Jit) / float64(cur.Answered) / 10)
		}
		pts = append(pts, p)
		cur = Bucket{}
	}
	for _, b := range r.hist.Buckets {
		if int64(b.T) < now-length {
			continue
		}
		t := b.T - b.T%uint32(step)
		if t != cur.T {
			put()
			cur.T = t
		}
		cur.Sent += b.Sent
		cur.Got += b.Got
		cur.SumAvg += b.SumAvg
		cur.Jit += b.Jit
		cur.Max = max(cur.Max, b.Max)
		cur.Rounds += b.Rounds
		cur.Answered += b.Answered
	}
	put()
	return pts, step, true
}

// Uptime gives the share of rounds with an answer, in percent, for one link
// since a time, from the 15-minute buckets. -1 means no data. Reports use it.
func (c *Checker) Uptime(dev, wan string, from int64) (up, loss float64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	r := c.runs[key(dev, wan)]
	if r == nil {
		return -1, -1
	}
	var rounds, answered, sent, got uint64
	for _, b := range r.hist.Buckets {
		if int64(b.T) >= from {
			rounds += uint64(b.Rounds)
			answered += uint64(b.Answered)
			sent += uint64(b.Sent)
			got += uint64(b.Got)
		}
	}
	if rounds == 0 {
		return -1, -1
	}
	return 100 * float64(answered) / float64(rounds), 100 * float64(sent-got) / float64(max(sent, 1))
}

func pick[T any](c bool, a, b T) T {
	if c {
		return a
	}
	return b
}

// ---------- isp-history.bin ----------

func (c *Checker) SaveHistory() {
	c.mu.Lock()
	if !c.dirty || c.hpath == "" {
		c.mu.Unlock()
		return
	}
	all := map[string]*Hist{}
	for k, r := range c.runs {
		all[k] = r.hist
	}
	var b strings.Builder
	err := gob.NewEncoder(&b).Encode(all)
	c.dirty = false
	c.mu.Unlock()
	if err == nil {
		core.WriteAtomic(c.hpath, []byte(b.String()))
	}
}

func (c *Checker) load() {
	if c.hpath == "" {
		return
	}
	f, err := os.Open(c.hpath)
	if err != nil {
		return
	}
	defer f.Close()
	var all map[string]*Hist
	if gob.NewDecoder(f).Decode(&all) != nil {
		f.Close()
		os.Rename(c.hpath, c.hpath+".damaged")
		return
	}
	for k, h := range all {
		if h != nil {
			c.saved[k] = h
		}
	}
}
