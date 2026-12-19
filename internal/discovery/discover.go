package discovery

import (
	"context"
	"errors"
	"net"
	"net/netip"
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

// Discovery draws a map from what Fanar finds. It runs only when you start it,
// on the subnet you type:
//
//  1. It pings each address once and looks up its name, like Scan a subnet.
//  2. If you pick an SNMP profile, it asks each device that answered for its
//     name, its model and its neighbours: LLDP, and CDP on Cisco. Those say
//     which port of this device connects to which port of which other device.
//  3. It joins the answers into devices and cables, and points the cables away
//     from the device you pick as the top.
//
// The window then places the new devices beside the map, for you to adjust.

const (
	lldpRem      = ".1.0.8802.1.1.2.1.4.1.1"
	lldpManAddr  = ".1.0.8802.1.1.2.1.4.2.1.3" // lldpRemManAddrIfSubtype: the index holds the address
	lldpLocPort  = ".1.0.8802.1.1.2.1.3.7.1"
	cdpCache     = ".1.3.6.1.4.1.9.9.23.1.2.1.1"
	maxDiscHosts = 1024 // asked over SNMP
	discWorkers  = 16
)

type DNode struct {
	Key   string  `json:"key"`
	IP    string  `json:"ip,omitempty"`
	Name  string  `json:"name"`
	Type  string  `json:"type"`
	Descr string  `json:"descr,omitempty"`
	Ms    float64 `json:"ms"`             // ping, -1 = only seen as a neighbour
	SNMP  bool    `json:"snmp"`           // it answered SNMP
	Seen  string  `json:"seen"`           // scan or neighbour
	Deg   int     `json:"deg"`            // cables found
	Level int     `json:"level"`          // steps from the top
	Up    string  `json:"up,omitempty"`   // key of the device above it
	Note  string  `json:"note,omitempty"` // why SNMP did not answer
}

type DLink struct {
	A     string `json:"a"` // after orient: A is above B when Dep
	B     string `json:"b"`
	PortA string `json:"portA,omitempty"`
	PortB string `json:"portB,omitempty"`
	Via   string `json:"via"`
	Dep   bool   `json:"dep"`
}

// What one device says about itself and its neighbours.
type sysInfo struct {
	ip, name, descr, oid string
	caps                 int // capability bits, see capRouter and the rest
	nbs                  []neighbour
	err                  string
}

type neighbour struct {
	local, name, port, ip, descr, chassis string
	caps                                  int
	via                                   string
}

const (
	capRouter = 1 << iota
	capSwitch
	capAP
	capPhone
	capHost
)

type Discovery struct {
	mu       sync.Mutex
	Net      string  `json:"net"`
	Profile  string  `json:"profile"`
	Busy     bool    `json:"busy"`
	Stage    string  `json:"stage"` // ping, snmp, done
	Total    int     `json:"total"`
	Done     int     `json:"done"`
	Asked    int     `json:"asked"`
	Answered int     `json:"answered"`
	Nodes    []DNode `json:"nodes"`
	Links    []DLink `json:"links"`
	Root     string  `json:"root"`
	Took     float64 `json:"took"` // seconds
}

// Ways to reach devices. Tests replace them.
var (
	pingFn   = checks.Ping4
	lookupFn = func(ip string) string {
		ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
		defer cancel()
		if names, err := net.DefaultResolver.LookupAddr(ctx, ip); err == nil && len(names) > 0 {
			return strings.TrimSuffix(names[0], ".")
		}
		return ""
	}
)

// Start begins a discovery. prof is nil when no SNMP profile was picked.
func (d *Discovery) Start(text string, prof *snmp.SnmpProfile) error {
	p, list, err := hosts(text)
	if err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.Busy {
		return ErrBusy
	}
	d.Net, d.Busy, d.Stage, d.Total, d.Done, d.Asked, d.Answered = p.String(), true, "ping", len(list), 0, 0, 0
	d.Nodes, d.Links, d.Root, d.Took, d.Profile = []DNode{}, []DLink{}, "", 0, ""
	if prof != nil {
		d.Profile = prof.ID
	}
	go d.run(list, prof)
	return nil
}

var ErrBusy = errors.New("A discovery is already running. Wait for it to finish.")

func (d *Discovery) run(list []netip.Addr, prof *snmp.SnmpProfile) {
	began := time.Now()
	type hit struct {
		ip   string
		name string
		ms   float64
	}
	var hits []hit
	var mu sync.Mutex
	work(list, 32, func(a netip.Addr) {
		ip4 := a.As4()
		ms, err := pingFn(net.IP(ip4[:]), 900*time.Millisecond)
		h := hit{ip: a.String(), ms: ms}
		if err == nil {
			h.name = lookupFn(h.ip)
		}
		mu.Lock()
		if err == nil {
			hits = append(hits, h)
		}
		mu.Unlock()
		d.mu.Lock()
		d.Done++
		d.mu.Unlock()
	})
	sort.Slice(hits, func(i, j int) bool {
		return netip.MustParseAddr(hits[i].ip).Less(netip.MustParseAddr(hits[j].ip))
	})

	infos := map[string]*sysInfo{}
	if prof != nil && len(hits) > 0 {
		ask := hits[:min(len(hits), maxDiscHosts)]
		d.mu.Lock()
		d.Stage, d.Asked = "snmp", len(ask)
		d.mu.Unlock()
		ips := make([]string, len(ask))
		for i, h := range ask {
			ips[i] = h.ip
		}
		work(ips, discWorkers, func(ip string) {
			info := discoverOne(ip, *prof)
			mu.Lock()
			infos[ip] = info
			mu.Unlock()
			if info.err == "" {
				d.mu.Lock()
				d.Answered++
				d.mu.Unlock()
			}
		})
	}

	found := make([]foundHost, len(hits))
	for i, h := range hits {
		found[i] = foundHost{h.ip, h.name, h.ms}
	}
	nodes, links := merge(found, infos)
	d.mu.Lock()
	d.Nodes, d.Links = nodes, links
	d.Root = orient(d.Nodes, d.Links, "")
	d.Stage, d.Busy = "done", false
	d.Took = time.Since(began).Round(100 * time.Millisecond).Seconds()
	d.mu.Unlock()
}

func work[T any](list []T, n int, fn func(T)) {
	jobs := make(chan T)
	var wg sync.WaitGroup
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				fn(j)
			}
		}()
	}
	for _, j := range list {
		jobs <- j
	}
	close(jobs)
	wg.Wait()
}

// View returns the state, with the cables pointed away from root.
func (d *Discovery) View(root string) map[string]any {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.Busy && root != "" && root != d.Root {
		d.Root = orient(d.Nodes, d.Links, root)
	}
	nodes, links := slices.Clone(d.Nodes), slices.Clone(d.Links)
	if nodes == nil {
		nodes, links = []DNode{}, []DLink{}
	}
	return map[string]any{"net": d.Net, "profile": d.Profile, "busy": d.Busy, "stage": d.Stage, "total": d.Total, "done": d.Done,
		"asked": d.Asked, "answered": d.Answered, "nodes": nodes, "links": links, "root": d.Root, "took": d.Took}
}

// ---------- Asking one device ----------

func discoverOne(ip string, p snmp.SnmpProfile) *sysInfo {
	info := &sysInfo{ip: ip}
	a, err := snmp.DialSNMP(ip, p, 1500*time.Millisecond)
	if err != nil {
		info.err = snmp.SnmpError(err, ip, p)
		return info
	}
	defer a.Close()
	sys, err := a.Get(snmp.OidSysName, snmp.OidSysDescr, snmp.OidSysObjectID)
	if err != nil || len(sys) == 0 {
		if err == nil {
			info.err = "It shares nothing in the system group."
		} else {
			info.err = snmp.SnmpError(err, ip, p)
		}
		return info
	}
	info.name = core.CutRunes(snmp.Text(sys[snmp.OidSysName]), 80)
	info.descr = core.CutRunes(snmp.Text(sys[snmp.OidSysDescr]), 300)
	info.oid, _ = sys[snmp.OidSysObjectID].(string)
	ifn, _ := snmp.Column(a, snmp.OidIfName)
	if len(ifn) == 0 {
		ifn, _ = snmp.Column(a, snmp.OidIfDescr)
	}
	names := map[int]string{}
	for ix, v := range ifn {
		names[ix] = snmp.Text(v)
	}
	info.nbs = append(lldp(a, names), cdp(a, names)...)
	return info
}

// rows walks a table and groups its cells by row index: index -> column -> value.
func rows(a snmp.Asker, root string, cols ...int) map[string]map[int]any {
	out := map[string]map[int]any{}
	for _, c := range cols {
		base := root + "." + strconv.Itoa(c)
		vals, _ := a.Walk(base, 2000)
		for _, v := range vals {
			rest, ok := strings.CutPrefix(v.OID, base+".")
			if !ok {
				continue
			}
			if out[rest] == nil {
				out[rest] = map[int]any{}
			}
			out[rest][c] = v.V
		}
	}
	return out
}

func lldp(a snmp.Asker, ifNames map[int]string) []neighbour {
	rem := rows(a, lldpRem, 5, 6, 7, 8, 9, 10, 12)
	if len(rem) == 0 {
		return nil
	}
	loc := rows(a, lldpLocPort, 2, 3, 4)
	mgmt := map[string]string{} // timeMark.localPort.index -> IPv4
	vals, _ := a.Walk(lldpManAddr, 2000)
	for _, v := range vals {
		ix := snmp.Index(v.OID, lldpManAddr)
		if len(ix) < 4 || ix[3] != 1 { // 1 = IPv4
			continue
		}
		b := ix[4:]
		if len(b) == 5 && b[0] == 4 {
			b = b[1:]
		}
		if len(b) != 4 {
			continue
		}
		key := strconv.Itoa(ix[0]) + "." + strconv.Itoa(ix[1]) + "." + strconv.Itoa(ix[2])
		if _, ok := mgmt[key]; !ok {
			mgmt[key] = netip.AddrFrom4([4]byte{byte(b[0]), byte(b[1]), byte(b[2]), byte(b[3])}).String()
		}
	}
	var out []neighbour
	for key, r := range rem {
		parts := strings.Split(key, ".")
		if len(parts) != 3 {
			continue
		}
		lp, _ := strconv.Atoi(parts[1])
		n := neighbour{via: "LLDP", name: snmp.Text(r[9]), descr: snmp.Text(r[10]), chassis: snmp.Text(r[5]), ip: mgmt[key]}
		// The port id is a name only for some subtypes: 1 alias, 5 name, 7 local.
		sub, _ := snmp.Num(r[6])
		if pid := snmp.Text(r[7]); pid != "" && (sub == 1 || sub == 5 || sub == 7) {
			n.port = pid
		}
		if pd := snmp.Text(r[8]); n.port == "" || (pd != "" && sub == 7 && isDigits(n.port)) {
			n.port = pd
		}
		if b, ok := r[12].([]byte); ok && len(b) > 0 { // BITS: bit 0 is the top bit of the first byte
			c := int(b[0])
			if c&0x20 != 0 {
				n.caps |= capSwitch
			}
			if c&0x10 != 0 {
				n.caps |= capAP
			}
			if c&0x08 != 0 {
				n.caps |= capRouter
			}
			if c&0x04 != 0 {
				n.caps |= capPhone
			}
			if c&0x01 != 0 {
				n.caps |= capHost
			}
		}
		// This device's own port: its LLDP port id when that is a name,
		// else the interface with the same number, else the port description.
		lpk := strconv.Itoa(lp)
		lsub, _ := snmp.Num(loc[lpk][2])
		switch lid := snmp.Text(loc[lpk][3]); {
		case lid != "" && (lsub == 1 || lsub == 5):
			n.local = lid
		case ifNames[lp] != "":
			n.local = ifNames[lp]
		case snmp.Text(loc[lpk][4]) != "":
			n.local = snmp.Text(loc[lpk][4])
		case lsub != 3:
			n.local = lid
		}
		if n.name == "" && n.chassis == "" && n.ip == "" {
			continue
		}
		out = append(out, n)
	}
	return out
}

func cdp(a snmp.Asker, ifNames map[int]string) []neighbour {
	rem := rows(a, cdpCache, 3, 4, 6, 7, 8, 9)
	var out []neighbour
	for key, r := range rem {
		parts := strings.Split(key, ".")
		if len(parts) != 2 {
			continue
		}
		ifx, _ := strconv.Atoi(parts[0])
		n := neighbour{via: "CDP", name: snmp.Text(r[6]), port: snmp.Text(r[7]), descr: snmp.Text(r[8]), local: ifNames[ifx]}
		if t, _ := snmp.Num(r[3]); t == 1 {
			if b, ok := r[4].([]byte); ok && len(b) == 4 {
				n.ip = netip.AddrFrom4([4]byte(b)).String()
			}
		}
		if b, ok := r[9].([]byte); ok && len(b) == 4 {
			c := int(b[3]) | int(b[2])<<8
			if c&0x01 != 0 {
				n.caps |= capRouter
			}
			if c&0x0a != 0 {
				n.caps |= capSwitch
			}
			if c&0x10 != 0 {
				n.caps |= capHost
			}
			if c&0x80 != 0 {
				n.caps |= capPhone
			}
		}
		if n.name == "" {
			continue
		}
		out = append(out, n)
	}
	return out
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// ---------- Joining the answers ----------

type foundHost struct {
	ip, dns string
	ms      float64
}

// normName makes names from LLDP, CDP and DNS comparable: "SW-1.corp.local"
// and "sw-1(FOC1234X)" are both "sw-1".
func normName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if i := strings.IndexByte(s, '('); i > 0 {
		s = s[:i]
	}
	if net.ParseIP(s) == nil {
		if i := strings.IndexByte(s, '.'); i > 0 {
			s = s[:i]
		}
	}
	return strings.TrimSpace(s)
}

func shortName(s string) string {
	if i := strings.IndexByte(s, '('); i > 0 {
		s = s[:i]
	}
	if net.ParseIP(s) == nil {
		if i := strings.IndexByte(s, '.'); i > 0 {
			s = s[:i]
		}
	}
	return strings.TrimSpace(s)
}

// guessType picks a map icon from what a device says it is.
func guessType(descr, oid string, caps int) string {
	d := strings.ToLower(descr)
	has := func(w ...string) bool {
		for _, x := range w {
			if strings.Contains(d, x) {
				return true
			}
		}
		return false
	}
	switch {
	case strings.HasPrefix(oid, ".1.3.6.1.4.1.12356.101.") || has("fortigate", "fortiwifi"):
		return "firewall"
	case strings.HasPrefix(oid, ".1.3.6.1.4.1.12356.106.") || has("fortiswitch"):
		return "switch"
	case strings.HasPrefix(oid, ".1.3.6.1.4.1.12356.120.") || has("fortiap"):
		return "ap"
	case has("adaptive security appliance", "palo alto", "pfsense", "sonicwall", "sophos", "firepower"):
		return "firewall"
	case has("access point", "aironet"):
		return "ap"
	case has("ip phone"):
		return "phone"
	case has("switch", "catalyst", "c2960", "c3750", "c3850", "c9200", "c9300", "cbs350"):
		return "switch"
	case has("router", "isr", "mikrotik"):
		return "router"
	case has("windows", "linux", "vmware esxi", "proxmox"):
		return "server"
	case has("printer", "jetdirect", "laserjet"):
		return "printer"
	case caps&capAP != 0:
		return "ap"
	case caps&capPhone != 0:
		return "phone"
	case caps&capSwitch != 0:
		return "switch"
	case caps&capRouter != 0:
		return "router"
	case caps&capHost != 0:
		return "pc"
	}
	return "other"
}

func merge(found []foundHost, infos map[string]*sysInfo) ([]DNode, []DLink) {
	nodes := []DNode{}
	at := map[string]int{}      // key -> position in nodes
	byIP := map[string]string{} // ip -> key
	byName := map[string]string{}
	add := func(n DNode) string {
		at[n.Key] = len(nodes)
		nodes = append(nodes, n)
		if n.IP != "" {
			byIP[n.IP] = n.Key
		}
		if k := normName(n.Name); k != "" && net.ParseIP(k) == nil {
			if _, ok := byName[k]; !ok {
				byName[k] = n.Key
			}
		}
		return n.Key
	}
	for _, f := range found {
		n := DNode{Key: f.ip, IP: f.ip, Ms: f.ms, Seen: "scan", Type: "other", Name: shortName(f.dns)}
		if info := infos[f.ip]; info != nil {
			if info.err == "" {
				n.SNMP = true
				n.Descr = info.descr
				if info.name != "" {
					n.Name = shortName(info.name)
				}
				n.Type = guessType(info.descr, info.oid, 0)
			} else {
				n.Note = info.err
			}
		}
		if n.Name == "" {
			n.Name = f.ip
		}
		add(n)
	}

	links := []DLink{}
	pair := map[string]int{}
	for _, f := range found {
		info := infos[f.ip]
		if info == nil || info.err != "" {
			continue
		}
		for _, nb := range info.nbs {
			key := ""
			if nb.ip != "" {
				key = byIP[nb.ip]
			}
			if key == "" {
				key = byName[normName(nb.name)]
			}
			id := normName(nb.name)
			if id == "" {
				id = strings.ToLower(nb.chassis)
			}
			if id == "" {
				id = nb.ip
			}
			if _, ok := at["n:"+id]; key == "" && ok {
				key = "n:" + id
			}
			if key == "" {
				name := shortName(nb.name)
				if name == "" {
					name = nb.ip
				}
				if name == "" {
					name = nb.chassis
				}
				key = add(DNode{Key: "n:" + id, IP: nb.ip, Name: core.CutRunes(name, 80), Type: guessType(nb.descr, "", nb.caps), Descr: core.CutRunes(nb.descr, 300), Ms: -1, Seen: "neighbour"})
			} else if n := &nodes[at[key]]; n.Type == "other" {
				n.Type = guessType(nb.descr, "", nb.caps)
			}
			if key == f.ip {
				continue
			}
			a, b, pa, pb := f.ip, key, nb.local, nb.port
			if b < a {
				a, b, pa, pb = b, a, pb, pa
			}
			k := a + "\x00" + b
			if i, ok := pair[k]; ok {
				l := &links[i]
				if l.PortA == "" {
					l.PortA = pa
				}
				if l.PortB == "" {
					l.PortB = pb
				}
				if !strings.Contains(l.Via, nb.via) {
					l.Via += " and " + nb.via
				}
				continue
			}
			pair[k] = len(links)
			links = append(links, DLink{A: a, B: b, PortA: core.CutRunes(pa, 64), PortB: core.CutRunes(pb, 64), Via: nb.via})
		}
	}
	for _, l := range links {
		nodes[at[l.A]].Deg++
		nodes[at[l.B]].Deg++
	}
	return nodes, links
}

// rank prefers the devices most likely to be the top of a network.
var rank = map[string]int{"firewall": 0, "router": 1, "switch": 2}

func rankOf(t string) int {
	if r, ok := rank[t]; ok {
		return r
	}
	return 9
}

// orient points every cable away from root, one step at a time, so a device
// is "behind" the one it is reached through. A cable between two devices at
// the same distance joins equals and points nowhere. Without a root, and for
// each group of devices not joined to it, the top is a firewall if there is
// one, then a router, then a switch, with the most cables.
// It returns the root it used.
func orient(nodes []DNode, links []DLink, root string) string {
	at := map[string]int{}
	for i := range nodes {
		at[nodes[i].Key] = i
		nodes[i].Level, nodes[i].Up = -1, ""
	}
	adj := map[string][]int{}
	for i, l := range links {
		adj[l.A] = append(adj[l.A], i)
		adj[l.B] = append(adj[l.B], i)
	}
	best := func(keys []string) string {
		sort.Slice(keys, func(i, j int) bool {
			a, b := nodes[at[keys[i]]], nodes[at[keys[j]]]
			if rankOf(a.Type) != rankOf(b.Type) {
				return rankOf(a.Type) < rankOf(b.Type)
			}
			if a.Deg != b.Deg {
				return a.Deg > b.Deg
			}
			return a.Key < b.Key
		})
		return keys[0]
	}
	walk := func(top string) {
		nodes[at[top]].Level = 0
		q := []string{top}
		for len(q) > 0 {
			k := q[0]
			q = q[1:]
			for _, li := range adj[k] {
				l := links[li]
				o := l.B
				if o == k {
					o = l.A
				}
				if nodes[at[o]].Level < 0 {
					nodes[at[o]].Level = nodes[at[k]].Level + 1
					nodes[at[o]].Up = k
					q = append(q, o)
				}
			}
		}
	}
	if _, ok := at[root]; !ok {
		root = ""
		var linked []string
		for _, n := range nodes {
			if n.Deg > 0 {
				linked = append(linked, n.Key)
			}
		}
		if len(linked) > 0 {
			root = best(linked)
		}
	}
	if root != "" {
		walk(root)
	}
	for {
		var rest []string
		for _, n := range nodes {
			if n.Level < 0 && n.Deg > 0 {
				rest = append(rest, n.Key)
			}
		}
		if len(rest) == 0 {
			break
		}
		walk(best(rest))
	}
	for i := range nodes {
		if nodes[i].Level < 0 {
			nodes[i].Level = 0
		}
	}
	for i := range links {
		l := &links[i]
		la, lb := nodes[at[l.A]].Level, nodes[at[l.B]].Level
		if lb < la {
			l.A, l.B, l.PortA, l.PortB = l.B, l.A, l.PortB, l.PortA
			la, lb = lb, la
		}
		l.Dep = lb == la+1
	}
	return root
}
