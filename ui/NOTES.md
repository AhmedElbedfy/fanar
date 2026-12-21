# ui

Stamp: 1.14.0 (2026-12-21)

The window: plain HTML, CSS and JavaScript modules with no build step and no outside requests. `embed.go` puts them inside `fanar.exe`.

## Files

| File | Job |
|---|---|
| `index.html` | The page shell |
| `app.js` | Start, top bar, sections (Map, Now, Devices, ISP links, Alerts, Settings), the actions Search everything offers (`actions()`, role-aware), settings, the About card, the scan dialog (subnets and patterns, with a count first); selecting rows in Devices; the keys; copy and paste events; files dropped on the window; dragging map tabs |
| `map.js` | Drawing and editing the map: devices, cables, zones, zoom, tidy; the pointer (Shift-drag box, long press and right-click open a menu through `S.on.menu`, dragging devices onto a map box or tab moves them there) |
| `panel.js` | The device panel: state, checks, graphs, maintenance; the edit forms, including `areaToMap` and `splitAreas` (an area becomes a map of its own); `bulk()` for several devices, editing or not; `setBackdrop` |
| `now.js` | The Now page: only down, warning and flapping devices, the longest first, each with Acknowledge, Check now, maintenance, notes and Show on map; tiles; what is in maintenance. `problems()` is also the Alerts page summary |
| `jump.js` | Search everything (Ctrl K): an overlay with devices, maps and the actions `app.js` gives it; arrows, Enter, Escape. It opens things and runs the window's own buttons, nothing else |
| `peek.js` | Hover cards: `hover(id, el)` and `leave()` from the map and the Devices name column; the 24-hour graph from `/api/history` (kept a minute), uptime, last change, quick actions |
| `menu.js` | The right-click menu: `menu(x, y, items, back)`, submenus, keys, closes on a click outside |
| `acts.js` | What the menus and the panel for several devices do (check now, maintenance, pause, move to a map, copy, paste, duplicate, cable direction) and the menu for each thing: `menuFor({ kind, … })`; `canEdit()` |
| `pick.js` | Pure helpers with no page or network: `range` (Shift-click), `place` (menu position), `fileKind` (dropped files), `clipOf` and `paste` (what a copy keeps), `moveTo`, `reorder`, `score` and `rank` (Search everything; `plain` folds case and Arabic letter forms), `longest`. Tests in `pick.test.mjs`: `node --test ui/pick.test.mjs` |
| `add.js` | The add-device guide and How Fanar works |
| `snmp.js` | SNMP profiles, graphs (`lines`, also used by isp.js), traffic on cables, Draw the map for me |
| `ports.js` | The ports like the front of a switch, and the All ports table |
| `isp.js` | ISP links: the device panel part, the Edit part, and the ISP links page |
| `expiry.js` | Renewals: the Alerts page card, the device panel part, and the dates in Edit |
| `alerts.js` | Quiet hours, escalation and areas, the weekly report settings and the Uptime report dialog, email, the Wazuh card, and Acknowledge |
| `assets.js` | Asset details: the panel part, the Edit part, the Devices page table, CSV import (column names, matching by IP or name) |
| `backup.js` | Configuration backups (admins): logins in Settings, the Edit part, the panel part, versions and what changed |
| `incidents.js` | Notes on outages: the note dialog, the line under a down device, the panel's Outages and notes, the 30-day list with CSV |
| `manifest.json` | Lets a phone add Fanar to its home screen |
| `keep.js` | Settings cards for the status page and for backup and restore of Fanar |
| `status.html`, `status.css`, `status.js` | The helpdesk status page: standalone, loads nothing of the window, reads `/api/status` only |
| `util.js` | Shared state `S`, the `h()` element helper, API calls (with the CSRF token in server mode), status words, undo |
| `account.js` | Server mode: sign-in, first admin (any name), first steps, your account, people (rename, turn off and on), security (lock rules, blocked addresses, Active Directory settings and test), audit log |
| `style.css` | All styles, light and dark |
| `icon.svg`, `fonts/` | The app icon and the two fonts (SIL Open Font License) |

## How to change it

- Talk to the server only through `api()` in `util.js`, and only to `/api/...` routes that `internal/server` serves.
- Build elements with `h()`; never put text from the network into `innerHTML`.
- Load nothing from the internet. The CSP blocks it anyway.
- A new file must be listed in the `//go:embed` line in `embed.go`.

## Gotchas

- In server mode `S.mode` is `server` and `S.me` is the signed-in account. Viewers get no Edit, Add or Acknowledge buttons; viewers and operators get a short Settings page. The server checks every role anyway, so hiding a button is only for comfort.

- Device names and notes come from users and from SNMP, so treat them as untrusted text.
- A menu item is `'-'`, `{ head }` or `{ label, icon, key, on, sub, danger, off }`; falsy entries and extra lines are dropped. Check `Array.isArray(i.sub)`, never `i.sub`: every string has a `.sub` method.
- Menus and the panel for several devices change things only through `change()` (one undo step, saved with `PUT /api/config`, checked and audited on the server), `/api/check` and `/api/ack`. They add no route. `canEdit()` hides changes from viewers; the server refuses them anyway.
- What changes the drawing (move to map, duplicate, delete, cable direction) is offered only while editing the map, or from the Devices list. Watching actions (check now, acknowledge, maintenance, pause) work anywhere.
- A copy never keeps the address, web page, ISP links, renewal dates or asset details (`clipOf` in `pick.js`), so a paste never checks the same thing twice.
- Only `http(s)://` pages open from a menu (`webOf`).
- `S.on.edit(false)` keeps a selection of several devices: the panel for several works outside Edit.
- The Devices list's first column is the tick box, so the phone rules that hide columns count from 2.
- Search everything and hover cards only open things and call the same functions as the panel and menus: no new route, and `canEdit()`, `canAck()` and `isAdmin()` decide which buttons and actions show.
- Hover cards are for a mouse only (`pointerType === 'mouse'`), never while editing, dragging or on the wall screen. `draw()` and `view()` hide the card.
- The Now page waits to redraw while a maintenance list on it is open (`nowSoon` in `app.js`), so a choice is never lost.
- Check on a phone-width window too. Below 760 px the window opens on Now, the map has `#mappick` instead of tabs, and two-finger touches pinch-zoom (`fingers` in `map.js`).
