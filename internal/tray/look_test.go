package tray

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"fanar/internal/monitor"
)

func TestLook(t *testing.T) {
	for _, c := range []struct {
		t     monitor.Tally
		color string
		tip   string
	}{
		{monitor.Tally{Up: 5}, "green", "5 up"},
		{monitor.Tally{Up: 4, Down: 1, Unreach: 2}, "red", "1 down, 2 unreachable, 4 up"},
		{monitor.Tally{Up: 4, Warn: 1}, "amber", "1 with a warning, 4 up"},
		{monitor.Tally{Up: 4, Down: 1, Blind: true}, "grey", "No device answers"},
		{monitor.Tally{}, "grey", "Fanar"},
		{monitor.Tally{Paused: 3}, "grey", "Fanar"},
	} {
		color, tip := look(c.t)
		if color != c.color || !strings.Contains(tip, c.tip) {
			t.Errorf("%+v: got %s %q, want %s %q", c.t, color, tip, c.color, c.tip)
		}
	}
}

// Every icon the tray loads must exist, or Windows shows a blank square.
func TestIconsExist(t *testing.T) {
	for _, c := range colors {
		for _, n := range sizes {
			if _, err := os.Stat(filepath.Join("icons", c+"-"+strconv.Itoa(n)+".png")); err != nil {
				t.Error(err)
			}
		}
	}
}
