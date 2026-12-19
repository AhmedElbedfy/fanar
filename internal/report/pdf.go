package report

import (
	"bytes"
	"fmt"
	"strings"
)

// A small PDF writer: A4 pages, Helvetica and Helvetica-Bold, text, lines
// and filled boxes. Enough for a report, with no outside library.
//
// The two standard fonts only have Western European letters (WinAnsi), so
// other letters, such as Arabic names, are written as "?". The window shows
// them as they are.

const (
	pageW = 595.0
	pageH = 842.0
)

type pdfDoc struct {
	pages []*bytes.Buffer
	cur   *bytes.Buffer
}

func newPDF() *pdfDoc { d := &pdfDoc{}; d.addPage(); return d }

func (d *pdfDoc) addPage() {
	d.cur = &bytes.Buffer{}
	d.pages = append(d.pages, d.cur)
}

// rgb is a colour as three numbers from 0 to 1.
type rgb [3]float64

var (
	ink   = rgb{0.08, 0.19, 0.29}
	ink2  = rgb{0.29, 0.39, 0.47}
	line  = rgb{0.79, 0.84, 0.87}
	paper = rgb{0.92, 0.95, 0.96}
	green = rgb{0.09, 0.51, 0.29}
	amber = rgb{0.78, 0.49, 0.0}
	red   = rgb{0.81, 0.13, 0.09}
)

// text writes s at x, y (from the top), in size pt. bold picks the font.
func (d *pdfDoc) text(x, y, size float64, bold bool, c rgb, s string) {
	f := "F1"
	if bold {
		f = "F2"
	}
	fmt.Fprintf(d.cur, "BT /%s %.1f Tf %.3f %.3f %.3f rg %.2f %.2f Td (%s) Tj ET\n", f, size, c[0], c[1], c[2], x, pageH-y, esc(s))
}

// right writes s so that it ends at x.
func (d *pdfDoc) right(x, y, size float64, bold bool, c rgb, s string) {
	d.text(x-width(s, size, bold), y, size, bold, c, s)
}

func (d *pdfDoc) box(x, y, w, h float64, c rgb) {
	fmt.Fprintf(d.cur, "%.3f %.3f %.3f rg %.2f %.2f %.2f %.2f re f\n", c[0], c[1], c[2], x, pageH-y-h, w, h)
}

func (d *pdfDoc) hline(x1, x2, y float64, c rgb) {
	fmt.Fprintf(d.cur, "%.3f %.3f %.3f RG 0.6 w %.2f %.2f m %.2f %.2f l S\n", c[0], c[1], c[2], x1, pageH-y, x2, pageH-y)
}

// win1252 holds the letters above 127 that WinAnsi has, as their codes.
var win1252 = map[rune]byte{'€': 0x80, '‚': 0x82, 'ƒ': 0x83, '„': 0x84, '…': 0x85, '†': 0x86, '‡': 0x87, 'ˆ': 0x88, '‰': 0x89, 'Š': 0x8a, '‹': 0x8b, 'Œ': 0x8c, 'Ž': 0x8e,
	'‘': 0x91, '’': 0x92, '“': 0x93, '”': 0x94, '•': 0x95, '–': 0x96, '—': 0x97, '˜': 0x98, '™': 0x99, 'š': 0x9a, '›': 0x9b, 'œ': 0x9c, 'ž': 0x9e, 'Ÿ': 0x9f}

// esc turns s into WinAnsi bytes inside a PDF string.
func esc(s string) string {
	var b strings.Builder
	for _, r := range s {
		var c byte
		switch {
		case r == '(' || r == ')' || r == '\\':
			b.WriteByte('\\')
			c = byte(r)
		case r >= 32 && r < 127:
			c = byte(r)
		case r >= 0xa0 && r <= 0xff:
			c = byte(r)
		case win1252[r] != 0:
			c = win1252[r]
		case r == '\t' || r == '\n' || r == '\r':
			c = ' '
		default:
			c = '?'
		}
		if c >= 128 || c < 32 {
			fmt.Fprintf(&b, "\\%03o", c)
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
}

// width is roughly how wide s is in Helvetica, from average letter widths.
func width(s string, size float64, bold bool) float64 {
	w := 0.0
	for _, r := range s {
		switch {
		case strings.ContainsRune("il.,:;|!'`", r):
			w += 0.25
		case strings.ContainsRune("fjrt()[] ", r):
			w += 0.32
		case r >= '0' && r <= '9':
			w += 0.556
		case r == '%':
			w += 0.89
		case strings.ContainsRune("mwMW", r):
			w += 0.85
		case r >= 'A' && r <= 'Z':
			w += 0.68
		default:
			w += 0.53
		}
	}
	if bold {
		w *= 1.06
	}
	return w * size
}

// fit cuts s so it is no wider than w.
func fit(s string, w, size float64, bold bool) string {
	if width(s, size, bold) <= w {
		return s
	}
	r := []rune(s)
	for len(r) > 1 && width(string(r)+"…", size, bold) > w {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}

// bytes writes the whole file.
func (d *pdfDoc) bytes(title string) []byte {
	var b bytes.Buffer
	off := []int{}
	obj := func(s string) {
		off = append(off, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", len(off), s)
	}
	b.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	n := len(d.pages)
	// 1 catalog, 2 pages, 3 and 4 fonts, 5 info, then a page and its content each.
	obj("<< /Type /Catalog /Pages 2 0 R >>")
	kids := []string{}
	for i := range n {
		kids = append(kids, fmt.Sprintf("%d 0 R", 6+2*i))
	}
	obj(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), n))
	obj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")
	obj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>")
	obj(fmt.Sprintf("<< /Title (%s) /Producer (Fanar) >>", esc(title)))
	for i, p := range d.pages {
		obj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.0f %.0f] /Resources << /Font << /F1 3 0 R /F2 4 0 R >> >> /Contents %d 0 R >>", pageW, pageH, 7+2*i))
		obj(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", p.Len(), p.String()))
	}
	x := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(off)+1)
	for _, o := range off {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R /Info 5 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(off)+1, x)
	return b.Bytes()
}
