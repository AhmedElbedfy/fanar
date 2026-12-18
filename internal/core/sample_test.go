package core

import (
	"encoding/json"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"testing"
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
	b, err := os.ReadFile(filepath.Join("..", "..", "examples", "fanar.sample.json"))
	if err != nil {
		t.Fatal(err)
	}
	c := DefaultConfig()
	if err := json.Unmarshal(b, c); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestSampleConfigLoads(t *testing.T) {
	c := loadSample(t)
	devs, links, zones := len(c.Devices), len(c.Links), len(c.Zones)
	if err := c.Clean(); err != nil {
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
	b, _ := os.ReadFile(filepath.Join("..", "..", "examples", "fanar.sample.json"))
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
