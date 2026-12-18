package main

import "testing"

func TestCleanRejects(t *testing.T) {
	for _, addr := range []string{"10.0.0.1; rm", "a b", "<x>", "http://1.1.1.1"} {
		c := defaultConfig()
		c.Devices = []Device{{ID: "a", Addr: addr}}
		if c.clean() == nil {
			t.Errorf("accepted %q", addr)
		}
	}
	if _, l, err := hosts("10.1.2.9/24"); err != nil || len(l) != 254 {
		t.Errorf("hosts: %d %v", len(l), err)
	}
	if _, _, err := hosts("10.0.0.0/8"); err == nil {
		t.Error("accepted a /8")
	}
}
