package discovery

import "testing"

func TestScanSubnetSize(t *testing.T) {
	if _, l, err := hosts("10.1.2.9/24"); err != nil || len(l) != 254 {
		t.Errorf("hosts: %d %v", len(l), err)
	}
	if _, _, err := hosts("10.0.0.0/8"); err == nil {
		t.Error("accepted a /8")
	}
}
