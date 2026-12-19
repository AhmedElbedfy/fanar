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

func TestCleanWansAndDates(t *testing.T) {
	c := DefaultConfig()
	c.Devices = []Device{{ID: "a", Name: "Branch", Addr: "192.0.2.1",
		Wans:  []Wan{{ID: "w1", Addr: "198.51.100.1", Loss: 500}, {ID: "w2", Name: "4G", Addr: "203.0.113.9"}},
		Dates: []Due{{ID: "d1", What: "  Support  ", On: "2027-03-31"}}}}
	if err := c.Clean(); err != nil {
		t.Fatal(err)
	}
	w := c.Devices[0].Wans
	if w[0].Name != "WAN1" || w[0].Loss != 100 || w[0].LossLimit() != 100 || w[1].MsLimit() != WanMs {
		t.Errorf("wans: %+v", w)
	}
	if c.Devices[0].Dates[0].What != "Support" {
		t.Errorf("dates: %+v", c.Devices[0].Dates)
	}
	c.Devices[0].Wans = append(c.Devices[0].Wans, Wan{ID: "w3"})
	if c.Clean() != nil || len(c.Devices[0].Wans) != 2 {
		t.Error("a link with no address yet is dropped, not refused")
	}
	if c.Settings.WanEvery != 60 || c.Settings.WanPings != 5 || c.Settings.WarnDays != 30 {
		t.Errorf("settings: %+v", c.Settings)
	}
	for _, bad := range []Device{
		{ID: "a", Wans: []Wan{{ID: "w", Addr: "1.2.3.4; rm"}}},
		{ID: "a", Wans: []Wan{{ID: "w", Addr: "1.2.3.4"}, {ID: "w", Addr: "1.2.3.5"}}},
		{ID: "a", Dates: []Due{{ID: "d", What: "x", On: "31/03/2027"}}},
	} {
		c := DefaultConfig()
		c.Devices = []Device{bad}
		if c.Clean() == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}
