// Command docsgen builds the documentation site in docs/ from docs-src/.
//
//	go run ./tools/docsgen          write docs/
//	go run ./tools/docsgen -check   fail if docs/ is not what docs-src/ makes
//
// The pages are written by hand in docs-src/pages as HTML fragments. This
// program only wraps them in docs-src/layout.html, builds the side bar, the
// "On this page" list, the search index and the changelog page (from
// CHANGELOG.md), copies the fonts from ui/fonts, puts the version from
// internal/core in, and checks every link between the pages. GitHub Pages
// serves docs/ as it is: there is no build on GitHub.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"html"
	"html/template"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"fanar/internal/core"
)

// Page is one page of the site, as listed in docs-src/nav.json.
type Page struct {
	Slug  string `json:"slug"`  // file name without .html
	Title string `json:"title"` // shown in the side bar and the tab
	Desc  string `json:"desc"`  // one line under the title, and for search
	Group string `json:"-"`
}

// Group is a heading in the side bar.
type Group struct {
	Name  string `json:"name"`
	Pages []Page `json:"pages"`
}

// Heading is an h2 or h3 on a page, for "On this page" and search.
type Heading struct {
	Level int
	ID    string
	Text  string
}

// Entry is one row of the search index: one section of one page.
type Entry struct {
	Page    string `json:"p"` // slug
	Title   string `json:"t"` // page title
	Section string `json:"s"` // section heading, empty for the top of a page
	Anchor  string `json:"a"` // id of the section, empty for the top
	Text    string `json:"x"` // plain text of the section, shortened
}

// view is what layout.html gets.
type view struct {
	Page    Page
	Version string
	Content template.HTML
	Groups  []navGroup
	TOC     []Heading
	Prev    *Page
	Next    *Page
	Source  string
	// URL is the page's own address on the site, for the canonical link and
	// the preview tags that LinkedIn, X and chat apps read.
	URL string
	// Image is the 1280x640 picture those apps show beside a shared link.
	Image string
}

type navGroup struct {
	Name  string
	Pages []navPage
}

type navPage struct {
	Page
	Current bool
}

const (
	srcDir   = "docs-src"
	outDir   = "docs"
	repoURL  = "https://github.com/AhmedElbedfy/fanar"
	siteURL  = "https://ahmedelbedfy.github.io/fanar/"
	sitePath = "/fanar/" // where GitHub Pages serves the site, for 404.html
	image    = "assets/social-preview.png"
	maxEntry = 700 // characters of text kept per search entry
)

func main() {
	check := flag.Bool("check", false, "only check that docs/ is up to date")
	root := flag.String("root", ".", "the repository folder")
	flag.Parse()
	files, err := Build(*root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "docsgen:", err)
		os.Exit(1)
	}
	if *check {
		if bad := Compare(*root, files); len(bad) > 0 {
			fmt.Fprintln(os.Stderr, "docs/ is not up to date with docs-src/. Run: go run ./tools/docsgen")
			for _, b := range bad {
				fmt.Fprintln(os.Stderr, "  "+b)
			}
			os.Exit(1)
		}
		fmt.Println("docs/ is up to date.")
		return
	}
	for _, name := range sortedKeys(files) {
		p := filepath.Join(*root, outDir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			fmt.Fprintln(os.Stderr, "docsgen:", err)
			os.Exit(1)
		}
		if err := os.WriteFile(p, files[name], 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "docsgen:", err)
			os.Exit(1)
		}
	}
	fmt.Printf("Wrote %d files to %s/.\n", len(files), outDir)
}

// Build makes every file docsgen owns in docs/, keyed by its path inside
// docs/ with forward slashes.
func Build(root string) (map[string][]byte, error) {
	src := filepath.Join(root, srcDir)
	var groups []Group
	b, err := os.ReadFile(filepath.Join(src, "nav.json"))
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &groups); err != nil {
		return nil, fmt.Errorf("nav.json: %w", err)
	}
	var pages []Page
	seen := map[string]bool{}
	for _, g := range groups {
		for _, p := range g.Pages {
			if !regexp.MustCompile(`^[a-z0-9-]+$`).MatchString(p.Slug) {
				return nil, fmt.Errorf("nav.json: %q is not a plain slug", p.Slug)
			}
			if seen[p.Slug] {
				return nil, fmt.Errorf("nav.json: %q is listed twice", p.Slug)
			}
			seen[p.Slug] = true
			p.Group = g.Name
			pages = append(pages, p)
		}
	}
	if len(pages) == 0 || pages[0].Slug != "index" {
		return nil, errors.New("nav.json: the first page must be index")
	}

	lay, err := os.ReadFile(filepath.Join(src, "layout.html"))
	if err != nil {
		return nil, err
	}
	tpl, err := template.New("layout").Parse(string(lay))
	if err != nil {
		return nil, fmt.Errorf("layout.html: %w", err)
	}

	var icons map[string]string
	if b, err = os.ReadFile(filepath.Join(src, "icons.json")); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &icons); err != nil {
		return nil, fmt.Errorf("icons.json: %w", err)
	}

	// Read every page first, so links between them can be checked.
	bodies := map[string]string{}
	ids := map[string]map[string]bool{}
	heads := map[string][]Heading{}
	for _, p := range pages {
		body, err := pageBody(root, p)
		if err != nil {
			return nil, err
		}
		body = strings.ReplaceAll(body, "@VERSION@", core.Version)
		if body, err = expandIcons(body, icons); err != nil {
			return nil, fmt.Errorf("%s: %w", p.Slug, err)
		}
		hs, err := headings(body)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", p.Slug, err)
		}
		bodies[p.Slug], heads[p.Slug] = body, hs
		ids[p.Slug] = map[string]bool{}
		for _, m := range reID.FindAllStringSubmatch(body, -1) {
			if ids[p.Slug][m[1]] {
				return nil, fmt.Errorf("%s: id %q is used twice", p.Slug, m[1])
			}
			ids[p.Slug][m[1]] = true
		}
	}

	out := map[string][]byte{}
	var index []Entry
	for i, p := range pages {
		if err := checkLinks(root, p.Slug, bodies[p.Slug], ids); err != nil {
			return nil, err
		}
		v := view{Page: p, Version: core.Version, Content: template.HTML(bodies[p.Slug]), TOC: heads[p.Slug],
			Source: repoURL + "/blob/main/" + srcDir + "/pages/" + p.Slug + ".html",
			URL:    pageURL(p.Slug), Image: siteURL + image}
		if p.Slug == "changelog" {
			v.Source = repoURL + "/blob/main/CHANGELOG.md"
		}
		if i > 0 {
			v.Prev = &pages[i-1]
		}
		if i < len(pages)-1 {
			v.Next = &pages[i+1]
		}
		for _, g := range groups {
			ng := navGroup{Name: g.Name}
			for _, q := range g.Pages {
				ng.Pages = append(ng.Pages, navPage{Page: q, Current: q.Slug == p.Slug})
			}
			v.Groups = append(v.Groups, ng)
		}
		var buf bytes.Buffer
		if err := tpl.Execute(&buf, v); err != nil {
			return nil, fmt.Errorf("%s: %w", p.Slug, err)
		}
		out[p.Slug+".html"] = buf.Bytes()
		index = append(index, entries(p, bodies[p.Slug])...)
	}

	js, err := json.Marshal(index)
	if err != nil {
		return nil, err
	}
	out["assets/search-index.js"] = []byte("// Made by tools/docsgen. Do not edit.\nwindow.FANAR_DOCS_INDEX = " + string(js) + ";\n")
	out[".nojekyll"] = []byte{}
	out["llms.txt"] = llmsTxt(groups)
	out["sitemap.xml"] = sitemap(pages)
	out["robots.txt"] = []byte("User-agent: *\nAllow: /\n\nSitemap: " + siteURL + "sitemap.xml\n")
	out["404.html"] = notFound()

	if err := copyDir(filepath.Join(src, "assets"), "assets", out); err != nil {
		return nil, err
	}
	if err := copyDir(filepath.Join(root, "ui", "fonts"), "assets/fonts", out); err != nil {
		return nil, err
	}
	// The app's own icon for the top bar, so the docs look like Fanar. The
	// docs have their own favicon (assets/icon.svg), so the two tabs differ.
	icon, err := os.ReadFile(filepath.Join(root, "ui", "icon.svg"))
	if err != nil {
		return nil, err
	}
	out["assets/app-icon.svg"] = icon
	if out[image] == nil {
		return nil, fmt.Errorf("docs-src/%s is missing: it is the picture shown beside shared links", image)
	}
	return out, nil
}

// pageURL is a page's address on the site. The overview is the site's root,
// so search engines and shared links use one address for it.
func pageURL(slug string) string {
	if slug == "index" {
		return siteURL
	}
	return siteURL + slug + ".html"
}

// sitemap lists every page for search engines, in side-bar order. It has no
// dates, so the file only changes when pages are added or removed.
func sitemap(pages []Page) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")
	for _, p := range pages {
		b.WriteString("  <url><loc>" + html.EscapeString(pageURL(p.Slug)) + "</loc></url>\n")
	}
	b.WriteString("</urlset>\n")
	return []byte(b.String())
}

// notFound is the page GitHub Pages shows for an address that doesn't exist.
// It can be served at any depth, so it uses addresses from the site's root
// instead of relative ones, and it loads no script: it only points back to
// the docs. Search engines are told not to index it.
func notFound() []byte {
	a := sitePath + "assets/"
	return []byte(`<!doctype html>
<html lang="en" data-theme="day">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'self'; img-src 'self'; style-src 'self'; script-src 'none'; font-src 'self'; connect-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none'">
<meta name="referrer" content="strict-origin">
<meta name="robots" content="noindex">
<title>Page not found · Fanar docs</title>
<meta name="color-scheme" content="light dark">
<link rel="icon" type="image/svg+xml" href="` + a + `icon.svg">
<link rel="stylesheet" href="` + a + `docs.css">
</head>
<body class="p-404">
<main class="nf" id="text">
  <a class="brand" href="` + sitePath + `"><img src="` + a + `app-icon.svg" alt="" width="30" height="30"><b>Fanar</b><span class="tag">Docs</span></a>
  <h1>This page isn't here</h1>
  <p>The address may be mistyped, or the page has moved. These are the usual places to go next:</p>
  <ul>
    <li><a href="` + sitePath + `">Overview</a></li>
    <li><a href="` + sitePath + `install.html">Install and update</a></li>
    <li><a href="` + sitePath + `troubleshooting.html">Troubleshooting</a></li>
    <li><a href="` + repoURL + `">Fanar on GitHub</a></li>
  </ul>
</main>
</body>
</html>
`)
}

// llmsTxt is a short Markdown map of the docs for AI tools, made from
// nav.json so it always lists the same pages as the side bar. The format
// follows https://llmstxt.org/: a title, a one-line summary, then one list of
// links per side-bar group.
func llmsTxt(groups []Group) []byte {
	var b strings.Builder
	b.WriteString("# Fanar\n\n")
	b.WriteString("> " + groups[0].Pages[0].Desc + "\n\n")
	b.WriteString("This is the documentation for Fanar " + core.Version + ". Fanar runs in PC mode (one person, this PC only) or server mode (a team, over HTTPS on the office network, with accounts). Source code: " + repoURL + "\n")
	for _, g := range groups {
		b.WriteString("\n## " + g.Name + "\n\n")
		for _, p := range g.Pages {
			b.WriteString("- [" + p.Title + "](" + siteURL + p.Slug + ".html): " + p.Desc + "\n")
		}
	}
	return []byte(b.String())
}

// pageBody reads a page's HTML fragment. The changelog page is made from
// CHANGELOG.md instead.
func pageBody(root string, p Page) (string, error) {
	if p.Slug == "changelog" {
		b, err := os.ReadFile(filepath.Join(root, "CHANGELOG.md"))
		if err != nil {
			return "", err
		}
		return Changelog(string(b)), nil
	}
	b, err := os.ReadFile(filepath.Join(root, srcDir, "pages", p.Slug+".html"))
	if err != nil {
		return "", err
	}
	return string(b), nil
}

var (
	reHeading = regexp.MustCompile(`(?s)<h([23])([^>]*)>(.*?)</h[23]>`)
	reID      = regexp.MustCompile(`\sid="([^"]+)"`)
	reTag     = regexp.MustCompile(`(?s)<[^>]*>`)
	reSpace   = regexp.MustCompile(`\s+`)
	reHref    = regexp.MustCompile(`\s(?:href|src)="([^"]*)"`)
	reHidden  = regexp.MustCompile(`(?s)<(svg|script|style)\b.*?</(svg|script|style)>`)
	rePunct   = regexp.MustCompile(` ([.,;:!?)])`)
)

var reIcon = regexp.MustCompile(`<i data-icon="([a-z0-9-]+)"></i>`)

// expandIcons turns <i data-icon="name"></i> into the icon's SVG from
// docs-src/icons.json, so pages stay short and every icon looks the same.
func expandIcons(body string, icons map[string]string) (string, error) {
	var missing string
	body = reIcon.ReplaceAllStringFunc(body, func(m string) string {
		name := reIcon.FindStringSubmatch(m)[1]
		paths, ok := icons[name]
		if !ok {
			missing = name
			return m
		}
		return `<svg class="ic" viewBox="0 0 24 24" aria-hidden="true">` + paths + `</svg>`
	})
	if missing != "" {
		return "", fmt.Errorf("no icon %q in icons.json", missing)
	}
	return body, nil
}

// headings lists the h2 and h3 of a page. Each must have an id, so it can be
// linked to and found by search.
func headings(body string) ([]Heading, error) {
	var hs []Heading
	for _, m := range reHeading.FindAllStringSubmatch(body, -1) {
		id := reID.FindStringSubmatch(m[2])
		if id == nil {
			return nil, fmt.Errorf("heading %q has no id", plain(m[3]))
		}
		hs = append(hs, Heading{Level: int(m[1][0] - '0'), ID: id[1], Text: plain(m[3])})
	}
	return hs, nil
}

// plain turns HTML into one line of text.
func plain(s string) string {
	s = reHidden.ReplaceAllString(s, " ")
	s = reTag.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	s = reSpace.ReplaceAllString(s, " ")
	s = rePunct.ReplaceAllString(s, "$1") // tags left a space before a full stop or comma
	return strings.TrimSpace(strings.ReplaceAll(s, "( ", "("))
}

// entries splits a page at its h2 headings for the search index.
func entries(p Page, body string) []Entry {
	locs := reHeading.FindAllStringSubmatchIndex(body, -1)
	var es []Entry
	add := func(section, anchor, text string) {
		text = plain(text)
		if len(text) > maxEntry {
			cut := strings.LastIndex(text[:maxEntry], " ")
			if cut < 0 {
				cut = maxEntry
			}
			text = text[:cut] + " …"
		}
		es = append(es, Entry{Page: p.Slug, Title: p.Title, Section: section, Anchor: anchor, Text: text})
	}
	start, section, anchor := 0, "", ""
	first := true
	for _, l := range locs {
		if body[l[2]:l[3]] != "2" {
			continue
		}
		text := body[start:l[0]]
		if first {
			text = p.Desc + " " + text
			first = false
		}
		add(section, anchor, text)
		id := reID.FindStringSubmatch(body[l[4]:l[5]])
		section, anchor, start = plain(body[l[6]:l[7]]), id[1], l[1]
	}
	text := body[start:]
	if first {
		text = p.Desc + " " + text
	}
	add(section, anchor, text)
	return es
}

// checkLinks makes sure every link to another page, an anchor or a file in
// docs/ goes somewhere.
func checkLinks(root, slug, body string, ids map[string]map[string]bool) error {
	for _, m := range reHref.FindAllStringSubmatch(body, -1) {
		u := html.UnescapeString(m[1])
		switch {
		case u == "":
			return fmt.Errorf("%s: empty link", slug)
		case strings.HasPrefix(u, "https://"), strings.HasPrefix(u, "mailto:"), strings.HasPrefix(u, "data:"):
			continue
		case strings.HasPrefix(u, "http://"):
			return fmt.Errorf("%s: %s is not https", slug, u)
		}
		page, frag, _ := strings.Cut(u, "#")
		target := slug
		if page != "" {
			if strings.HasSuffix(page, ".html") {
				target = strings.TrimSuffix(page, ".html")
				if ids[target] == nil {
					return fmt.Errorf("%s: link to a page that doesn't exist: %s", slug, u)
				}
			} else {
				if strings.Contains(page, "..") || strings.HasPrefix(page, "/") {
					return fmt.Errorf("%s: link outside docs/: %s", slug, u)
				}
				if _, err := os.Stat(filepath.Join(root, outDir, filepath.FromSlash(page))); err == nil {
					continue
				}
				if _, err := os.Stat(filepath.Join(root, srcDir, filepath.FromSlash(page))); err == nil {
					continue
				}
				return fmt.Errorf("%s: link to a file that doesn't exist in docs/: %s", slug, u)
			}
		}
		if frag != "" && !ids[target][frag] {
			return fmt.Errorf("%s: link to a missing anchor: %s", slug, u)
		}
	}
	return nil
}

// copyDir adds every file in dir to out under prefix.
func copyDir(dir, prefix string, out map[string][]byte) error {
	return filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		out[prefix+"/"+filepath.ToSlash(rel)] = b
		return nil
	})
}

// Compare lists what differs between files and docs/: files that are
// missing or different, and pages or assets that docsgen didn't make.
func Compare(root string, files map[string][]byte) []string {
	var bad []string
	for _, name := range sortedKeys(files) {
		b, err := os.ReadFile(filepath.Join(root, outDir, filepath.FromSlash(name)))
		switch {
		case err != nil:
			bad = append(bad, "missing: docs/"+name)
		case !bytes.Equal(normalize(b), normalize(files[name])):
			bad = append(bad, "changed: docs/"+name)
		}
	}
	// Leftovers: an HTML page or an asset that no longer comes from docs-src.
	filepath.WalkDir(filepath.Join(root, outDir), func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(filepath.Join(root, outDir), p)
		rel = filepath.ToSlash(rel)
		if (strings.HasSuffix(rel, ".html") || strings.HasPrefix(rel, "assets/")) && files[rel] == nil {
			bad = append(bad, "not made by docsgen, delete it: docs/"+rel)
		}
		return nil
	})
	return bad
}

// normalize ignores line endings, so a checkout on Windows still compares.
func normalize(b []byte) []byte {
	return bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
}

func sortedKeys(m map[string][]byte) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
