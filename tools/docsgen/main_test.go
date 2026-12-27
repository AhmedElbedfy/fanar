package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const root = "../.."

// The whole site builds: every page is listed, every heading has an id and
// every link between pages goes somewhere.
func TestBuild(t *testing.T) {
	files, err := Build(root)
	if err != nil {
		t.Fatal(err)
	}
	var groups []Group
	b, err := os.ReadFile(filepath.Join(root, srcDir, "nav.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &groups); err != nil {
		t.Fatal(err)
	}
	for _, g := range groups {
		for _, p := range g.Pages {
			page, ok := files[p.Slug+".html"]
			if !ok {
				t.Errorf("%s.html was not made", p.Slug)
				continue
			}
			s := string(page)
			for _, want := range []string{`<link rel="icon" type="image/svg+xml" href="assets/icon.svg">`, `http-equiv="Content-Security-Policy"`, "@VERSION@"} {
				if want == "@VERSION@" {
					if strings.Contains(s, want) {
						t.Errorf("%s.html still has @VERSION@ in it", p.Slug)
					}
				} else if !strings.Contains(s, want) {
					t.Errorf("%s.html has no %s", p.Slug, want)
				}
			}
			if strings.Contains(s, ` style="`) || strings.Contains(s, "<script>") || strings.Contains(s, " onclick=") {
				t.Errorf("%s.html has an inline style or script, which the page's CSP blocks", p.Slug)
			}
			if strings.Contains(s, `<i data-icon=`) {
				t.Errorf("%s.html has an icon that was not expanded", p.Slug)
			}
		}
	}
	idx := string(files["assets/search-index.js"])
	if !strings.Contains(idx, `"p":"server"`) || !strings.Contains(idx, "Firewall") {
		t.Error("the search index is missing pages")
	}
	if strings.Contains(idx, "<svg") {
		t.Error("the search index holds SVG")
	}
}

// docs/ in the repository is what docs-src/ makes. CI also runs
// "go run ./tools/docsgen -check", which says the same with a fix.
func TestUpToDate(t *testing.T) {
	files, err := Build(root)
	if err != nil {
		t.Fatal(err)
	}
	if bad := Compare(root, files); len(bad) > 0 {
		t.Fatalf("docs/ is out of date; run go run ./tools/docsgen\n%s", strings.Join(bad, "\n"))
	}
}

func TestHeadingNeedsID(t *testing.T) {
	if _, err := headings(`<h2>No id</h2>`); err == nil {
		t.Error("a heading without an id was accepted")
	}
	hs, err := headings(`<h2 id="a">One <code>x</code></h2><p>t</p><h3 id="b">Two</h3>`)
	if err != nil || len(hs) != 2 || hs[0].Text != "One x" || hs[1].Level != 3 {
		t.Errorf("headings = %+v, %v", hs, err)
	}
}

func TestLinks(t *testing.T) {
	ids := map[string]map[string]bool{"a": {"x": true}, "b": {}}
	for _, ok := range []string{`<a href="a.html">`, `<a href="a.html#x">`, `<a href="#x">`, `<a href="https://go.dev/">`, `<img src="preview.png">`} {
		if err := checkLinks(root, "a", ok, ids); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{`<a href="c.html">`, `<a href="a.html#y">`, `<a href="#y">`, `<a href="http://example.com/">`, `<a href="../README.md">`, `<a href="nothing.png">`, `<a href="">`} {
		if err := checkLinks(root, "a", bad, ids); err == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
}

func TestIcons(t *testing.T) {
	icons := map[string]string{"map": `<path d="M0 0"/>`}
	got, err := expandIcons(`<i data-icon="map"></i>`, icons)
	if err != nil || !strings.Contains(got, `<svg class="ic" viewBox="0 0 24 24" aria-hidden="true"><path d="M0 0"/></svg>`) {
		t.Errorf("got %q, %v", got, err)
	}
	if _, err := expandIcons(`<i data-icon="nope"></i>`, icons); err == nil {
		t.Error("an unknown icon was accepted")
	}
}

func TestChangelogUnreleased(t *testing.T) {
	got := Changelog("# Changelog\n\n## Unreleased\n\n- Docs\n\n## 1.2.0 (2026-12-18)\n\n- Two\n")
	if !strings.Contains(got, `<h2 id="unreleased">Unreleased</h2>`) {
		t.Errorf("no Unreleased heading:\n%s", got)
	}
	if !strings.Contains(got, `<h2 id="v1-2-0" class="ver latest">1.2.0 <span class="date">2026-12-18</span> <span class="pill">newest</span></h2>`) {
		t.Errorf("the first version should be marked newest:\n%s", got)
	}
}

func TestChangelog(t *testing.T) {
	md := "# Changelog\n\nOne entry.\n\n## 1.2.0 (2026-12-18)\n\nIntro <b>line</b>.\n\n- **Bold** and `a <tag> **not bold**` and [link](https://go.dev/x)\n- Two\n\n## 1.1.0\n\n- Old\n"
	got := Changelog(md)
	for _, want := range []string{
		`<h2 id="v1-2-0" class="ver latest">1.2.0 <span class="date">2026-12-18</span> <span class="pill">newest</span></h2>`,
		`<p>Intro &lt;b&gt;line&lt;/b&gt;.</p>`,
		`<li><strong>Bold</strong> and <code>a &lt;tag&gt; **not bold**</code> and <a href="https://go.dev/x">link</a></li>`,
		`<h2 id="v1-1-0" class="ver">1.1.0</h2>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in\n%s", want, got)
		}
	}
	if strings.Contains(got, "# Changelog") || strings.Contains(got, "One entry.") {
		t.Error("the file's own title or note was kept")
	}
}

func TestPlain(t *testing.T) {
	if got := plain(`Run <code>a</code>. Then <svg><text>x</text></svg>(<b>b</b> ) &amp; c`); got != "Run a. Then (b) & c" {
		t.Errorf("plain = %q", got)
	}
}

// llms.txt lists every page of the side bar, with its full address.
func TestLlmsTxt(t *testing.T) {
	files, err := Build(root)
	if err != nil {
		t.Fatal(err)
	}
	llms := string(files["llms.txt"])
	if !strings.HasPrefix(llms, "# Fanar\n\n> ") {
		t.Fatalf("llms.txt should start with a title and a summary, got %q", llms[:min(len(llms), 40)])
	}
	var groups []Group
	b, err := os.ReadFile(filepath.Join(root, srcDir, "nav.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &groups); err != nil {
		t.Fatal(err)
	}
	for _, g := range groups {
		if !strings.Contains(llms, "\n## "+g.Name+"\n") {
			t.Errorf("llms.txt has no section for %q", g.Name)
		}
		for _, p := range g.Pages {
			if !strings.Contains(llms, "]("+siteURL+p.Slug+".html)") {
				t.Errorf("llms.txt does not link %s.html", p.Slug)
			}
		}
	}
}

// Every page tells search engines and link previews its own address and
// picture, and the site has a sitemap, robots.txt and a 404 page that works
// at any depth.
func TestSharing(t *testing.T) {
	files, err := Build(root)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"index.html":   `<link rel="canonical" href="https://ahmedelbedfy.github.io/fanar/">`,
		"install.html": `<link rel="canonical" href="https://ahmedelbedfy.github.io/fanar/install.html">`,
	} {
		s := string(files[name])
		for _, w := range []string{want, `property="og:image" content="https://ahmedelbedfy.github.io/fanar/assets/social-preview.png"`, `name="twitter:card" content="summary_large_image"`, `property="og:description"`} {
			if !strings.Contains(s, w) {
				t.Errorf("%s has no %s", name, w)
			}
		}
	}
	if len(files["assets/social-preview.png"]) == 0 {
		t.Error("the preview picture was not copied")
	}
	sm := string(files["sitemap.xml"])
	if !strings.Contains(sm, "<loc>https://ahmedelbedfy.github.io/fanar/</loc>") || !strings.Contains(sm, "<loc>https://ahmedelbedfy.github.io/fanar/docker.html</loc>") || strings.Contains(sm, "index.html") {
		t.Errorf("sitemap.xml is wrong:\n%s", sm)
	}
	if !strings.Contains(string(files["robots.txt"]), "Sitemap: https://ahmedelbedfy.github.io/fanar/sitemap.xml") {
		t.Error("robots.txt doesn't name the sitemap")
	}
	nf := string(files["404.html"])
	for _, w := range []string{`href="/fanar/assets/docs.css"`, `name="robots" content="noindex"`, `script-src 'none'`} {
		if !strings.Contains(nf, w) {
			t.Errorf("404.html has no %s", w)
		}
	}
	if strings.Contains(nf, `href="assets/`) || strings.Contains(nf, "<script") {
		t.Error("404.html uses a relative address or a script")
	}
}
