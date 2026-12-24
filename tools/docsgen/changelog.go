package main

import (
	"html"
	"regexp"
	"strconv"
	"strings"
)

var (
	reCode = regexp.MustCompile("`([^`]+)`")
	reBold = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	reLink = regexp.MustCompile(`\[([^\]]+)\]\((https://[^)\s]+)\)`)
	reVer  = regexp.MustCompile(`^(\d+\.\d+\.\d+)\s*(?:\(([^)]*)\))?`)
)

// Changelog turns CHANGELOG.md into the changelog page. It knows only what
// that file uses: "## version (date)" headings, paragraphs, "- " lists,
// **bold**, `code` and https links. Everything else is shown as text.
func Changelog(md string) string {
	var b strings.Builder
	b.WriteString(`<p class="lede">Newest first. This page is made from <a href="https://github.com/AhmedElbedfy/fanar/blob/main/CHANGELOG.md"><code>CHANGELOG.md</code></a> in the repository.</p>` + "\n")
	inList, inPara, first, started := false, false, true, false
	closeAll := func() {
		if inList {
			b.WriteString("</ul>\n")
			inList = false
		}
		if inPara {
			b.WriteString("</p>\n")
			inPara = false
		}
	}
	for _, line := range strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(line)
		switch {
		case !started && !strings.HasPrefix(t, "## "):
			// the file's own title and its note about itself; the page has its own
		case strings.HasPrefix(t, "## "):
			started = true
			closeAll()
			h := strings.TrimPrefix(t, "## ")
			if m := reVer.FindStringSubmatch(h); m != nil {
				id := "v" + strings.ReplaceAll(m[1], ".", "-")
				cls := "ver"
				if first {
					cls += " latest"
				}
				b.WriteString(`<h2 id="` + id + `" class="` + cls + `">` + html.EscapeString(m[1]))
				if m[2] != "" {
					b.WriteString(` <span class="date">` + html.EscapeString(m[2]) + `</span>`)
				}
				if first {
					b.WriteString(` <span class="pill">newest</span>`)
				}
				b.WriteString("</h2>\n")
				first = false // the "newest" mark goes on the first version, after any "Unreleased"
			} else {
				id := strings.Trim(regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(strings.ToLower(h), "-"), "-")
				b.WriteString(`<h2 id="` + id + `">` + inline(h) + "</h2>\n")
			}
		case strings.HasPrefix(t, "- "):
			if inPara {
				b.WriteString("</p>\n")
				inPara = false
			}
			if !inList {
				b.WriteString(`<ul class="changes">` + "\n")
				inList = true
			}
			b.WriteString("<li>" + inline(strings.TrimPrefix(t, "- ")) + "</li>\n")
		case t == "":
			closeAll()
		default:
			if inList {
				b.WriteString("</ul>\n")
				inList = false
			}
			if !inPara {
				b.WriteString("<p>")
				inPara = true
			} else {
				b.WriteString(" ")
			}
			b.WriteString(inline(t))
		}
	}
	closeAll()
	return b.String()
}

// inline escapes s and then adds code, bold and links.
func inline(s string) string {
	// Code first, so nothing inside backticks is read as bold or a link.
	var codes []string
	s = reCode.ReplaceAllStringFunc(s, func(m string) string {
		codes = append(codes, "<code>"+html.EscapeString(m[1:len(m)-1])+"</code>")
		return "\x00" + strconv.Itoa(len(codes)-1) + "\x00"
	})
	s = html.EscapeString(s)
	s = reBold.ReplaceAllString(s, "<strong>$1</strong>")
	s = reLink.ReplaceAllString(s, `<a href="$2">$1</a>`)
	for i, c := range codes {
		s = strings.Replace(s, "\x00"+strconv.Itoa(i)+"\x00", c, 1)
	}
	return s
}
