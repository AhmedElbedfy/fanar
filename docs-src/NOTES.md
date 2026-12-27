# docs-src

The documentation site, written by hand. `go run ./tools/docsgen` builds it into `docs/`, which GitHub Pages serves as it is. Never edit the pages in `docs/` by hand; CI fails when `docs/` doesn't match.

## Files

| File | Job |
|---|---|
| `nav.json` | The pages in side-bar order, in groups: slug, title, one-line description |
| `layout.html` | The page shell: top bar, side bar, "On this page", previous and next (Go `html/template`) |
| `pages/<slug>.html` | Each page's content, an HTML fragment. `changelog` has none: it is made from `CHANGELOG.md` |
| `icons.json` | The icons: `<i data-icon="name"></i>` in a page becomes that SVG |
| `assets/docs.css` | The look. Colors and fonts are copied from `ui/style.css`; keep them in step |
| `assets/docs.js` | Theme, phone menu, search, copy buttons, tabs, heading links, "On this page" |
| `assets/theme.js` | Sets light or dark before the page is drawn |
| `assets/screens/` | Screenshots of the window from the sample map (documentation addresses only), used by the pages and README. Trim the edges and strip metadata before adding one |
| `assets/icon.svg` | The docs' own favicon, different from the app's so the tabs differ |
| `assets/social-preview.png` | The 1280x640 picture LinkedIn, X and chat apps show beside a shared docs link (Open Graph and Twitter tags in `layout.html`). It is made from `assets/screens/fanar-map-dark.png`, the sample map only. docsgen fails without it |

docsgen also copies `ui/fonts` and `ui/icon.svg` into `docs/assets`, writes the search index, `llms.txt` (a Markdown map of the pages for AI tools, made from `nav.json`), `sitemap.xml` (every page, no dates), `robots.txt` and `404.html` (GitHub Pages shows it for any missing address, so it uses addresses from `/fanar/`, not relative ones, and loads no script), and puts the version from `internal/core` where a page says `@VERSION@`.

## Rules

- Every `h2` and `h3` needs an `id`; docsgen fails without one. Links between pages are checked.
- No inline scripts, no `style` attributes, and one outside request only: each page has a strict Content Security Policy that lets in this site's own files and Athar, the author's visitor counter (`script-src` and `connect-src https://athar.elbedfy.workers.dev`). Every other host stays blocked. `connect-src 'self'` is there so tools such as Lighthouse can read `llms.txt` from the page.
- The referrer policy is `strict-origin`, not `no-referrer`: Athar tells the site from the `Origin` header, which `no-referrer` turns into `null`, so nothing would be counted. Other sites see only the host name, never the page.
- Search engines read `robots.txt` only at the host's root (`ahmedelbedfy.github.io/robots.txt`), not under `/fanar/`. The one here names the sitemap for tools that look beside the site; to have Google read the sitemap, add it in Search Console.
- The visit count belongs to this website only. Never add it to `ui/`: the program itself makes no calls home.
- Diagrams are inline SVG with the `d-*` classes from `docs.css`, so they follow the theme.
- Documentation addresses only (192.0.2.0/24, 198.51.100.0/24, 203.0.113.0/24), no real names or keys, as everywhere in Fanar.
- Write what the code does, not what it should do. Check commands against the code.
