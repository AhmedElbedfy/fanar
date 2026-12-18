# Changelog

One entry per version. Newest first.

## 1.4.0 (2026-12-18)

No change in what Fanar does. The code is reorganised so that people and AI helpers can work on one feature at a time.

- One folder per feature under `internal/` (core, checks, monitor, alerts, snmp, discovery, server, tray, app), and the window in `ui/`.
- Each folder has its own tests and a `NOTES.md` with a version stamp. CI fails when a folder's code changed after its notes were last stamped (`go run ./tools/notescheck`).
- New guides: AGENTS.md for AI helpers, with a threat model, CONTRIBUTING.md, SECURITY.md and this changelog.
- CI also runs govulncheck and gitleaks, and builds with the newest Go release.

## 1.3.0 (2026-12-18)

- SNMP profiles (v2c and v3) with the secrets kept in their own file.
- Graphs of CPU, memory and traffic, and traffic shown on the cables.
- Draw the map for me: finds devices on a subnet and joins them with LLDP and CDP.

## 1.2.0 (2026-12-18)

- Alerts to Telegram and Discord, with a test button and masked keys.
- Maintenance mode for a device or a whole map.
- Missed checks, timeout and strictness per device.

## 1.1.0 (2026-12-18)

- A clearer window: sections, a device panel, an add-device guide, and How Fanar works.

## 1.0.0 (2026-12-16)

- First release: draw the network, ping, TCP and web checks, unreachable behind a down device, flapping held to one alert, history, tray icon and one-line install.
