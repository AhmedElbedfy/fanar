package report

import (
	"encoding/json"
	"math"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"fanar/internal/core"
	"fanar/internal/incident"
)

// Source is what a report reads. The app passes the engine and the ISP
// checker; tests pass made-up numbers.
type Source struct {
	Config func() core.Config
	Totals func(from, to int64) map[string][3]uint64 // checks, checks while down, missed
	Events func() []core.Event
	ISP    func(dev, wan string, from int64) (up, loss float64)
	Notes  func(from int64) []incident.Outage // may be nil
}

// NoteRow is an outage in the period that someone wrote notes on.
type NoteRow struct {
	Device string `json:"device"`
	Start  int64  `json:"start"`
	Cause  string `json:"cause,omitempty"`
	Text   string `json:"text"`
	By     string `json:"by"`
}

// CauseWords are the causes as the report says them.
var CauseWords = map[string]string{"power": "Power", "isp": "ISP link", "hardware": "Hardware", "config": "Configuration change", "planned": "Planned work", "other": "Other"}

// Row is one device.
type Row struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Addr     string  `json:"addr"`
	Area     string  `json:"area"`
	Up       float64 `json:"up"` // percent, -1 = not checked
	Outages  int     `json:"outages"`
	DownSec  int64   `json:"downSec"`
	Longest  int64   `json:"longest"`
	StillOut bool    `json:"stillOut,omitempty"` // down when the period ended
}

// Area is one area (a branch, a site) and its devices.
type Area struct {
	Name    string  `json:"name"`
	Devices int     `json:"devices"`
	Up      float64 `json:"up"`
	Outages int     `json:"outages"`
	DownSec int64   `json:"downSec"`
	Rows    []Row   `json:"rows"`
}

// Link is one ISP link.
type Link struct {
	Device string  `json:"device"`
	Name   string  `json:"name"`
	Addr   string  `json:"addr"`
	Up     float64 `json:"up"`   // percent of rounds with an answer, -1 = no data
	Loss   float64 `json:"loss"` // percent of pings lost
}

type Report struct {
	From    int64     `json:"from"`
	To      int64     `json:"to"`
	Made    int64     `json:"made"`
	Days    int       `json:"days"`
	Devices int       `json:"devices"` // checked in the period
	Up      float64   `json:"up"`
	Outages int       `json:"outages"`
	DownSec int64     `json:"downSec"`
	Areas   []Area    `json:"areas"`
	Worst   []Row     `json:"worst"`
	Links   []Link    `json:"links"`
	Notes   []NoteRow `json:"notes"`
}

// Other is the area of devices that are in no area.
const Other = "Other devices"

// Period is the last days whole days before today, as local midnights.
func Period(now time.Time, days int) (from, to int64) {
	y, m, d := now.Date()
	end := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	return end.AddDate(0, 0, -days).Unix(), end.Unix()
}

func pct(part, all uint64) float64 {
	if all == 0 {
		return -1
	}
	return math.Round(10000*float64(part)/float64(all)) / 100
}

// Build makes the report for the time between from and to.
func Build(src Source, from, to int64) Report {
	cfg := src.Config()
	tot := src.Totals(from, to)
	r := Report{From: from, To: to, Made: time.Now().Unix(), Days: int((to - from + 3600) / 86400), Areas: []Area{}, Worst: []Row{}, Links: []Link{}, Notes: []NoteRow{}}

	// Outages from the log: each one is a fall to down and, later, its end.
	type out struct {
		n        int
		sec, max int64
		open     int64 // when the current one began, 0 = none
	}
	outs := map[string]*out{}
	evs := src.Events()
	sort.SliceStable(evs, func(i, j int) bool { return evs[i].T < evs[j].T })
	for _, ev := range evs {
		if ev.Kind != "dev" || ev.T >= to {
			continue
		}
		o := outs[ev.Dev]
		if o == nil {
			o = &out{}
			outs[ev.Dev] = o
		}
		if ev.To == "down" && !ev.Maint {
			o.open = ev.T
		} else if ev.From == "down" && o.open != 0 {
			start := max(o.open, from)
			if ev.T > from {
				d := ev.T - start
				o.sec += d
				o.max = max(o.max, d)
				o.n++
			}
			o.open = 0
		} else if ev.From == "down" {
			o.open = 0
		}
	}
	var all, down uint64
	areas := map[string]*Area{}
	for _, d := range cfg.Devices {
		t, ok := tot[d.ID]
		row := Row{ID: d.ID, Name: d.Name, Addr: d.Addr, Area: cfg.AreaOf(d), Up: -1}
		if row.Name == "" {
			row.Name = d.Addr
		}
		if row.Area == "" {
			row.Area = Other
		}
		if ok {
			row.Up = pct(t[0]-t[1], t[0])
			all += t[0]
			down += t[1]
		}
		if o := outs[d.ID]; o != nil {
			row.Outages, row.DownSec, row.Longest = o.n, o.sec, o.max
			if o.open != 0 && o.open < to {
				d := to - max(o.open, from)
				row.Outages++
				row.DownSec += d
				row.Longest = max(row.Longest, d)
				row.StillOut = true
			}
		}
		if !ok && row.Outages == 0 {
			continue // not checked in the period
		}
		a := areas[row.Area]
		if a == nil {
			a = &Area{Name: row.Area}
			areas[row.Area] = a
		}
		a.Rows = append(a.Rows, row)
		r.Devices++
		r.Outages += row.Outages
		r.DownSec += row.DownSec
		for _, w := range d.Wans {
			up, loss := src.ISP(d.ID, w.ID, from)
			r.Links = append(r.Links, Link{Device: row.Name, Name: w.Name, Addr: w.Addr, Up: round2(up), Loss: round2(loss)})
		}
	}
	r.Up = pct(all-down, all)
	for _, a := range areas {
		var n, dn uint64
		for _, row := range a.Rows {
			if t, ok := tot[row.ID]; ok {
				n += t[0]
				dn += t[1]
			}
			a.Outages += row.Outages
			a.DownSec += row.DownSec
		}
		a.Devices, a.Up = len(a.Rows), pct(n-dn, n)
		sort.Slice(a.Rows, func(i, j int) bool {
			if a.Rows[i].DownSec != a.Rows[j].DownSec {
				return a.Rows[i].DownSec > a.Rows[j].DownSec
			}
			return natural(a.Rows[i].Name, a.Rows[j].Name)
		})
		r.Areas = append(r.Areas, *a)
		for _, row := range a.Rows {
			if row.Outages > 0 || (row.Up >= 0 && row.Up < 100) {
				r.Worst = append(r.Worst, row)
			}
		}
	}
	sort.Slice(r.Areas, func(i, j int) bool {
		a, b := r.Areas[i], r.Areas[j]
		if (a.Name == Other) != (b.Name == Other) {
			return b.Name == Other
		}
		if a.DownSec != b.DownSec {
			return a.DownSec > b.DownSec
		}
		return natural(a.Name, b.Name)
	})
	sort.Slice(r.Worst, func(i, j int) bool {
		if r.Worst[i].DownSec != r.Worst[j].DownSec {
			return r.Worst[i].DownSec > r.Worst[j].DownSec
		}
		return r.Worst[i].Up < r.Worst[j].Up
	})
	if len(r.Worst) > 15 {
		r.Worst = r.Worst[:15]
	}
	sort.SliceStable(r.Links, func(i, j int) bool { return r.Links[i].Loss > r.Links[j].Loss })
	if src.Notes != nil {
		for _, o := range src.Notes(from) {
			if o.Start >= to {
				continue
			}
			var parts []string
			by := ""
			for _, n := range o.Notes {
				if n.Text != "" {
					parts = append(parts, n.Text)
				}
				by = n.By
			}
			name := o.Name
			for _, d := range cfg.Devices {
				if d.ID == o.Dev && d.Name != "" {
					name = d.Name
				}
			}
			r.Notes = append(r.Notes, NoteRow{Device: name, Start: o.Start, Cause: o.Cause(), Text: strings.Join(parts, " / "), By: by})
		}
	}
	return r
}

func round2(v float64) float64 {
	if v < 0 {
		return -1
	}
	return math.Round(v*100) / 100
}

// natural sorts "Branch 9" before "Branch 10".
func natural(a, b string) bool {
	x, y := strings.ToLower(a), strings.ToLower(b)
	for x != "" && y != "" {
		nx, ny := lead(x), lead(y)
		if nx != "" && ny != "" {
			if len(nx) != len(ny) {
				return len(nx) < len(ny)
			}
			if nx != ny {
				return nx < ny
			}
			x, y = x[len(nx):], y[len(ny):]
			continue
		}
		if x[0] != y[0] {
			return x[0] < y[0]
		}
		x, y = x[1:], y[1:]
	}
	return len(x) < len(y)
}

func lead(s string) string {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return strings.TrimLeft(s[:i], "0")
}

// PctText writes a percentage for people: "99.95%", "100%", "no data".
func PctText(v float64) string {
	switch {
	case v < 0:
		return "no data"
	case v >= 100:
		return "100%"
	case v > 99.99:
		return "99.99%"
	}
	return strings.TrimRight(strings.TrimRight(formatFloat(v, 2), "0"), ".") + "%"
}

func formatFloat(v float64, n int) string {
	p := math.Pow(10, float64(n))
	i := int64(math.Round(v * p))
	s := core.Itoa(int(i / int64(p)))
	frac := core.Itoa(int(i % int64(p)))
	for len(frac) < n {
		frac = "0" + frac
	}
	return s + "." + frac
}

// SpanText is a duration for people: "3 h 20 min", "none".
func SpanText(sec int64) string {
	if sec <= 0 {
		return "none"
	}
	return core.Span(sec)
}

// Title is the report's name with its days, "13 to 19 Dec 2026".
func Title(r Report) string {
	a, b := time.Unix(r.From, 0), time.Unix(r.To-1, 0)
	if a.Month() == b.Month() {
		return a.Format("2") + " to " + b.Format("2 Jan 2006")
	}
	return a.Format("2 Jan") + " to " + b.Format("2 Jan 2006")
}

// Text is the short version for Telegram, Discord and the email body.
func Text(r Report) string {
	var b strings.Builder
	b.WriteString("Uptime report, " + Title(r) + "\n")
	if r.Devices == 0 {
		b.WriteString("No device was checked in this period.")
		return b.String()
	}
	b.WriteString(core.Itoa(r.Devices) + " devices, " + PctText(r.Up) + " up on average, " + core.Itoa(r.Outages) + " outages, " + SpanText(r.DownSec) + " down in all.\n")
	if len(r.Worst) > 0 {
		b.WriteString("\nMost time down:\n")
		for _, w := range r.Worst[:min(5, len(r.Worst))] {
			b.WriteString("- " + w.Name)
			if w.Area != Other {
				b.WriteString(" (" + w.Area + ")")
			}
			b.WriteString(": " + PctText(w.Up) + ", " + core.Itoa(w.Outages) + " outages, " + SpanText(w.DownSec) + " down")
			if w.StillOut {
				b.WriteString(", still down")
			}
			b.WriteString("\n")
		}
	} else {
		b.WriteString("\nNo outages. Everything stayed up.\n")
	}
	var poor []string
	for _, l := range r.Links {
		if l.Loss >= 1 {
			poor = append(poor, l.Device+" "+l.Name+" "+PctText(l.Loss)+" lost")
		}
	}
	if len(poor) > 0 {
		b.WriteString("\nISP links losing pings: " + strings.Join(poor[:min(5, len(poor))], ", ") + "\n")
	}
	if len(r.Notes) > 0 {
		b.WriteString("\nNotes on outages:\n")
		for _, n := range r.Notes[:min(5, len(r.Notes))] {
			b.WriteString("- " + n.Device + ", " + time.Unix(n.Start, 0).Format("2 Jan 15:04"))
			if n.Cause != "" {
				b.WriteString(", " + CauseWords[n.Cause])
			}
			b.WriteString(": " + core.CutRunes(strings.ReplaceAll(n.Text, "\n", " "), 160) + "\n")
		}
	}
	b.WriteString("\nMaintenance time is not counted as downtime. The PDF has every area and device.")
	return b.String()
}

// ---------- Sending once a week ----------

// Sender sends the report: the notifier's Report.
type Sender func(title, text, file string, pdf []byte)

// Weekly sends the report on the day and hour in the settings, once.
type Weekly struct {
	mu   sync.Mutex
	path string // report.json: when it was last sent
	last int64
	src  Source
	send Sender
	now  func() time.Time
}

func NewWeekly(path string, src Source, send Sender) *Weekly {
	w := &Weekly{path: path, src: src, send: send, now: time.Now}
	var v struct{ Last int64 }
	if b, err := os.ReadFile(path); err == nil && json.Unmarshal(b, &v) == nil {
		w.last = v.Last
	}
	return w
}

// due is the latest time the report should have gone out, at or before now.
func due(s core.Settings, now time.Time) time.Time {
	y, m, d := now.Date()
	t := time.Date(y, m, d, s.ReportHour, 0, 0, 0, now.Location())
	for t.Weekday() != time.Weekday(s.ReportDay) || t.After(now) {
		t = t.AddDate(0, 0, -1)
	}
	return t
}

// Check sends the report if it is due and was not sent for this week.
// It reports whether it sent.
func (w *Weekly) Check() bool {
	s := w.src.Config().Settings
	if !s.ReportOn {
		return false
	}
	now := w.now()
	t := due(s, now)
	w.mu.Lock()
	if w.last >= t.Unix() || now.Sub(t) > 24*time.Hour { // sent, or Fanar was off that day
		w.mu.Unlock()
		return false
	}
	w.last = now.Unix()
	b, _ := json.Marshal(map[string]int64{"last": w.last})
	core.WriteAtomic(w.path, b)
	w.mu.Unlock()
	w.Send(now)
	return true
}

// Send builds the last 7 days' report and sends it now.
func (w *Weekly) Send(now time.Time) {
	from, to := Period(now, 7)
	r := Build(w.src, from, to)
	w.send("Uptime report, "+Title(r), Text(r), "fanar-uptime-"+time.Unix(to-1, 0).Format("2006-01-02")+".pdf", PDF(r))
}

// Loop checks every minute until stop is closed.
func (w *Weekly) Loop(stop <-chan struct{}) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			w.Check()
		}
	}
}
