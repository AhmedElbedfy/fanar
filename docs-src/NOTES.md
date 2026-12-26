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
| `assets/icon.svg` | The docs' own favicon, different from the app's so the tabs differ |

docsgen also copies `ui/fonts` and `ui/icon.svg` into `docs/assets`, writes the search index and `llms.txt` (a Markdown map of the pages for AI tools, made from `nav.json`), and puts the version from `internal/core` where a page says `@VERSION@`.

## Rules

- Every `h2` and `h3` needs an `id`; docsgen fails without one. Links between pages are checked.
- No inline scripts, no `style` attributes, and one outside request only: each page has a strict Content Security Policy that lets in this site's own files and Athar, the author's visitor counter (`script-src` and `connect-src https://athar.ahmed-khaled-hussain.workers.dev`). Every other host stays blocked. `connect-src 'self'` is there so tools such as Lighthouse can read `llms.txt` from the page.
- The referrer policy is `strict-origin`, not `no-referrer`: Athar tells the site from the `Origin` header, which `no-referrer` turns into `null`, so nothing would be counted. Other sites see only the host name, never the page.
- The visit count belongs to this website only. Never add it to `ui/`: the program itself makes no calls home.
- Diagrams are inline SVG with the `d-*` classes from `docs.css`, so they follow the theme.
- Documentation addresses only (192.0.2.0/24, 198.51.100.0/24, 203.0.113.0/24), no real names or keys, as everywhere in Fanar.
- Write what the code does, not what it should do. Check commands against the code.
