package core

import (
	"errors"
	"fmt"
	"math"
	"net"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// ---------- What the user draws (saved in data/fanar.json) ----------

type Config struct {
	Rev      int      `json:"rev"`
	Settings Settings `json:"settings"`
	Maps     []Map    `json:"maps"`
	Devices  []Device `json:"devices"`
	Links    []Link   `json:"links"`
	Zones    []Zone   `json:"zones"`
}

type Settings struct {
	Interval int  `json:"interval"` // seconds between checks
	Timeout  int  `json:"timeout"`  // ms to wait for an answer
	Fails    int  `json:"fails"`    // missed checks in a row before "down"
	SlowMs   int  `json:"slowMs"`   // latency that counts as a warning
	Sound    bool `json:"sound"`
	Popups   bool `json:"popups"`
	// SNMP polls run on their own clock, every SnmpEvery seconds.
	SnmpEvery int `json:"snmpEvery"`
	// ISP links: a burst of WanPings pings every WanEvery seconds.
	WanEvery int `json:"wanEvery"`
	WanPings int `json:"wanPings"`
	// Certificates, licenses and dates warn this many days ahead.
	WarnDays int `json:"warnDays"`

	// Quiet hours hold Telegram, Discord and email alerts from QuietFrom to
	// QuietTo ("22:00", "07:00") and send one summary when they end. An
	// outage of QuietBreak devices or more at once still goes out; 0 = none.
	QuietOn    bool   `json:"quietOn"`
	QuietFrom  string `json:"quietFrom"`
	QuietTo    string `json:"quietTo"`
	QuietBreak int    `json:"quietBreak"`
	// A device down this many minutes that nobody acknowledged is sent
	// again as an escalation. 0 = off.
	EscalateMin int `json:"escalateMin"`
	// Devices in the same area go down together as one line: "Branch 7: 6
	// devices are down".
	GroupAreas bool `json:"groupAreas"`

	// The weekly uptime report goes out on ReportDay (0 Sunday to 6
	// Saturday) at ReportHour, to every alert service that is on.
	ReportOn   bool `json:"reportOn"`
	ReportDay  int  `json:"reportDay"`
	ReportHour int  `json:"reportHour"`
	// Configuration backups run each night at BackupHour (0 to 23).
	BackupHour int `json:"backupHour"`
	// A read-only status page for the helpdesk at /status, server mode only,
	// without signing in. StatusNames also lists device names under each map.
	StatusOn    bool   `json:"statusOn"`
	StatusNames bool   `json:"statusNames"`
	StatusTitle string `json:"statusTitle"`
}

// Quiet reports whether t is inside the quiet hours.
func (s Settings) Quiet(t time.Time) bool {
	if !s.QuietOn {
		return false
	}
	from, ok1 := minutes(s.QuietFrom)
	to, ok2 := minutes(s.QuietTo)
	if !ok1 || !ok2 || from == to {
		return false
	}
	m := t.Hour()*60 + t.Minute()
	if from < to {
		return m >= from && m < to
	}
	return m >= from || m < to // over midnight
}

// minutes reads "HH:MM" as minutes after midnight.
func minutes(s string) (int, bool) {
	t, err := time.Parse("15:04", s)
	if err != nil {
		return 0, false
	}
	return t.Hour()*60 + t.Minute(), true
}

type Map struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Maint Maint  `json:"maint"` // maintenance for every device on this map
	// Maps can sit inside each other, like Egypt > Cairo > Branch 7 > Rack.
	// Parent is the map this one is inside ("" = top). At is where it is
	// drawn on the parent, as one box with the state of everything inside.
	Parent string      `json:"parent,omitempty"`
	At     *[2]float64 `json:"at,omitempty"`
	Bg     *Backdrop   `json:"bg,omitempty"` // a picture under the map
}

// Backdrop is a picture drawn under a map, such as a country outline or a
// floor plan. The picture itself is in backdrops/<map id>.<Ext>; only an
// admin or operator can upload one, through the server, which re-encodes it.
type Backdrop struct {
	Ext  string  `json:"ext"` // png or jpg
	W    float64 `json:"w"`   // size on the map
	H    float64 `json:"h"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Fade int     `json:"fade"` // 0 to 90 percent lighter
	V    int64   `json:"v"`    // changes with each upload, so browsers fetch the new one
}

// MaxDepth is how many maps deep the tree may go.
const MaxDepth = 6

// Maint is planned work. Fanar keeps checking and logging, but sends no
// alerts and does not count the time as downtime.
type Maint struct {
	On    bool  `json:"on"`
	Until int64 `json:"until"` // unix seconds, 0 = until it is turned off
}

func (m Maint) Active(now time.Time) bool { return m.On && (m.Until == 0 || now.Unix() < m.Until) }

type Device struct {
	ID       string                `json:"id"`
	Name     string                `json:"name"`
	Type     string                `json:"type"`
	Addr     string                `json:"addr"`
	Ping     bool                  `json:"ping"`
	TCP      []int                 `json:"tcp"`
	HTTP     string                `json:"http"`
	Interval int                   `json:"interval"` // 0 = use the setting
	SlowMs   int                   `json:"slowMs"`   // 0 = use the setting
	Fails    int                   `json:"fails"`    // 0 = use the setting
	Timeout  int                   `json:"timeout"`  // ms, 0 = use the setting
	Strict   bool                  `json:"strict"`   // any failed check counts as down
	Paused   bool                  `json:"paused"`
	Maint    Maint                 `json:"maint"`
	Notes    string                `json:"notes"`
	Snmp     string                `json:"snmp"`  // SNMP profile id; the secrets are in snmp.json
	Pos      map[string][2]float64 `json:"pos"`   // map id -> x,y
	Wans     []Wan                 `json:"wans"`  // ISP links checked from here
	Dates    []Due                 `json:"dates"` // renewals to warn about, typed in by hand
	Asset    Asset                 `json:"asset"` // serial, model, firmware, warranty
}

// Asset is what a device is, for the inventory: typed in, imported from a
// CSV file, or filled from what the device said over SNMP. Warranty is a
// date like 2027-03-31 and is warned about like a renewal.
type Asset struct {
	Serial   string `json:"serial,omitempty"`
	Model    string `json:"model,omitempty"`
	Firmware string `json:"firmware,omitempty"`
	Warranty string `json:"warranty,omitempty"`
	Tag      string `json:"tag,omitempty"` // the company's asset tag
	Place    string `json:"place,omitempty"`
}

// Wan is one ISP link of a device: an address on the far side of the link,
// such as the provider's gateway or the link's public IP. Fanar sends it a
// burst of pings each round and keeps latency, jitter and loss.
type Wan struct {
	ID   string `json:"id"`
	Name string `json:"name"` // WAN1, Vodafone ADSL
	Addr string `json:"addr"`
	Loss int    `json:"loss"` // percent lost that counts as poor, 0 = 5
	Ms   int    `json:"ms"`   // average latency that counts as poor, 0 = 150
}

// Due is a date to renew something, such as a support contract or a
// domain, that Fanar can't read from the device.
type Due struct {
	ID   string `json:"id"`
	What string `json:"what"`
	On   string `json:"on"` // YYYY-MM-DD
}

// Defaults for a Wan whose limits are 0.
const (
	WanLoss = 5
	WanMs   = 150
)

// LossLimit and MsLimit are the limits in use for w.
func (w Wan) LossLimit() int {
	if w.Loss == 0 {
		return WanLoss
	}
	return w.Loss
}

func (w Wan) MsLimit() int {
	if w.Ms == 0 {
		return WanMs
	}
	return w.Ms
}

// Link joins A to B. When Dep is true, A is upstream of B: if every
// upstream neighbour of B is down, B is "unreachable" instead of "down".
type Link struct {
	ID    string `json:"id"`
	A     string `json:"a"`
	B     string `json:"b"`
	Dep   bool   `json:"dep"`
	Label string `json:"label"`
	PortA string `json:"portA"` // interface on A, for traffic from SNMP
	PortB string `json:"portB"`
}

type Zone struct {
	ID    string  `json:"id"`
	Map   string  `json:"map"`
	Label string  `json:"label"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	W     float64 `json:"w"`
	H     float64 `json:"h"`
}

func DefaultConfig() *Config {
	return &Config{
		Rev: 1,
		Settings: Settings{Interval: 30, Timeout: 1500, Fails: 3, SlowMs: 200, Sound: true, Popups: true, SnmpEvery: 60, WanEvery: 60, WanPings: 5, WarnDays: 30,
			QuietFrom: "22:00", QuietTo: "07:00", GroupAreas: true, ReportHour: 8, BackupHour: 2},
		Maps:    []Map{{ID: "main", Name: "Network"}},
		Devices: []Device{}, Links: []Link{}, Zones: []Zone{},
	}
}

var idRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)

// clean repairs what it can and rejects what it cannot.
func (c *Config) Clean() error {
	s := &c.Settings
	s.Interval = clampInt(s.Interval, 5, 3600, 30)
	s.Timeout = clampInt(s.Timeout, 200, 10000, 1500)
	s.Fails = clampInt(s.Fails, 1, 10, 3)
	s.SlowMs = clampInt(s.SlowMs, 1, 10000, 200)
	s.SnmpEvery = clampInt(s.SnmpEvery, 30, 600, 60)
	s.WanEvery = clampInt(s.WanEvery, 30, 600, 60)
	s.WanPings = clampInt(s.WanPings, 3, 20, 5)
	s.WarnDays = clampInt(s.WarnDays, 1, 180, 30)
	if _, ok := minutes(s.QuietFrom); !ok {
		s.QuietFrom = "22:00"
	}
	if _, ok := minutes(s.QuietTo); !ok {
		s.QuietTo = "07:00"
	}
	s.QuietBreak = max(0, min(s.QuietBreak, 1000))
	s.EscalateMin = max(0, min(s.EscalateMin, 1440))
	s.ReportDay = max(0, min(s.ReportDay, 6))
	s.ReportHour = max(0, min(s.ReportHour, 23))
	s.BackupHour = max(0, min(s.BackupHour, 23))
	s.StatusTitle = oneLine(s.StatusTitle, 60)
	if s.EscalateMin > 0 && s.EscalateMin < 5 {
		s.EscalateMin = 5
	}

	now := time.Now()
	if len(c.Maps) == 0 {
		c.Maps = []Map{{ID: "main", Name: "Network"}}
	}
	if len(c.Maps) > 400 || len(c.Devices) > 5000 || len(c.Links) > 20000 || len(c.Zones) > 1000 {
		return errors.New("too many items")
	}
	maps := map[string]bool{}
	for i := range c.Maps {
		m := &c.Maps[i]
		if !idRe.MatchString(m.ID) || maps[m.ID] {
			return fmt.Errorf("map %d has a bad or repeated id", i+1)
		}
		maps[m.ID] = true
		if m.Name = Cut(m.Name, 60); m.Name == "" {
			m.Name = "Map"
		}
		m.Maint = m.Maint.tidy(now)
		if m.At != nil && !(finite(m.At[0]) && finite(m.At[1])) {
			m.At = nil
		}
		if b := m.Bg; b != nil {
			if (b.Ext != "png" && b.Ext != "jpg") || !finite(b.W) || !finite(b.H) || b.W < 10 || b.H < 10 || b.W > 1e5 || b.H > 1e5 || !finite(b.X) || !finite(b.Y) {
				m.Bg = nil
			} else {
				b.Fade = max(0, min(b.Fade, 90))
			}
		}
	}
	c.tidyTree(maps)

	devs := map[string]bool{}
	for i := range c.Devices {
		d := &c.Devices[i]
		if !idRe.MatchString(d.ID) || devs[d.ID] {
			return fmt.Errorf("device %d has a bad or repeated id", i+1)
		}
		devs[d.ID] = true
		d.Name, d.Addr, d.Type, d.Notes = Cut(d.Name, 80), Cut(d.Addr, 253), Cut(d.Type, 20), Cut(d.Notes, 4000)
		if strings.ContainsAny(d.Addr, " \t\r\n/\\\"'<>|&;") {
			return fmt.Errorf("%q is not an address. Use an IP address or a host name", d.Addr)
		}
		if d.HTTP = Cut(d.HTTP, 500); d.HTTP != "" {
			u, err := url.Parse(d.HTTP)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				return fmt.Errorf("%q is not a web address. Start it with http:// or https://", d.HTTP)
			}
		}
		ports := []int{}
		seen := map[int]bool{}
		for _, p := range d.TCP {
			if p > 0 && p < 65536 && !seen[p] && len(ports) < 10 {
				ports, seen[p] = append(ports, p), true
			}
		}
		d.TCP = ports
		if d.Interval != 0 {
			d.Interval = clampInt(d.Interval, 5, 3600, 0)
		}
		if d.SlowMs != 0 {
			d.SlowMs = clampInt(d.SlowMs, 1, 10000, 0)
		}
		if d.Fails != 0 {
			d.Fails = clampInt(d.Fails, 1, 10, 0)
		}
		if d.Timeout != 0 {
			d.Timeout = clampInt(d.Timeout, 200, 10000, 0)
		}
		d.Maint = d.Maint.tidy(now)
		if d.Snmp != "" && !idRe.MatchString(d.Snmp) {
			d.Snmp = ""
		}
		pos := map[string][2]float64{}
		for k, v := range d.Pos {
			if maps[k] {
				pos[k] = v
			}
		}
		if len(pos) == 0 {
			pos[c.Maps[0].ID] = [2]float64{0, 0}
		}
		d.Pos = pos
		if err := d.cleanExtras(); err != nil {
			return fmt.Errorf("%s: %w", pick(d.Name != "", d.Name, "device "+Itoa(i+1)), err)
		}
	}

	links := []Link{}
	lid, pair := map[string]bool{}, map[string]bool{}
	for _, l := range c.Links {
		key := l.A + ">" + l.B
		if l.B < l.A {
			key = l.B + ">" + l.A
		}
		if !idRe.MatchString(l.ID) || lid[l.ID] || !devs[l.A] || !devs[l.B] || l.A == l.B || pair[key] {
			continue
		}
		lid[l.ID], pair[key] = true, true
		l.Label = Cut(l.Label, 60)
		l.PortA, l.PortB = Cut(l.PortA, 64), Cut(l.PortB, 64)
		links = append(links, l)
	}
	c.Links = links

	zones := []Zone{}
	for _, z := range c.Zones {
		if idRe.MatchString(z.ID) && maps[z.Map] && z.W > 0 && z.H > 0 {
			z.Label = Cut(z.Label, 60)
			zones = append(zones, z)
		}
	}
	c.Zones = zones
	if c.Devices == nil {
		c.Devices = []Device{}
	}
	return nil
}

// cleanExtras checks the ISP links and the renewal dates of one device.
func (d *Device) cleanExtras() error {
	if len(d.Wans) > 8 {
		return errors.New("a device can have up to 8 ISP links")
	}
	wans, ids := []Wan{}, map[string]bool{}
	for _, w := range d.Wans {
		if !idRe.MatchString(w.ID) || ids[w.ID] {
			return errors.New("an ISP link has a bad or repeated id")
		}
		ids[w.ID] = true
		w.Name, w.Addr = Cut(w.Name, 40), Cut(w.Addr, 253)
		if w.Addr == "" {
			continue // not finished in the window yet
		}
		if strings.ContainsAny(w.Addr, " \t\r\n/\\\"'<>|&;") {
			return fmt.Errorf("the ISP link %q needs an IP address or a host name to ping", w.Name)
		}
		if w.Name == "" {
			w.Name = "WAN" + Itoa(len(wans)+1)
		}
		if w.Loss != 0 {
			w.Loss = clampInt(w.Loss, 1, 100, 0)
		}
		if w.Ms != 0 {
			w.Ms = clampInt(w.Ms, 1, 10000, 0)
		}
		wans = append(wans, w)
	}
	d.Wans = wans
	if len(d.Dates) > 20 {
		return errors.New("a device can have up to 20 renewal dates")
	}
	dates, ids := []Due{}, map[string]bool{}
	for _, x := range d.Dates {
		if !idRe.MatchString(x.ID) || ids[x.ID] {
			return errors.New("a renewal date has a bad or repeated id")
		}
		ids[x.ID] = true
		x.What, x.On = Cut(x.What, 80), strings.TrimSpace(x.On)
		if _, err := time.Parse("2006-01-02", x.On); err != nil {
			return fmt.Errorf("the date for %q must look like 2027-03-31", x.What)
		}
		if x.What == "" {
			x.What = "Renewal"
		}
		dates = append(dates, x)
	}
	d.Dates = dates
	a := &d.Asset
	for _, f := range []*string{&a.Serial, &a.Model, &a.Firmware, &a.Tag} {
		*f = oneLine(*f, 64)
	}
	a.Place = oneLine(a.Place, 120)
	if a.Warranty = strings.TrimSpace(a.Warranty); a.Warranty != "" {
		if _, err := time.Parse("2006-01-02", a.Warranty); err != nil {
			return fmt.Errorf("the warranty date of %q must look like 2027-03-31", d.Name)
		}
	}
	return nil
}

// oneLine keeps printable text on one line, cut to n letters.
func oneLine(s string, n int) string {
	return Cut(strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return ' '
		}
		return r
	}, s), n)
}

func pick[T any](c bool, a, b T) T {
	if c {
		return a
	}
	return b
}

// tidy turns off maintenance that has already ended.
func (m Maint) tidy(now time.Time) Maint {
	if !m.On || (m.Until != 0 && now.Unix() >= m.Until) || m.Until < 0 {
		return Maint{}
	}
	return m
}

var cgnat = &net.IPNet{IP: net.IPv4(100, 64, 0, 0).To4(), Mask: net.CIDRMask(10, 32)}

// isPrivate reports whether an address is inside a private network. A bare
// host name with no dots counts as private.
func IsPrivate(addr string) bool {
	if ip := net.ParseIP(addr); ip != nil {
		return ip.IsPrivate() || ip.IsLinkLocalUnicast() || cgnat.Contains(ip)
	}
	return addr != "" && !strings.Contains(addr, ".")
}

type Event struct {
	T      int64  `json:"t"`    // unix seconds
	Kind   string `json:"kind"` // dev, blind, sight, start, stop, sleep, flap, steady, maint, stilldown, wan, expiry, ack, escalate
	Dev    string `json:"dev,omitempty"`
	Name   string `json:"name,omitempty"`
	From   string `json:"from,omitempty"`
	To     string `json:"to,omitempty"`
	Reason string `json:"reason,omitempty"`
	Dur    int64  `json:"dur,omitempty"` // seconds spent in From
	Map    string `json:"map,omitempty"` // maint: the map it is for
	Until  int64  `json:"until,omitempty"`
	Maint  bool   `json:"maint,omitempty"` // happened during maintenance, so no alert
	What   string `json:"what,omitempty"`  // wan: the link's name; expiry: what runs out
	By     string `json:"by,omitempty"`    // ack: who acknowledged it
}

// AreaOf returns the label of the smallest area (zone) that holds the device
// on any map, or "".
func (c *Config) AreaOf(d Device) string {
	best, size := "", 0.0
	for _, z := range c.Zones {
		p, ok := d.Pos[z.Map]
		if !ok || z.Label == "" || p[0] < z.X || p[0] > z.X+z.W || p[1] < z.Y || p[1] > z.Y+z.H {
			continue
		}
		if a := z.W * z.H; best == "" || a < size {
			best, size = z.Label, a
		}
	}
	return best
}

func finite(f float64) bool { return !math.IsNaN(f) && !math.IsInf(f, 0) && math.Abs(f) < 1e7 }

// tidyTree drops a parent that does not exist, that would make a loop, or
// that is too deep. The map keeps everything else; it moves to the top.
func (c *Config) tidyTree(maps map[string]bool) {
	parent := map[string]string{}
	for _, m := range c.Maps {
		parent[m.ID] = m.Parent
	}
	for i := range c.Maps {
		m := &c.Maps[i]
		if m.Parent == "" {
			continue
		}
		if !maps[m.Parent] || m.Parent == m.ID {
			m.Parent, parent[m.ID] = "", ""
			continue
		}
		seen, at, depth := map[string]bool{m.ID: true}, m.Parent, 1
		for at != "" {
			if seen[at] || depth >= MaxDepth {
				m.Parent, parent[m.ID] = "", ""
				break
			}
			seen[at] = true
			at, depth = parent[at], depth+1
		}
	}
	for i := range c.Maps {
		if c.Maps[i].Parent == "" {
			c.Maps[i].At = nil
		}
	}
}

// Within lists the map and every map inside it, at any depth.
func (c *Config) Within(id string) []string {
	kids := map[string][]string{}
	for _, m := range c.Maps {
		if m.Parent != "" {
			kids[m.Parent] = append(kids[m.Parent], m.ID)
		}
	}
	out, todo := []string{}, []string{id}
	seen := map[string]bool{}
	for len(todo) > 0 {
		x := todo[0]
		todo = todo[1:]
		if seen[x] {
			continue
		}
		seen[x] = true
		out = append(out, x)
		todo = append(todo, kids[x]...)
	}
	return out
}
