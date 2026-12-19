package snmp

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"fanar/internal/core"
)

func ifByName(h Health, name string) IfNow {
	for _, f := range h.Ifs {
		if f.Name == name {
			return f
		}
	}
	return IfNow{Name: "missing"}
}

func TestPollReadsHealthAndTraffic(t *testing.T) {
	f, st := Fortigate(), &pollState{}
	t0 := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	h, err := poll(f, st, t0)
	if err != nil {
		t.Fatal(err)
	}
	if h.Name != "FGT-Branch-12" || h.Uptime != 3600 || h.CPU != 7 || h.Mem != 41 || len(h.Ifs) != 3 {
		t.Fatalf("first poll: %+v", h)
	}
	w := ifByName(h, "wan1")
	if !w.Up || w.Alias != "WE fiber" || w.Speed != 1e9 || w.In != -1 {
		t.Errorf("wan1 on the first poll: %+v (no rate yet)", w)
	}
	if d := ifByName(h, "dmz"); !d.Off || d.Up {
		t.Errorf("dmz is turned off: %+v", d)
	}

	// One minute later, 7.5 MB came in and 15 MB went out on wan1.
	f.set(oidIfHCIn+".1", uint64(1_000_000+7_500_000))
	f.set(oidIfHCOut+".1", uint64(2_000_000+15_000_000))
	f.set(OidSysUpTime, int64(366000))
	h, err = poll(f, st, t0.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	w = ifByName(h, "wan1")
	if w.In != 1_000_000 || w.Out != 2_000_000 {
		t.Errorf("wan1 rates: in %v out %v, want 1 Mbit/s and 2 Mbit/s", w.In, w.Out)
	}
	if i := ifByName(h, "internal1"); i.In != 0 || i.Out != 0 {
		t.Errorf("an idle port: %+v", i)
	}
}

func TestRates(t *testing.T) {
	for _, c := range []struct {
		name     string
		old, new uint64
		hc       bool
		speed    uint64
		want     float64
	}{
		{"normal", 100, 1100, true, 0, 8000 / 10},
		{"32-bit wrap", math.MaxUint32 - 99, 900, false, 0, 1000 * 8 / 10},
		{"64-bit reset", 5000, 100, true, 0, -1},
		{"faster than the port", 0, 10_000_000, true, 1_000_000, -1},
	} {
		if got := rate(c.old, c.new, 10, c.hc, c.speed); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestPollFallsBackOnOlderDevices(t *testing.T) {
	// No ifXTable and no 64-bit counters, a Cisco CPU and memory pool.
	f := &FakeAgent{Vals: map[string]any{
		OidSysName: []byte("SW-Core-1.corp.example"), OidSysDescr: []byte("Cisco IOS Software, C3750E"), OidSysObjectID: ".1.3.6.1.4.1.9.1.516", OidSysUpTime: int64(100),
		OidIfDescr + ".10101": []byte("GigabitEthernet1/0/1"), oidIfSpeed + ".10101": int64(100_000_000), oidIfOper + ".10101": int64(1),
		oidIfIn + ".10101": int64(4000), oidIfOut + ".10101": int64(8000),
		oidCiscoCPU + ".1": int64(12), oidCiscoMemUsed + ".1": int64(30), oidCiscoMemFree + ".1": int64(70),
	}}
	st := &pollState{}
	h, err := poll(f, st, time.Unix(1000, 0))
	if err != nil {
		t.Fatal(err)
	}
	if g := ifByName(h, "GigabitEthernet1/0/1"); g.Speed != 100_000_000 || !g.Up {
		t.Errorf("ifDescr fallback: %+v", h.Ifs)
	}
	if h.CPU != 12 || h.Mem != 30 || st.hc {
		t.Errorf("Cisco health: cpu %v mem %v hc %v", h.CPU, h.Mem, st.hc)
	}
	// A device that only has HOST-RESOURCES.
	g := &FakeAgent{Vals: map[string]any{OidSysName: []byte("srv"), OidSysUpTime: int64(1), OidSysObjectID: ".1.3.6.1.4.1.8072.3.2.10",
		oidHrCPU + ".196608": int64(10), oidHrCPU + ".196609": int64(30)}}
	h, err = poll(g, &pollState{}, time.Unix(1000, 0))
	if err != nil || h.CPU != 20 || h.Mem != -1 {
		t.Errorf("hrProcessorLoad: cpu %v mem %v err %v", h.CPU, h.Mem, err)
	}
}

func TestRebootGivesNoFalseRate(t *testing.T) {
	f, st := Fortigate(), &pollState{}
	poll(f, st, time.Unix(1000, 0))
	f.set(OidSysUpTime, int64(1000)) // 10 s: it just restarted
	f.set(oidIfHCIn+".1", uint64(9_000_000_000))
	h, _ := poll(f, st, time.Unix(1060, 0))
	if w := ifByName(h, "wan1"); w.In != -1 {
		t.Errorf("rate across a restart: %v", w.In)
	}
}

func TestSeriesKeepsRawAndAverages(t *testing.T) {
	var s Series
	t0 := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 30*60; i++ { // 30 hours, one poll a minute
		s.add(t0.Add(time.Duration(i)*time.Minute), float64(i%5), 1)
	}
	now := t0.Add(30 * time.Hour)
	if len(s.Raw) != seriesRaw || len(s.Agg) > seriesAgg {
		t.Errorf("kept %d raw and %d averages", len(s.Raw), len(s.Agg))
	}
	hour := s.points("1h", now)
	if len(hour) < 59 || len(hour) > 61 {
		t.Errorf("last hour has %d points", len(hour))
	}
	day := s.points("24h", now)
	if len(day) < 280 || len(day) > 290 {
		t.Errorf("24 hours has %d points", len(day))
	}
	if day[5][1] != 2 || day[5][2] != 1 {
		t.Errorf("a 5-minute average of 0..4 is 2: %v", day[5])
	}
}

// ---------- Profiles ----------

const community = FakeCommunity

func withAgents(t *testing.T, agents map[string]*FakeAgent) { t.Cleanup(UseAgents(agents)) }

func newTestPoller(t *testing.T) *Poller {
	dir := t.TempDir()
	return NewPoller(filepath.Join(dir, "snmp.json"), filepath.Join(dir, "snmp-history.bin"))
}

func addV2(t *testing.T, p *Poller) string {
	id, err := p.Change(ProfileChange{Name: "Branches", Version: "2c", Community: community})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestProfileSecretsAreMasked(t *testing.T) {
	p := newTestPoller(t)
	id := addV2(t, p)
	v3, err := p.Change(ProfileChange{Version: "3", User: "fanar", Level: "authPriv", AuthProto: "SHA256", AuthPass: "auth-pass-123", PrivProto: "AES", PrivPass: "priv-pass-456"})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(p.View())
	for _, secret := range []string{community, "auth-pass-123", "priv-pass-456"} {
		if strings.Contains(string(b), secret) {
			t.Errorf("the view shows %q: %s", secret, b)
		}
	}
	v := p.View()
	if len(v.Profiles) != 2 || v.Profiles[0].ID != id || !v.Profiles[0].CommunitySet || v.Profiles[0].CommunityEnd != "2026" {
		t.Errorf("v2c view: %+v", v.Profiles)
	}
	if x := v.Profiles[1]; x.ID != v3 || x.User != "fanar" || !x.AuthSet || !x.PrivSet || x.Name != "SNMPv3 fanar" {
		t.Errorf("v3 view: %+v", x)
	}
	fi, err := os.Stat(p.path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("snmp.json is %v, want -rw-------", fi.Mode().Perm())
	}
	// A restart reads them back.
	q := NewPoller(p.path, p.hpath)
	if len(q.conf.Profiles) != 2 || q.conf.Profiles[0].Community != community {
		t.Errorf("reloaded %+v", q.conf.Profiles)
	}
}

func TestEmptySecretKeepsTheSavedOne(t *testing.T) {
	p := newTestPoller(t)
	id := addV2(t, p)
	if _, err := p.Change(ProfileChange{ID: id, Name: "Renamed", Version: "2c"}); err != nil {
		t.Fatal(err)
	}
	if c := p.conf.Profiles[0]; c.Community != community || c.Name != "Renamed" {
		t.Errorf("after a rename: %+v", c)
	}
	// Switching to v3 drops the community; v3 needs its own secrets.
	if _, err := p.Change(ProfileChange{ID: id, Version: "3", User: "fanar", Level: "authNoPriv", AuthProto: "SHA"}); err == nil {
		t.Error("v3 without a password was accepted")
	}
	if _, err := p.Change(ProfileChange{ID: id, Version: "3", User: "fanar", Level: "authNoPriv", AuthProto: "SHA", AuthPass: "auth-pass-123"}); err != nil {
		t.Fatal(err)
	}
	if c := p.conf.Profiles[0]; c.Community != "" || c.AuthPass != "auth-pass-123" || c.PrivPass != "" {
		t.Errorf("after switching to v3: %+v", c)
	}
	// Changing how the password is checked needs the password again.
	if _, err := p.Change(ProfileChange{ID: id, Version: "3", User: "fanar", Level: "authNoPriv", AuthProto: "SHA512"}); err == nil {
		t.Error("a new auth protocol kept the old password")
	}
	// Back to v2c needs a community.
	if _, err := p.Change(ProfileChange{ID: id, Version: "2c"}); err == nil {
		t.Error("v2c without a community was accepted")
	}
}

func TestProfileChecksInput(t *testing.T) {
	p := newTestPoller(t)
	for _, ch := range []ProfileChange{
		{Version: "1", Community: "x"},
		{Version: "2c", Community: "has space"},
		{Version: "2c", Community: "ok", Port: 70000},
		{Version: "3", User: "", Level: "noAuthNoPriv"},
		{Version: "3", User: "u", Level: "authPriv", AuthProto: "SHA", AuthPass: "short", PrivProto: "AES", PrivPass: "long-enough"},
		{Version: "3", User: "u", Level: "authPriv", AuthProto: "SHA", AuthPass: "long-enough", PrivProto: "ROT13", PrivPass: "long-enough"},
	} {
		if _, err := p.Change(ch); err == nil {
			t.Errorf("accepted %+v", ch)
		}
	}
	if _, err := p.Change(ProfileChange{Version: "3", User: "monitor", Level: "noAuthNoPriv"}); err != nil {
		t.Errorf("noAuthNoPriv: %v", err)
	}
	if _, err := p.Change(ProfileChange{ID: "pnothere", Version: "2c", Community: "x"}); err == nil {
		t.Error("changed a profile that is not there")
	}
	// Removing the last profile deletes the file.
	id := p.conf.Profiles[0].ID
	if _, err := p.Change(ProfileChange{ID: id, Forget: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p.path); !os.IsNotExist(err) {
		t.Errorf("snmp.json should be gone: %v", err)
	}
}

func TestSnmpSecretsStayOutOfTheMap(t *testing.T) {
	dir := t.TempDir()
	st, err := core.OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	p := NewPoller(st.Path("snmp.json"), st.Path("snmp-history.bin"))
	id := addV2(t, p)
	c := core.DefaultConfig()
	c.Devices = []core.Device{{ID: "fw", Name: "FW", Addr: "192.0.2.1", Ping: true, Snmp: id}}
	if err := c.Clean(); err != nil {
		t.Fatal(err)
	}
	if c.Devices[0].Snmp != id {
		t.Fatalf("the profile id was dropped: %q", c.Devices[0].Snmp)
	}
	if err := st.SaveConfig(c); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(st.Path("fanar.json"))
	if strings.Contains(string(b), community) || !strings.Contains(string(b), id) {
		t.Errorf("fanar.json: %s", b)
	}
	// An id that is not an id is dropped.
	c.Devices[0].Snmp = "<script>"
	c.Clean()
	if c.Devices[0].Snmp != "" {
		t.Errorf("bad profile id kept: %q", c.Devices[0].Snmp)
	}
}

func TestSnmpErrorsHideTheSecret(t *testing.T) {
	p := SnmpProfile{Version: "2c", Community: community}
	s := SnmpError(errors.New("request timeout (after 1 retries)"), "192.0.2.1", p)
	if !strings.Contains(s, "No SNMP answer from 192.0.2.1") || !strings.Contains(s, "community") {
		t.Errorf("timeout: %s", s)
	}
	s = SnmpError(errors.New("weird failure with "+community), "192.0.2.1", p)
	if strings.Contains(s, community) {
		t.Errorf("shows the community: %s", s)
	}
	v3 := SnmpProfile{Version: "3", User: "u", AuthPass: "auth-pass-123"}
	if s := SnmpError(errors.New("wrong digest"), "192.0.2.1", v3); !strings.Contains(s, "refused the SNMPv3 user") {
		t.Errorf("v3 auth: %s", s)
	}
}

// ---------- The poller ----------

func syncOne(t *testing.T, p *Poller, devs ...core.Device) *core.Config {
	c := core.DefaultConfig()
	c.Devices = devs
	if err := c.Clean(); err != nil {
		t.Fatal(err)
	}
	p.Sync(c)
	return c
}

func TestPollerFollowsTheMap(t *testing.T) {
	p := newTestPoller(t)
	id := addV2(t, p)
	f := Fortigate()
	withAgents(t, map[string]*FakeAgent{"192.0.2.1": f})
	syncOne(t, p, core.Device{ID: "fw", Addr: "192.0.2.1", Ping: true, Snmp: id}, core.Device{ID: "pc", Addr: "192.0.2.50", Ping: true})
	if len(p.runs) != 1 || p.runs["fw"] == nil {
		t.Fatalf("runs: %v", p.runs)
	}
	r := p.runs["fw"]
	p.run(r)
	f.set(oidIfHCIn+".1", uint64(1_000_000+7_500_000))
	r.st.prevAt = r.st.prevAt.Add(-time.Minute) // as if a minute passed
	p.run(r)

	live := p.Live()["fw"]
	if !live.OK || live.CPU != 7 || live.Ports["wan1"][0].(float64) <= 0 {
		t.Errorf("live: %+v", live)
	}
	if _, ok := live.Ports["dmz"]; ok {
		t.Error("a port that is down is in the summary")
	}
	v, ok := p.Device("fw")
	if !ok || v["profile"] != "Branches" {
		t.Errorf("device view: %v", v)
	}
	if pts, ok := p.Points("fw", "wan1", "1h"); !ok || len(pts) != 1 {
		t.Errorf("wan1 graph: %v %v", pts, ok)
	}
	if pts, ok := p.Points("fw", "cpu", "1h"); !ok || len(pts) != 2 || pts[1][1] != 7 || pts[1][2] != 41 {
		t.Errorf("cpu graph: %v", pts)
	}
	if _, ok := p.Points("fw", "dmz", "1h"); ok {
		t.Error("a port that never came up has a graph")
	}

	// Pausing the device, or taking its profile away, stops the polls.
	syncOne(t, p, core.Device{ID: "fw", Addr: "192.0.2.1", Ping: true, Snmp: id, Paused: true})
	if len(p.runs) != 0 {
		t.Error("a paused device is still asked")
	}
}

func TestPollerSaysWhatWentWrong(t *testing.T) {
	p := newTestPoller(t)
	id := addV2(t, p)
	withAgents(t, map[string]*FakeAgent{})
	syncOne(t, p, core.Device{ID: "fw", Addr: "192.0.2.9", Ping: true, Snmp: id}, core.Device{ID: "gone", Addr: "192.0.2.8", Ping: true, Snmp: "pmissing"})
	p.run(p.runs["fw"])
	p.run(p.runs["gone"])
	live := p.Live()
	if l := live["fw"]; l.OK || !strings.Contains(l.Error, "No SNMP answer from 192.0.2.9") {
		t.Errorf("no answer: %+v", l)
	}
	if l := live["gone"]; !strings.Contains(l.Error, "profile for this device was removed") {
		t.Errorf("removed profile: %+v", l)
	}
}

func TestNewAddressStartsClean(t *testing.T) {
	p := newTestPoller(t)
	id := addV2(t, p)
	withAgents(t, map[string]*FakeAgent{"192.0.2.1": Fortigate(), "192.0.2.2": Fortigate()})
	syncOne(t, p, core.Device{ID: "fw", Addr: "192.0.2.1", Ping: true, Snmp: id})
	p.run(p.runs["fw"])
	if len(p.runs["fw"].hist.CPU.Raw) != 1 {
		t.Fatal("no CPU point")
	}
	syncOne(t, p, core.Device{ID: "fw", Addr: "192.0.2.2", Ping: true, Snmp: id})
	if r := p.runs["fw"]; len(r.hist.CPU.Raw) != 0 || r.now.T != 0 {
		t.Error("graphs of the old address were kept")
	}
}

func TestSnmpHistorySurvivesARestart(t *testing.T) {
	p := newTestPoller(t)
	id := addV2(t, p)
	withAgents(t, map[string]*FakeAgent{"192.0.2.1": Fortigate()})
	c := syncOne(t, p, core.Device{ID: "fw", Addr: "192.0.2.1", Ping: true, Snmp: id})
	p.run(p.runs["fw"])
	p.SaveHistory()
	q := NewPoller(p.path, p.hpath)
	q.Sync(c)
	if r := q.runs["fw"]; r == nil || len(r.hist.CPU.Raw) != 1 || r.hist.Ifs["wan1"] == nil {
		t.Errorf("history after a restart: %+v", r)
	}
	// A damaged file is set aside, not trusted.
	os.WriteFile(p.hpath, []byte("not gob"), 0o600)
	NewPoller(p.path, p.hpath)
	if _, err := os.Stat(p.hpath + ".damaged"); err != nil {
		t.Errorf("damaged file: %v", err)
	}
}

// Polls run while the map and the profiles change, as they do when someone
// edits the map. Run with -race.
func TestPollerUnderChange(t *testing.T) {
	p := newTestPoller(t)
	id := addV2(t, p)
	withAgents(t, map[string]*FakeAgent{"192.0.2.1": Fortigate(), "192.0.2.2": Fortigate()})
	syncOne(t, p, core.Device{ID: "fw", Addr: "192.0.2.1", Ping: true, Snmp: id})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 200; i++ {
			p.mu.Lock()
			for _, r := range p.runs {
				r.next = time.Time{}
			}
			p.mu.Unlock()
			p.tick(time.Now())
			time.Sleep(time.Millisecond)
		}
	}()
	for i := 0; i < 100; i++ {
		syncOne(t, p, core.Device{ID: "fw", Addr: "192.0.2." + strconv.Itoa(1+i%2), Ping: true, Snmp: id})
		p.Live()
		p.Device("fw")
		p.Points("fw", "wan1", "24h")
		if i%10 == 0 {
			p.Change(ProfileChange{ID: id, Name: "Branches", Version: "2c"})
		}
	}
	<-done
	p.SaveHistory()
}

func TestRefusedSaysSNMPIsOff(t *testing.T) {
	s := SnmpError(errors.New("read udp 127.0.0.1:5->192.0.2.3:161: recvfrom: connection refused"), "192.0.2.3", SnmpProfile{Version: "2c", Community: community})
	if !strings.Contains(s, "nothing answers SNMP on UDP port 161") {
		t.Errorf("refused: %s", s)
	}
}
