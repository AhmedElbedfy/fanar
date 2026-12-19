package core

import "testing"

func TestMapTree(t *testing.T) {
	c := DefaultConfig()
	at := [2]float64{100, 50}
	c.Maps = []Map{
		{ID: "eg", Name: "Egypt"},
		{ID: "cai", Name: "Cairo", Parent: "eg", At: &at},
		{ID: "b7", Name: "Branch 7", Parent: "cai", At: &at},
		{ID: "loop1", Name: "A", Parent: "loop2"},
		{ID: "loop2", Name: "B", Parent: "loop1"},
		{ID: "gone", Name: "C", Parent: "nowhere", At: &at},
		{ID: "self", Name: "D", Parent: "self"},
		{ID: "top", Name: "E", At: &at},
	}
	if err := c.Clean(); err != nil {
		t.Fatal(err)
	}
	p := map[string]Map{}
	for _, m := range c.Maps {
		p[m.ID] = m
	}
	if p["cai"].Parent != "eg" || p["b7"].Parent != "cai" || p["b7"].At == nil {
		t.Errorf("good tree changed: %+v", c.Maps)
	}
	if p["loop1"].Parent != "" && p["loop2"].Parent != "" {
		t.Error("a loop survived")
	}
	if p["gone"].Parent != "" || p["gone"].At != nil || p["self"].Parent != "" || p["top"].At != nil {
		t.Errorf("bad parents kept: %+v", c.Maps)
	}
	w := c.Within("eg")
	if len(w) != 3 {
		t.Errorf("within = %v", w)
	}
}

func TestMapTreeDepth(t *testing.T) {
	c := DefaultConfig()
	c.Maps = nil
	prev := ""
	for i := 0; i < 9; i++ {
		id := string(rune('a' + i))
		c.Maps = append(c.Maps, Map{ID: id, Name: id, Parent: prev})
		prev = id
	}
	if err := c.Clean(); err != nil {
		t.Fatal(err)
	}
	for _, m := range c.Maps {
		d, at := 0, m.Parent
		for at != "" {
			d++
			for _, x := range c.Maps {
				if x.ID == at {
					at = x.Parent
					break
				}
			}
		}
		if d >= MaxDepth {
			t.Errorf("%s is %d deep", m.ID, d)
		}
	}
}

func TestBackdropChecked(t *testing.T) {
	c := DefaultConfig()
	c.Maps[0].Bg = &Backdrop{Ext: "svg", W: 100, H: 100}
	c.Clean()
	if c.Maps[0].Bg != nil {
		t.Error("svg backdrop kept")
	}
	c.Maps[0].Bg = &Backdrop{Ext: "png", W: 800, H: 600, Fade: 200}
	c.Clean()
	if c.Maps[0].Bg == nil || c.Maps[0].Bg.Fade != 90 {
		t.Errorf("good backdrop: %+v", c.Maps[0].Bg)
	}
}
