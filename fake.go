package main

import (
	"errors"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Fake SNMP agents for tests in this package and others (discovery, server).

// fakeAgent answers like a device would, from a table of OIDs.
type fakeAgent struct {
	mu    sync.Mutex
	vals  map[string]any
	fail  error
	gets  int
	walks int
}

func (f *fakeAgent) set(oid string, v any) { f.mu.Lock(); f.vals[oid] = v; f.mu.Unlock() }

func (f *fakeAgent) get(oids ...string) (map[string]any, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gets++
	if f.fail != nil {
		return nil, f.fail
	}
	out := map[string]any{}
	for _, o := range oids {
		if v, ok := f.vals[o]; ok {
			out[o] = v
		}
	}
	return out, nil
}

// oidLess compares OIDs number by number, the way an agent walks them.
func oidLess(a, b string) bool {
	x, y := strings.Split(strings.Trim(a, "."), "."), strings.Split(strings.Trim(b, "."), ".")
	for i := 0; i < len(x) && i < len(y); i++ {
		p, _ := strconv.Atoi(x[i])
		q, _ := strconv.Atoi(y[i])
		if p != q {
			return p < q
		}
	}
	return len(x) < len(y)
}

func (f *fakeAgent) walk(root string, limit int) ([]snmpVal, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.walks++
	if f.fail != nil {
		return nil, f.fail
	}
	var out []snmpVal
	for o, v := range f.vals {
		if strings.HasPrefix(o, root+".") {
			out = append(out, snmpVal{o, v})
		}
	}
	sort.Slice(out, func(i, j int) bool { return oidLess(out[i].OID, out[j].OID) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (f *fakeAgent) close() {}

// A FortiGate with two ports up and one turned off.
func fortigate() *fakeAgent {
	f := &fakeAgent{vals: map[string]any{
		oidSysName:       []byte("FGT-Branch-12"),
		oidSysDescr:      []byte("FortiGate-60F v7.4.4"),
		oidSysObjectID:   ".1.3.6.1.4.1.12356.101.1.641",
		oidSysUpTime:     int64(360000), // 3600 s
		oidFgCPU:         int64(7),
		oidFgMem:         int64(41),
		oidIfName + ".1": []byte("wan1"), oidIfName + ".2": []byte("internal1"), oidIfName + ".3": []byte("dmz"),
		oidIfAlias + ".1":     []byte("WE fiber"),
		oidIfHighSpeed + ".1": int64(1000), oidIfHighSpeed + ".2": int64(1000), oidIfHighSpeed + ".3": int64(0),
		oidIfAdmin + ".1": int64(1), oidIfAdmin + ".2": int64(1), oidIfAdmin + ".3": int64(2),
		oidIfOper + ".1": int64(1), oidIfOper + ".2": int64(1), oidIfOper + ".3": int64(2),
		oidIfHCIn + ".1": uint64(1_000_000), oidIfHCIn + ".2": uint64(0), oidIfHCIn + ".3": uint64(0),
		oidIfHCOut + ".1": uint64(2_000_000), oidIfHCOut + ".2": uint64(0), oidIfHCOut + ".3": uint64(0),
	}}
	return f
}

// fakeCommunity is the v2c community the fakes answer to. It is made up.
const fakeCommunity = "Br4nch-Read-0nly-2026"

// useAgents makes polls and discovery talk to the fakes, keyed by address,
// instead of the network. It returns a function that puts the real client
// back.
func useAgents(agents map[string]*fakeAgent) func() {
	old := dialSNMP
	dialSNMP = func(host string, p SnmpProfile, _ time.Duration) (asker, error) {
		a := agents[host]
		if a == nil || p.Community != fakeCommunity && p.Version == "2c" {
			return nil, errors.New("request timeout (after 1 retries)")
		}
		return a, nil
	}
	return func() { dialSNMP = old }
}
