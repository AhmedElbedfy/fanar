package core

import (
	"errors"
	"fmt"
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
}

type Map struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Maint Maint  `json:"maint"` // maintenance for every device on this map
}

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
		Rev:      1,
		Settings: Settings{Interval: 30, Timeout: 1500, Fails: 3, SlowMs: 200, Sound: true, Popups: true, SnmpEvery: 60, WanEvery: 60, WanPings: 5, WarnDays: 30},
		Maps:     []Map{{ID: "main", Name: "Network"}},
		Devices:  []Device{}, Links: []Link{}, Zones: []Zone{},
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

	now := time.Now()
	if len(c.Maps) == 0 {
		c.Maps = []Map{{ID: "main", Name: "Network"}}
	}
	if len(c.Maps) > 50 || len(c.Devices) > 5000 || len(c.Links) > 20000 || len(c.Zones) > 1000 {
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
	}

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
	return nil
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
	Kind   string `json:"kind"` // dev, blind, sight, start, stop, sleep, flap, steady, maint, stilldown, wan, expiry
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
}
