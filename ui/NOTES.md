# ui

Stamp: 1.12.0

The window: plain HTML, CSS and JavaScript modules with no build step and no outside requests. `embed.go` puts them inside `fanar.exe`.

## Files

| File | Job |
|---|---|
| `index.html` | The page shell |
| `app.js` | Start, top bar, sections (Map, Devices, Alerts, Settings), settings, the About card, the scan dialog (subnets and patterns, with a count first) |
| `map.js` | Drawing and editing the map: devices, cables, zones, zoom, tidy |
| `panel.js` | The device panel: state, checks, graphs, maintenance; the edit forms, including `areaToMap` and `splitAreas` (an area becomes a map of its own) |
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
- Check on a phone-width window too. Below 760 px the window opens on Alerts, the map has `#mappick` instead of tabs, and two-finger touches pinch-zoom (`fingers` in `map.js`).
