package core

import "testing"

func TestCleanRejects(t *testing.T) {
	for _, addr := range []string{"10.0.0.1; rm", "a b", "<x>", "http://1.1.1.1"} {
		c := DefaultConfig()
		c.Devices = []Device{{ID: "a", Addr: addr}}
		if c.Clean() == nil {
			t.Errorf("accepted %q", addr)
		}
	}
}
