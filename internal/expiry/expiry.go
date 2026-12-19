package expiry

import (
	"encoding/json"
	"net"
	"net/url"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"fanar/internal/checks"
	"fanar/internal/core"
	"fanar/internal/snmp"
)

// Kinds of item.
const (
	Cert     = "cert"
	License  = "license"
	Date     = "date"
	Warranty = "warranty"
)

// tlsPorts are the TCP checks that are worth reading a certificate from.
var tlsPorts = []int{443, 465, 636, 853, 990, 993, 995, 4443, 5986, 8443, 10443}

const (
	certEvery = 24 * time.Hour
	tick      = time.Hour
)

// Item is one thing that expires.
type Item struct {
	Dev     string `json:"dev"`
	Kind    string `json:"kind"`
	What    string `json:"what"`
	Expires int64  `json:"expires"` // unix seconds
	Detail  string `json:"detail,omitempty"`
	Error   string `json:"error,omitempty"` // a certificate that could not be read
}

func (i Item) key() string { return i.Dev + "|" + i.Kind + "|" + i.What }

type sent struct {
	Exp   int64 `json:"exp"`
	Stage int   `json:"stage"` // 1: within the warning days, 2: within 7, 3: expired
}

type target struct {
	dev, name, host, sni string
	port                 int
}

// Watch keeps the list and alerts as each item gets close.
type Watch struct {
	mu       sync.Mutex
	path     string // expiry.json: which alerts were already sent
	sent     map[string]sent
	cfg      *core.Config
	certs    map[string]Item // by target
	checked  int64
	scanning bool
	rescan   chan struct{}

	// Licenses gives the contracts each device reports over SNMP.
	Licenses func() map[string][]snmp.License
	// Report logs and alerts, as the engine does for devices.
	Report func(ev core.Event, alert bool)
	// Read is how a certificate is read. Tests replace it.
	Read    func(host string, port int, sni string, timeout time.Duration) (checks.Cert, error)
	timeout time.Duration
}

func New(path string) *Watch {
	w := &Watch{path: path, sent: map[string]sent{}, certs: map[string]Item{}, rescan: make(chan struct{}, 1),
		Read: checks.TLSCert, timeout: 5 * time.Second, cfg: core.DefaultConfig()}
	if b, err := os.ReadFile(path); err == nil {
		json.Unmarshal(b, &w.sent)
	}
	return w
}

// Sync follows the map. New certificate targets are read soon.
func (w *Watch) Sync(c *core.Config) {
	w.mu.Lock()
	old := w.targets()
	w.cfg = c
	fresh := false
	for _, t := range w.targets() {
		if !slices.Contains(old, t) {
			fresh = true
		}
	}
	w.mu.Unlock()
	if fresh {
		w.CheckNow()
	}
}

// CheckNow reads every certificate again soon.
func (w *Watch) CheckNow() {
	select {
	case w.rescan <- struct{}{}:
	default:
	}
}

// targets lists where to read certificates from. w.mu is held.
func (w *Watch) targets() []target {
	var out []target
	for _, d := range w.cfg.Devices {
		if d.Paused {
			continue
		}
		seen := map[string]bool{}
		add := func(t target) {
			k := t.host + ":" + strconv.Itoa(t.port)
			if !seen[k] {
				seen[k] = true
				out = append(out, t)
			}
		}
		if u, err := url.Parse(d.HTTP); err == nil && u.Scheme == "https" && u.Hostname() != "" {
			p, _ := strconv.Atoi(u.Port())
			if p == 0 {
				p = 443
			}
			add(target{dev: d.ID, name: d.Name, host: u.Hostname(), port: p})
		}
		if d.Addr != "" {
			for _, p := range d.TCP {
				if slices.Contains(tlsPorts, p) {
					add(target{dev: d.ID, name: d.Name, host: d.Addr, port: p})
				}
			}
		}
	}
	return out
}

// Loop reads certificates once a day, or when asked, and checks every item
// once an hour.
func (w *Watch) Loop(stop <-chan struct{}) {
	first := time.NewTimer(2 * time.Minute) // after the first SNMP polls bring the licenses
	t := time.NewTicker(tick)
	defer first.Stop()
	defer t.Stop()
	scan := time.NewTicker(certEvery)
	defer scan.Stop()
	for {
		select {
		case <-stop:
			return
		case <-first.C:
			w.Review(time.Now())
		case <-w.rescan:
			w.Scan()
			w.Review(time.Now())
		case <-scan.C:
			w.Scan()
		case now := <-t.C:
			w.Review(now)
		}
	}
}

// Scan reads every certificate now.
func (w *Watch) Scan() {
	w.mu.Lock()
	if w.scanning {
		w.mu.Unlock()
		return
	}
	w.scanning = true
	ts := w.targets()
	w.mu.Unlock()
	found := map[string]Item{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, 8)
	for _, t := range ts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			it := Item{Dev: t.dev, Kind: Cert, What: "Certificate on " + net.JoinHostPort(t.host, strconv.Itoa(t.port))}
			c, err := w.Read(t.host, t.port, t.sni, w.timeout)
			if err != nil {
				it.Error = err.Error()
			} else {
				it.Expires = c.NotAfter
				it.Detail = strings.TrimSpace("for " + pickStr(c.Subject, "no name") + ", " + pickStr(map[bool]string{true: "self-signed", false: "signed by " + c.Issuer}[c.SelfSigned], ""))
			}
			mu.Lock()
			found[it.What+"|"+t.dev] = it
			mu.Unlock()
		}()
	}
	wg.Wait()
	w.mu.Lock()
	w.certs, w.checked, w.scanning = found, time.Now().Unix(), false
	w.mu.Unlock()
}

func pickStr(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}

// Items lists everything with an expiry date, soonest first, and when the
// certificates were last read.
func (w *Watch) Items() ([]Item, int64) {
	var lic map[string][]snmp.License
	if w.Licenses != nil {
		lic = w.Licenses()
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	out := []Item{}
	devs := map[string]bool{}
	for _, d := range w.cfg.Devices {
		devs[d.ID] = true
		for _, x := range d.Dates {
			t, err := time.ParseInLocation("2006-01-02", x.On, time.Local)
			if err == nil {
				out = append(out, Item{Dev: d.ID, Kind: Date, What: x.What, Expires: t.Unix(), Detail: "typed in by hand"})
			}
		}
		if t, err := time.ParseInLocation("2006-01-02", d.Asset.Warranty, time.Local); err == nil {
			out = append(out, Item{Dev: d.ID, Kind: Warranty, What: "Warranty", Expires: t.Unix(), Detail: "from the asset details"})
		}
		for _, l := range lic[d.ID] {
			if l.Expires > 0 {
				out = append(out, Item{Dev: d.ID, Kind: License, What: l.Name + " license", Expires: l.Expires, Detail: "reported by the device over SNMP"})
			}
		}
	}
	for _, it := range w.certs {
		if devs[it.Dev] {
			out = append(out, it)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if (out[i].Error == "") != (out[j].Error == "") {
			return out[i].Error == ""
		}
		if out[i].Expires != out[j].Expires {
			return out[i].Expires < out[j].Expires
		}
		return out[i].key() < out[j].key()
	})
	return out, w.checked
}

// stage is how close an item is: 0 far, 1 within the warning days, 2 within
// 7 days, 3 expired.
func stage(exp int64, now time.Time, warnDays int) int {
	left := time.Unix(exp, 0).Sub(now)
	switch {
	case left <= 0:
		return 3
	case left <= 7*24*time.Hour:
		return 2
	case left <= time.Duration(warnDays)*24*time.Hour:
		return 1
	}
	return 0
}

// Review alerts once for each item when it comes within the warning days,
// again within 7 days, and when it has expired. A new date, as after a
// renewal, starts again.
func (w *Watch) Review(now time.Time) {
	items, _ := w.Items()
	w.mu.Lock()
	warn := w.cfg.Settings.WarnDays
	if warn <= 0 {
		warn = 30
	}
	var evs []core.Event
	keep := map[string]sent{}
	for _, it := range items {
		if it.Error != "" || it.Expires == 0 {
			continue
		}
		k, st := it.key(), stage(it.Expires, now, warn)
		old, had := w.sent[k]
		if had && old.Exp != it.Expires {
			had, old = false, sent{}
		}
		if st > old.Stage {
			evs = append(evs, core.Event{T: now.Unix(), Kind: "expiry", Dev: it.Dev, What: it.What, Until: it.Expires, Reason: Words(it.Expires, now)})
			old = sent{Exp: it.Expires, Stage: st}
		}
		if old.Stage > 0 || had {
			old.Exp = it.Expires
			keep[k] = old
		}
	}
	changed := len(keep) != len(w.sent)
	for k, v := range keep {
		if w.sent[k] != v {
			changed = true
		}
	}
	w.sent = keep
	if changed {
		b, _ := json.MarshalIndent(keep, "", " ")
		core.WriteAtomic(w.path, b)
	}
	w.mu.Unlock()
	if w.Report != nil {
		for _, ev := range evs {
			w.Report(ev, true)
		}
	}
}

// Words says when exp is, from now: "expires in 12 days (31 Mar 2027)".
func Words(exp int64, now time.Time) string {
	t := time.Unix(exp, 0)
	day := t.Format("2 Jan 2006")
	left := t.Sub(now)
	if left <= 0 {
		return "expired on " + day
	}
	d := int(left.Hours() / 24)
	switch d {
	case 0:
		return "expires today (" + t.Format("15:04") + ")"
	case 1:
		return "expires tomorrow (" + day + ")"
	}
	return "expires in " + strconv.Itoa(d) + " days (" + day + ")"
}
