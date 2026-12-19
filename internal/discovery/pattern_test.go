package discovery

import (
	"errors"
	"strings"
	"testing"
)

func TestTargets(t *testing.T) {
	for _, c := range []struct {
		text        string
		n           int
		first, last string
	}{
		{"192.168.x.200-210", 256 * 11, "192.168.0.200", "192.168.255.210"},
		{"10.1-40.0.254", 40, "10.1.0.254", "10.40.0.254"},
		{"10.20.1,5,9-12.1", 6, "10.20.1.1", "10.20.12.1"},
		{"10.20.30.x", 254, "10.20.30.1", "10.20.30.254"},
		{"10.20.30.*", 254, "10.20.30.1", "10.20.30.254"},
		{"10.20.30.7", 1, "10.20.30.7", "10.20.30.7"},
		{"10.20.30.0", 254, "10.20.30.1", "10.20.30.254"},
		{"10.20.30.0/24", 254, "10.20.30.1", "10.20.30.254"},
		{"10.20.30.0/24 10.20.30.5; 10.20.31.1\n10.20.31.1", 255, "10.20.30.1", "10.20.31.1"},
		{"198.51.100.1-3,2", 3, "198.51.100.1", "198.51.100.3"},
	} {
		list, err := Targets(c.text)
		if err != nil || len(list) != c.n || list[0].String() != c.first || list[len(list)-1].String() != c.last {
			t.Errorf("%q: %d %v %v", c.text, len(list), err, list[:min(3, len(list))])
		}
	}
}

func TestTargetsRefused(t *testing.T) {
	for _, bad := range []string{"", "10.x.x.x", "10.0.0.0/8", "192.168.300.1", "192.168.1.210-200", "192.168.1", "10.1.2.3.4", "a.b.c.d", "10.1..1", "10.1.2.-", "10.1.2.1-", strings.Repeat("10.0.0.1 ", 65), "1000.1.1.1"} {
		if _, err := Targets(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	if _, err := Targets("10.x.x.1"); !errors.Is(err, ErrTooMany) {
		t.Errorf("65536 addresses: %v", err)
	}
	if l, err := Targets("10.0-63.x.1"); err != nil || len(l) != MaxScan {
		t.Errorf("exactly the limit: %d %v", len(l), err)
	}
}

func TestPlan(t *testing.T) {
	p, err := Plan("192.168.x.200-210")
	if err != nil || p.Count != 2816 || p.Subnets != 256 || !p.Confirm || p.First != "192.168.0.200" || p.Seconds < 14 {
		t.Fatalf("%+v %v", p, err)
	}
	if p, _ := Plan("10.20.30.0/24"); p.Confirm || p.Subnets != 1 {
		t.Fatalf("a /24 asks first: %+v", p)
	}
}
