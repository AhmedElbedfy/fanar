package discovery

import (
	"errors"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"fanar/internal/snmp"
)

// A small branch: a FortiGate, a Cisco switch behind it, and on the switch a
// FortiAP (seen by LLDP) and an IP phone (seen by CDP) outside the subnet.
func branch() map[string]*snmp.FakeAgent {
	fw := snmp.Fortigate()
	for k, v := range map[string]any{
		snmp.OidIfName + ".5":                []byte("internal1"),
		lldpRem + ".9.0.5.1":                 []byte("SW-Branch-12.corp.example"),
		lldpRem + ".6.0.5.1":                 int64(5),
		lldpRem + ".7.0.5.1":                 []byte("Gi1/0/48"),
		lldpRem + ".10.0.5.1":                []byte("Cisco IOS Software, C2960X"),
		lldpRem + ".12.0.5.1":                []byte{0x20, 0},
		lldpManAddr + ".0.5.1.1.4.192.0.2.2": int64(2),
		lldpLocPort + ".2.5":                 int64(7),
		lldpLocPort + ".3.5":                 []byte("5"),
		lldpLocPort + ".4.5":                 []byte("internal1 port"),
	} {
		fw.Vals[k] = v
	}
	sw := &snmp.FakeAgent{Vals: map[string]any{
		snmp.OidSysName: []byte("SW-Branch-12.corp.example"), snmp.OidSysDescr: []byte("Cisco IOS Software, C2960X Software"), snmp.OidSysObjectID: ".1.3.6.1.4.1.9.1.1208", snmp.OidSysUpTime: int64(1),
		snmp.OidIfName + ".10101": []byte("Gi1/0/1"), snmp.OidIfName + ".10103": []byte("Gi1/0/3"), snmp.OidIfName + ".10148": []byte("Gi1/0/48"),
		// LLDP: a FortiAP, named by MAC, with its port description.
		lldpRem + ".5.0.10101.2":  []byte{0, 0x09, 0x0f, 1, 2, 3},
		lldpRem + ".9.0.10101.2":  []byte("FAP-Branch-12"),
		lldpRem + ".6.0.10101.2":  int64(3),
		lldpRem + ".7.0.10101.2":  []byte{0, 0x09, 0x0f, 1, 2, 3},
		lldpRem + ".8.0.10101.2":  []byte("eth0"),
		lldpRem + ".12.0.10101.2": []byte{0x10, 0},
		lldpLocPort + ".2.10101":  int64(5),
		lldpLocPort + ".3.10101":  []byte("Gi1/0/1"),
		// CDP: the FortiGate back again, and a phone.
		cdpCache + ".3.10148.1": int64(1), cdpCache + ".4.10148.1": []byte{192, 0, 2, 1},
		cdpCache + ".6.10148.1": []byte("FGT-Branch-12"), cdpCache + ".7.10148.1": []byte("internal1"), cdpCache + ".8.10148.1": []byte("FortiGate-60F"),
		cdpCache + ".3.10103.2": int64(1), cdpCache + ".4.10103.2": []byte{198, 51, 100, 20},
		cdpCache + ".6.10103.2": []byte("SEP001122334455"), cdpCache + ".7.10103.2": []byte("Port 1"),
		cdpCache + ".8.10103.2": []byte("Cisco IP Phone 8841"), cdpCache + ".9.10103.2": []byte{0, 0, 0, 0x90},
	}}
	return map[string]*snmp.FakeAgent{"192.0.2.1": fw, "192.0.2.2": sw}
}

func node(t *testing.T, ns []DNode, key string) DNode {
	t.Helper()
	for _, n := range ns {
		if n.Key == key {
			return n
		}
	}
	t.Fatalf("no node %q in %+v", key, ns)
	return DNode{}
}

func link(ls []DLink, a, b string) *DLink {
	for i, l := range ls {
		if (l.A == a && l.B == b) || (l.A == b && l.B == a) {
			return &ls[i]
		}
	}
	return nil
}

func TestNeighboursFromLLDPAndCDP(t *testing.T) {
	ag := branch()
	fw := discoverOne1(t, ag, "192.0.2.1")
	if len(fw.nbs) != 1 {
		t.Fatalf("FortiGate neighbours: %+v", fw.nbs)
	}
	if n := fw.nbs[0]; n.local != "internal1" || n.port != "Gi1/0/48" || n.ip != "192.0.2.2" || n.via != "LLDP" || n.caps&capSwitch == 0 {
		t.Errorf("FortiGate's neighbour: %+v", n)
	}
	sw := discoverOne1(t, ag, "192.0.2.2")
	got := map[string]neighbour{}
	for _, n := range sw.nbs {
		got[n.via+" "+n.name] = n
	}
	if n := got["LLDP FAP-Branch-12"]; n.local != "Gi1/0/1" || n.port != "eth0" || n.caps&capAP == 0 {
		t.Errorf("FortiAP by LLDP: %+v", n)
	}
	if n := got["CDP FGT-Branch-12"]; n.local != "Gi1/0/48" || n.port != "internal1" || n.ip != "192.0.2.1" {
		t.Errorf("FortiGate by CDP: %+v", n)
	}
	if n := got["CDP SEP001122334455"]; n.ip != "198.51.100.20" || n.caps&capPhone == 0 || n.local != "Gi1/0/3" {
		t.Errorf("phone by CDP: %+v", n)
	}
}

func discoverOne1(t *testing.T, ag map[string]*snmp.FakeAgent, ip string) *sysInfo {
	useFakes(t, ag)
	info := discoverOne(ip, snmp.SnmpProfile{Version: "2c", Community: snmp.FakeCommunity})
	if info.err != "" {
		t.Fatal(info.err)
	}
	return info
}

func TestMergeBuildsOneDrawing(t *testing.T) {
	useFakes(t, branch())
	p := snmp.SnmpProfile{Version: "2c", Community: snmp.FakeCommunity}
	infos := map[string]*sysInfo{}
	for _, ip := range []string{"192.0.2.1", "192.0.2.2", "192.0.2.3"} {
		infos[ip] = discoverOne(ip, p)
	}
	found := []foundHost{{"192.0.2.1", "", 1}, {"192.0.2.2", "", 2}, {"192.0.2.3", "pc-3.corp.example", 3}}
	nodes, links := merge(found, infos)
	if len(nodes) != 5 || len(links) != 3 {
		t.Fatalf("%d nodes, %d links: %+v %+v", len(nodes), len(links), nodes, links)
	}
	if n := node(t, nodes, "192.0.2.1"); n.Type != "firewall" || n.Name != "FGT-Branch-12" || !n.SNMP {
		t.Errorf("FortiGate: %+v", n)
	}
	if n := node(t, nodes, "192.0.2.2"); n.Type != "switch" || n.Name != "SW-Branch-12" {
		t.Errorf("switch: %+v", n)
	}
	if n := node(t, nodes, "192.0.2.3"); n.SNMP || n.Name != "pc-3" || !strings.Contains(n.Note, "No SNMP answer") {
		t.Errorf("a PC without SNMP: %+v", n)
	}
	if n := node(t, nodes, "n:sep001122334455"); n.Type != "phone" || n.IP != "198.51.100.20" || n.Seen != "neighbour" || n.Ms != -1 {
		t.Errorf("phone: %+v", n)
	}
	if n := node(t, nodes, "n:fap-branch-12"); n.Type != "ap" || n.IP != "" {
		t.Errorf("FortiAP: %+v", n)
	}
	// Both ends said it, so one cable, with a port at each end.
	l := link(links, "192.0.2.1", "192.0.2.2")
	if l == nil || l.PortA != "internal1" || l.PortB != "Gi1/0/48" || l.Via != "LLDP and CDP" {
		t.Errorf("FortiGate to switch: %+v", l)
	}

	root := orient(nodes, links, "")
	if root != "192.0.2.1" {
		t.Errorf("the top should be the FortiGate, got %q", root)
	}
	if l := link(links, "192.0.2.1", "192.0.2.2"); l.A != "192.0.2.1" || !l.Dep {
		t.Errorf("FortiGate is above the switch: %+v", l)
	}
	if l := link(links, "192.0.2.2", "n:fap-branch-12"); l.A != "192.0.2.2" || !l.Dep || l.PortA != "Gi1/0/1" {
		t.Errorf("switch is above the AP: %+v", l)
	}
	if n := node(t, nodes, "n:sep001122334455"); n.Level != 2 || n.Up != "192.0.2.2" {
		t.Errorf("phone level: %+v", n)
	}
	// Choosing the switch as the top turns the first cable around, ports too.
	orient(nodes, links, "192.0.2.2")
	if l := link(links, "192.0.2.1", "192.0.2.2"); l.A != "192.0.2.2" || l.PortA != "Gi1/0/48" || l.PortB != "internal1" {
		t.Errorf("turned around: %+v", l)
	}
}

func TestOrientLeavesEqualsLevel(t *testing.T) {
	nodes := []DNode{{Key: "a", Type: "switch", Deg: 2}, {Key: "b", Type: "switch", Deg: 2}, {Key: "c", Type: "switch", Deg: 2}, {Key: "x", Deg: 1}, {Key: "y", Type: "router", Deg: 1}, {Key: "z"}}
	links := []DLink{{A: "a", B: "b"}, {A: "c", B: "a"}, {A: "b", B: "c"}, {A: "x", B: "y"}}
	orient(nodes, links, "a")
	if !links[0].Dep || !links[1].Dep || links[1].A != "a" {
		t.Errorf("from a: %+v", links)
	}
	if links[2].Dep {
		t.Errorf("b and c are at the same level: %+v", links[2])
	}
	// The separate pair gets its own top, the router.
	if links[3].A != "y" || !links[3].Dep {
		t.Errorf("x and y: %+v", links[3])
	}
	if n := node(t, nodes, "z"); n.Level != 0 || n.Up != "" {
		t.Errorf("a device with no cable: %+v", n)
	}
}

func TestDiscoveryRunsOnlyOnTheSubnetGiven(t *testing.T) {
	ag := branch()
	useFakes(t, ag)
	oldPing, oldLookup := pingFn, lookupFn
	t.Cleanup(func() { pingFn, lookupFn = oldPing, oldLookup })
	var pinged []string
	var mu sync.Mutex
	alive := map[string]bool{"192.0.2.1": true, "192.0.2.2": true, "192.0.2.3": true}
	pingFn = func(ip net.IP, _ time.Duration) (float64, error) {
		mu.Lock()
		pinged = append(pinged, ip.String())
		mu.Unlock()
		if alive[ip.String()] {
			return 1.5, nil
		}
		return 0, errors.New("no answer")
	}
	lookupFn = func(ip string) string { return "" }

	var d Discovery
	if err := d.Start("192.0.2.0/16", nil); err == nil {
		t.Error("a /16 was accepted")
	}
	prof := snmp.SnmpProfile{ID: "pbranch", Version: "2c", Community: snmp.FakeCommunity}
	if err := d.Start("192.0.2.0/29", &prof); err != nil {
		t.Fatal(err)
	}
	if err := d.Start("192.0.2.0/29", &prof); err == nil {
		// It may have finished already on a fast machine; only a second start
		// while busy must be refused.
		d.mu.Lock()
		busy := d.Busy
		d.mu.Unlock()
		if busy {
			t.Error("a second discovery started")
		}
	}
	deadline := time.Now().Add(5 * time.Second)
	var v map[string]any
	for time.Now().Before(deadline) {
		if v = d.View(""); !v["busy"].(bool) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if v["busy"].(bool) {
		t.Fatal("discovery did not finish")
	}
	for _, ip := range pinged {
		if !strings.HasPrefix(ip, "192.0.2.") {
			t.Errorf("pinged %s outside the subnet", ip)
		}
	}
	nodes := v["nodes"].([]DNode)
	if len(nodes) != 5 || v["answered"].(int) != 2 || v["asked"].(int) != 3 || v["root"] != "192.0.2.1" {
		t.Errorf("result: %+v", v)
	}
	// Picking another top re-points the cables without asking again.
	count := func() int { a := ag["192.0.2.2"]; a.Mu.Lock(); defer a.Mu.Unlock(); return a.Walks }
	walks := count()
	v = d.View("192.0.2.2")
	if v["root"] != "192.0.2.2" || count() != walks {
		t.Errorf("re-pointing: root %v, walks %d then %d", v["root"], walks, count())
	}
}

func TestNames(t *testing.T) {
	for in, want := range map[string]string{"SW-1.corp.example": "sw-1", "sw-1(FOC1234X)": "sw-1", " FGT-12 ": "fgt-12", "192.0.2.5": "192.0.2.5"} {
		if got := normName(in); got != want {
			t.Errorf("normName(%q) = %q, want %q", in, got, want)
		}
	}
	for descr, want := range map[string]string{
		"FortiGate-60F v7.4.4": "firewall", "FortiSwitch-148F": "switch", "FortiAP-231G": "ap",
		"Cisco IOS Software, ISR Software": "router", "Cisco IOS Software, C9200L": "switch", "HP ETHERNET MULTI-ENVIRONMENT,JetDirect": "printer",
	} {
		if got := guessType(descr, "", 0); got != want {
			t.Errorf("guessType(%q) = %q, want %q", descr, got, want)
		}
	}
}

func useFakes(t *testing.T, agents map[string]*snmp.FakeAgent) { t.Cleanup(snmp.UseAgents(agents)) }
