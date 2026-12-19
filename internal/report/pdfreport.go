package report

import (
	"strings"
	"time"

	"fanar/internal/core"
)

// PDF draws the report on A4 pages.
func PDF(r Report) []byte {
	d := newPDF()
	const left, rightX = 42.0, pageW - 42
	y := 0.0
	page := 1
	foot := func() {
		d.hline(left, rightX, pageH-40, line)
		d.text(left, pageH-28, 8, false, ink2, "Fanar uptime report, "+Title(r)+". Maintenance time is not counted as downtime.")
		d.right(rightX, pageH-28, 8, false, ink2, "Page "+core.Itoa(page))
	}
	need := func(h float64) {
		if y+h > pageH-60 {
			foot()
			d.addPage()
			page++
			y = 50
		}
	}
	// Title and summary.
	d.box(0, 0, pageW, 92, paper)
	d.text(left, 44, 20, true, ink, "Uptime report")
	d.text(left, 66, 11, false, ink2, Title(r)+"  ·  made "+time.Unix(r.Made, 0).Format("2 Jan 2006 15:04"))
	y = 118
	tiles := [][2]string{{PctText(r.Up), "average uptime"}, {core.Itoa(r.Devices), "devices checked"}, {core.Itoa(r.Outages), "outages"}, {SpanText(r.DownSec), "time down in all"}}
	tw := (rightX - left - 30) / 4
	for i, t := range tiles {
		x := left + float64(i)*(tw+10)
		d.box(x, y, tw, 52, paper)
		c := ink
		if i == 0 {
			c = colour(r.Up)
		}
		d.text(x+10, y+24, 16, true, c, t[0])
		d.text(x+10, y+41, 8.5, false, ink2, t[1])
	}
	y += 78
	if r.Devices == 0 {
		d.text(left, y, 11, false, ink2, "No device was checked in this period.")
		foot()
		return d.bytes("Fanar uptime report")
	}

	// A table with a header row; cols are [title, x, width, right aligned].
	type col struct {
		t     string
		x, w  float64
		right bool
	}
	head := func(title string, cols []col) {
		need(50)
		d.text(left, y, 12.5, true, ink, title)
		y += 16
		for _, c := range cols {
			if c.right {
				d.right(c.x+c.w, y, 8, true, ink2, c.t)
			} else {
				d.text(c.x, y, 8, true, ink2, c.t)
			}
		}
		y += 5
		d.hline(left, rightX, y, line)
		y += 12
	}
	cell := func(c col, s string, bold bool, clr rgb) {
		s = fit(s, c.w, 9, bold)
		if c.right {
			d.right(c.x+c.w, y, 9, bold, clr, s)
		} else {
			d.text(c.x, y, 9, bold, clr, s)
		}
	}
	bar := func(x, w float64, up float64) {
		d.box(x, y-7, w, 6, paper)
		if up > 0 {
			// The bar shows 95% to 100%, where the differences are.
			f := max(0, min(1, (up-95)/5))
			d.box(x, y-7, w*f, 6, colour(up))
		}
	}

	areaCols := []col{{"Area", left, 170, false}, {"Devices", 215, 45, true}, {"Uptime", 268, 55, true}, {"", 330, 80, false}, {"Outages", 415, 45, true}, {"Time down", 468, 85, true}}
	head("By area", areaCols)
	for _, a := range r.Areas {
		need(16)
		cell(areaCols[0], a.Name, true, ink)
		cell(areaCols[1], core.Itoa(a.Devices), false, ink)
		cell(areaCols[2], PctText(a.Up), true, colour(a.Up))
		bar(areaCols[3].x, areaCols[3].w, a.Up)
		cell(areaCols[4], core.Itoa(a.Outages), false, ink)
		cell(areaCols[5], SpanText(a.DownSec), false, ink)
		y += 15
	}
	y += 14

	if len(r.Worst) > 0 {
		wc := []col{{"Device", left, 140, false}, {"Area", 188, 100, false}, {"Address", 293, 80, false}, {"Uptime", 375, 50, true}, {"Outages", 430, 40, true}, {"Longest", 475, 78, true}}
		head("Most time down", wc)
		for _, w := range r.Worst {
			need(16)
			name := w.Name
			if w.StillOut {
				name += " (still down)"
			}
			cell(wc[0], name, true, ink)
			cell(wc[1], w.Area, false, ink2)
			cell(wc[2], w.Addr, false, ink2)
			cell(wc[3], PctText(w.Up), true, colour(w.Up))
			cell(wc[4], core.Itoa(w.Outages), false, ink)
			cell(wc[5], SpanText(w.Longest), false, ink)
			y += 15
		}
		y += 14
	}

	if len(r.Notes) > 0 {
		nc := []col{{"When", left, 70, false}, {"Device", 120, 120, false}, {"Cause", 245, 85, false}, {"Note", 335, 218, false}}
		head("Notes on outages", nc)
		for _, n := range r.Notes[:min(40, len(r.Notes))] {
			need(16)
			cell(nc[0], time.Unix(n.Start, 0).Format("2 Jan 15:04"), false, ink2)
			cell(nc[1], n.Device, true, ink)
			cell(nc[2], CauseWords[n.Cause], false, ink)
			cell(nc[3], strings.ReplaceAll(n.Text, "\n", " "), false, ink)
			y += 15
		}
		y += 14
	}

	if len(r.Links) > 0 {
		lc := []col{{"Device", left, 160, false}, {"ISP link", 208, 95, false}, {"Address", 308, 95, false}, {"Answered", 408, 60, true}, {"Pings lost", 475, 78, true}}
		head("ISP links", lc)
		for _, l := range r.Links {
			need(16)
			cell(lc[0], l.Device, true, ink)
			cell(lc[1], l.Name, false, ink)
			cell(lc[2], l.Addr, false, ink2)
			cell(lc[3], PctText(l.Up), false, colour(l.Up))
			lossC := ink
			if l.Loss >= 5 {
				lossC = red
			} else if l.Loss >= 1 {
				lossC = amber
			}
			cell(lc[4], PctText(l.Loss), true, lossC)
			y += 15
		}
		y += 14
	}

	// Every device, by area.
	dc := []col{{"Device", left + 10, 180, false}, {"Address", 240, 110, false}, {"Uptime", 355, 55, true}, {"Outages", 415, 45, true}, {"Time down", 468, 85, true}}
	head("Every device", dc)
	for _, a := range r.Areas {
		need(32)
		d.text(left, y, 9.5, true, ink, a.Name)
		y += 14
		for _, w := range a.Rows {
			need(14)
			cell(dc[0], w.Name, false, ink)
			cell(dc[1], w.Addr, false, ink2)
			cell(dc[2], PctText(w.Up), false, colour(w.Up))
			cell(dc[3], core.Itoa(w.Outages), false, ink)
			cell(dc[4], SpanText(w.DownSec), false, ink)
			y += 13
		}
		y += 6
	}
	foot()
	return d.bytes("Fanar uptime report, " + Title(r))
}

func colour(up float64) rgb {
	switch {
	case up < 0:
		return ink2
	case up >= 99.9:
		return green
	case up >= 99:
		return amber
	}
	return red
}
