package main

import (
	"encoding/json"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The sample map in examples/ must load, and must use only the address
// ranges kept for documentation (RFC 5737), so no real network leaks into it.
var docNets = []netip.Prefix{
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
}

func isDocAddr(s string) bool {
	a, err := netip.ParseAddr(s)
	if err != nil {
		return false
	}
	for _, p := range docNets {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

func loadSample(t *testing.T) *Config {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("examples", "fanar.sample.json"))
	if err != nil {
		t.Fatal(err)
	}
	c := defaultConfig()
	if err := json.Unmarshal(b, c); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestSampleConfigLoads(t *testing.T) {
	c := loadSample(t)
	devs, links, zones := len(c.Devices), len(c.Links), len(c.Zones)
	if err := c.clean(); err != nil {
		t.Fatal(err)
	}
	if len(c.Devices) != devs || len(c.Links) != links || len(c.Zones) != zones {
		t.Errorf("clean dropped items: %d/%d devices, %d/%d links, %d/%d zones", len(c.Devices), devs, len(c.Links), links, len(c.Zones), zones)
	}
	if devs < 5 {
		t.Errorf("only %d devices", devs)
	}

	// Through the real loader too, the way fanar.exe reads data/fanar.json.
	dir := t.TempDir()
	b, _ := os.ReadFile(filepath.Join("examples", "fanar.sample.json"))
	os.WriteFile(filepath.Join(dir, "fanar.json"), b, 0o600)
	s, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if got, err := s.LoadConfig(); err != nil || len(got.Devices) != devs {
		t.Errorf("LoadConfig: %v, %d devices", err, len(got.Devices))
	}
}

func TestSampleUsesDocumentationAddresses(t *testing.T) {
	for _, d := range loadSample(t).Devices {
		if d.Addr != "" && !isDocAddr(d.Addr) {
			t.Errorf("%s: %q is not a documentation address", d.Name, d.Addr)
		}
		if d.HTTP != "" {
			u, err := url.Parse(d.HTTP)
			if err != nil || !isDocAddr(u.Hostname()) {
				t.Errorf("%s: %q is not on a documentation address", d.Name, d.HTTP)
			}
		}
	}
}

// With the head office firewall down, the branches behind it are unreachable,
// not down. The camera hangs off an unmanaged switch with no address, so it
// follows the core switch above it.
func TestSampleDependencies(t *testing.T) {
	w := newWorld(loadSample(t))
	w.run(2 * time.Minute)
	for id, r := range w.e.devs {
		if r.checkable() {
			w.want(t, id, stUp)
		}
	}
	w.alive = func(id string, _ time.Time) bool { return id == "isp" }
	w.run(3 * time.Minute)
	w.want(t, "fw", stDown)
	for _, id := range []string{"core", "srv", "prn", "ap", "cam", "b1r", "b1p", "b2r", "b2c"} {
		w.want(t, id, stUnreach)
	}
	if a := alertKinds(w.e); a[stDown] != 1 || len(w.e.alerts) != 1 {
		t.Errorf("want one alert for the firewall, got %v", a)
	}
	w.alive = func(id string, _ time.Time) bool { return id != "core" && id != "cam" }
	w.run(3 * time.Minute)
	w.want(t, "fw", stUp)
	w.want(t, "core", stDown)
	w.want(t, "cam", stUnreach)
	w.want(t, "b1p", stUp)
}
