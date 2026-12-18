package tray

import (
	"fanar/internal/core"
	"fanar/internal/monitor"
)

// colors and sizes are the tray icons in icons/, drawn by res/icon.py.
var (
	colors = []string{"green", "amber", "red", "grey"}
	sizes  = []int{16, 20, 24, 32, 48, 64}
)

// look picks the tray icon's color and its tooltip from the counts: red when
// anything is down, amber for a warning, grey when nothing answers.
func look(c monitor.Tally) (color, tip string) {
	color, tip = "green", "Fanar\n"+core.Itoa(c.Up)+" up"
	total := c.Up + c.Warn + c.Down + c.Unreach + c.Unknown
	switch {
	case c.Blind:
		color, tip = "grey", "Fanar\nNo device answers. Check this PC's network"
	case c.Down > 0:
		color, tip = "red", "Fanar\n"+core.Itoa(c.Down)+" down"
		if c.Unreach > 0 {
			tip += ", " + core.Itoa(c.Unreach) + " unreachable"
		}
		tip += ", " + core.Itoa(c.Up) + " up"
	case c.Warn > 0:
		color, tip = "amber", "Fanar\n"+core.Itoa(c.Warn)+" with a warning, "+core.Itoa(c.Up)+" up"
	case total == 0 || c.Up == 0:
		color, tip = "grey", "Fanar"
	}
	return color, tip
}
