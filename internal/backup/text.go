package backup

import (
	"regexp"
	"strings"
)

// ---------- Masking secrets ----------

// Lines that hold a secret: FortiGate "set password ENC ...", "set psksecret
// ENC ...", Cisco "username x secret 9 ...", "snmp-server community ...",
// "key 7 ...". The secret part becomes •••.
var (
	encRe     = regexp.MustCompile(`\bENC\s+\S+`)
	fortiSet  = regexp.MustCompile(`(?i)^(\s*set\s+(?:[a-z0-9]+-)*(password|passwd|pwd|secret|psksecret|passphrase|psk|key|token|private-key)\s+)(.+)$`)
	fortiName = regexp.MustCompile(`(?i)^(\s*set\s+name\s+)(.+)$`)
	ciscoWord = regexp.MustCompile(`(?i)\b(secret|password|key-string|pre-shared-key|community|key)(\s+(?:\d{1,2}|address\s+\S+|hostname\s+\S+))?\s+(\S+)`)
)

// Mask hides secrets in a configuration, line by line. A FortiGate's SNMP
// community is its "set name" inside "config system snmp community", so the
// block each line is in is followed too.
func Mask(text string) string {
	lines := strings.Split(text, "\n")
	var blocks []string
	for i, l := range lines {
		t := strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(t, "config "):
			blocks = append(blocks, t)
		case t == "end" && len(blocks) > 0:
			blocks = blocks[:len(blocks)-1]
		}
		if len(blocks) > 0 && strings.HasPrefix(blocks[len(blocks)-1], "config system snmp community") {
			if m := fortiName.FindStringSubmatchIndex(l); m != nil {
				lines[i] = l[:m[4]] + "•••"
				continue
			}
		}
		lines[i] = maskLine(l)
	}
	return strings.Join(lines, "\n")
}

func maskLine(l string) string {
	t := strings.TrimSpace(l)
	if strings.HasPrefix(t, "#") || strings.HasPrefix(t, "!") || strings.HasPrefix(t, "description") || strings.HasPrefix(t, "set comments") || strings.HasPrefix(t, "set alias") || strings.HasPrefix(t, "set description") {
		return l
	}
	if m := fortiSet.FindStringSubmatchIndex(l); m != nil {
		return l[:m[6]] + "•••"
	}
	l = encRe.ReplaceAllString(l, "ENC •••")
	if strings.HasPrefix(t, "set ") || strings.HasPrefix(t, "config ") || strings.HasPrefix(t, "edit ") {
		return l
	}
	return ciscoWord.ReplaceAllStringFunc(l, func(s string) string {
		m := ciscoWord.FindStringSubmatch(s)
		return m[1] + m[2] + " •••"
	})
}

// normal is what two versions are compared by: secrets masked (a FortiGate
// writes ENC values with a new random part every time) and the lines that
// change on every read dropped.
func normal(text string) string {
	var b strings.Builder
	for _, l := range strings.Split(Mask(text), "\n") {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "#conf_file_ver=") || strings.HasPrefix(t, "! Last configuration change") || strings.HasPrefix(t, "! NVRAM config last updated") || strings.HasPrefix(t, "ntp clock-period") || strings.HasPrefix(t, "Building configuration") || strings.HasPrefix(t, "Current configuration") {
			continue
		}
		b.WriteString(strings.TrimRight(l, " \t"))
		b.WriteByte('\n')
	}
	return b.String()
}

// ---------- Cleaning what the device printed ----------

var (
	ansiRe = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]|\x1b[()][A-Z0-9]`)
	moreRe = regexp.MustCompile(`(?m) ?--More-- ?(\x08+ *\x08*|\r *\r)?`)
)

// tidy removes terminal codes, pager prompts and backspaces.
func tidy(out string) string {
	out = ansiRe.ReplaceAllString(out, "")
	out = moreRe.ReplaceAllString(out, "")
	out = strings.ReplaceAll(out, "\r\n", "\n")
	var b strings.Builder
	for _, l := range strings.Split(out, "\n") {
		if i := strings.LastIndex(l, "\r"); i >= 0 { // a line drawn over itself: keep the last
			l = l[i+1:]
		}
		for strings.Contains(l, "\x08") {
			i := strings.Index(l, "\x08")
			if i == 0 {
				l = l[1:]
			} else {
				l = l[:i-1] + l[i+1:]
			}
		}
		b.WriteString(l)
		b.WriteByte('\n')
	}
	return b.String()
}

// extract keeps the configuration out of what the session printed: from its
// first line to its last "end". It returns "" when there is none, as when the
// login may not read it.
func extract(kind, out string) string {
	lines := strings.Split(tidy(out), "\n")
	start, end := -1, -1
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if start < 0 {
			switch kind {
			case Forti:
				if strings.HasPrefix(t, "#config-version=") || (strings.HasPrefix(t, "config ") && !strings.Contains(l, "#")) {
					start = i
				}
			case Cisco:
				if strings.HasPrefix(t, "Current configuration") || strings.HasPrefix(t, "Building configuration") || strings.HasPrefix(t, "version ") {
					start = i
				}
			}
			continue
		}
		if t == "end" && (kind == Cisco || !strings.HasPrefix(l, " ")) {
			end = i
		}
	}
	if start < 0 || end < start {
		return ""
	}
	return strings.Join(lines[start:end+1], "\n") + "\n"
}

// ---------- Comparing two versions ----------

// Line is one line of a comparison: ' ' the same, '+' added, '-' removed.
type Line struct {
	Op   string `json:"op"`
	Text string `json:"text"`
	A    int    `json:"a,omitempty"` // line number in the older version
	B    int    `json:"b,omitempty"`
}

// Diff compares two texts line by line and keeps three lines around each
// change. Very long files fall back to a simpler compare that is still right,
// only less tidy.
func Diff(a, b string) []Line {
	x, y := strings.Split(strings.TrimRight(a, "\n"), "\n"), strings.Split(strings.TrimRight(b, "\n"), "\n")
	// Same start and end are cut first, so the table below stays small.
	pre := 0
	for pre < len(x) && pre < len(y) && x[pre] == y[pre] {
		pre++
	}
	suf := 0
	for suf < len(x)-pre && suf < len(y)-pre && x[len(x)-1-suf] == y[len(y)-1-suf] {
		suf++
	}
	mx, my := x[pre:len(x)-suf], y[pre:len(y)-suf]
	var ops []Line
	for i := 0; i < pre; i++ {
		ops = append(ops, Line{Op: " ", Text: x[i], A: i + 1, B: i + 1})
	}
	if len(mx)*len(my) <= 4_000_000 {
		ops = append(ops, lcs(mx, my, pre)...)
	} else {
		for i, l := range mx {
			ops = append(ops, Line{Op: "-", Text: l, A: pre + i + 1})
		}
		for i, l := range my {
			ops = append(ops, Line{Op: "+", Text: l, B: pre + i + 1})
		}
	}
	for i := 0; i < suf; i++ {
		ops = append(ops, Line{Op: " ", Text: x[len(x)-suf+i], A: len(x) - suf + i + 1, B: len(y) - suf + i + 1})
	}
	return context(ops, 3)
}

func lcs(x, y []string, off int) []Line {
	n, m := len(x), len(y)
	t := make([][]int32, n+1)
	for i := range t {
		t[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if x[i] == y[j] {
				t[i][j] = t[i+1][j+1] + 1
			} else {
				t[i][j] = max(t[i+1][j], t[i][j+1])
			}
		}
	}
	var out []Line
	i, j := 0, 0
	for i < n || j < m {
		switch {
		case i < n && j < m && x[i] == y[j]:
			out = append(out, Line{Op: " ", Text: x[i], A: off + i + 1, B: off + j + 1})
			i, j = i+1, j+1
		case i < n && (j == m || t[i+1][j] >= t[i][j+1]): // removed lines first, then added
			out = append(out, Line{Op: "-", Text: x[i], A: off + i + 1})
			i++
		default:
			out = append(out, Line{Op: "+", Text: y[j], B: off + j + 1})
			j++
		}
	}
	return out
}

// context keeps n unchanged lines around each change and marks each gap with
// a line whose Op is "…".
func context(ops []Line, n int) []Line {
	keep := make([]bool, len(ops))
	for i, o := range ops {
		if o.Op != " " {
			for k := max(0, i-n); k <= min(len(ops)-1, i+n); k++ {
				keep[k] = true
			}
		}
	}
	var out []Line
	gap := false
	for i, o := range ops {
		if !keep[i] {
			gap = true
			continue
		}
		if gap && len(out) > 0 {
			out = append(out, Line{Op: "…"})
		}
		gap = false
		out = append(out, o)
	}
	return out
}

// Count gives how many lines were added and removed.
func Count(d []Line) (add, del int) {
	for _, l := range d {
		switch l.Op {
		case "+":
			add++
		case "-":
			del++
		}
	}
	return
}
