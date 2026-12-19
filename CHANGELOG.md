# Changelog

One entry per version. Newest first.

## 1.6.0 (2026-12-19)

Monitoring: switch ports, ISP links and renewals.

- **Ports:** the SNMP part of the device panel draws the ports like the front of a switch, with up, down, turned off and errors in colour. Fanar now also reads each port's errors and dropped packets per minute, counts the times it went up or down in 24 hours, and shows when it last changed. **All ports** opens a table that sorts.
- **ISP links:** each device can have up to 8 links. Fanar sends a burst of pings to each one every round and keeps loss, latency and jitter for 31 days. A link that stays poor or stops answering sends an alert, unless the device itself is down. A new **ISP links** page lists every link, and the device panel has a graph for each.
- **Renewals:** Fanar reads TLS certificates from devices once a day, FortiGate licenses over SNMP, and renewal dates typed in Edit, and alerts 30 days ahead (you choose), 7 days ahead and when something has expired. The Alerts page lists what runs out soon.
- Settings: round length and pings per round for ISP links, and the days to warn before a renewal. Only admins change them, like the other settings.
- New files in the data folder: `isp-history.bin` and `expiry.json`. Nothing in them is secret.

## 1.5.0 (2026-12-19)

Server mode: one Fanar on a Windows Server for a team, on the office network only.

- `fanar service install` adds a Windows service that starts on boot and runs as LocalService, with a locked-down data folder and a firewall rule for the local subnet. Also `uninstall`, `start`, `stop` and `status`.
- HTTPS with TLS 1.2 or newer, using your certificate or one Fanar makes. Only the networks in `server.json` may connect.
- Fanar's own accounts with three roles: admin (everything), operator (also edits the map and maintenance) and viewer (looks, and asks for a check now). New accounts start as viewer, and the admin can change roles any time. Roles are checked on the server for every request, and role changes and operator edits go to the audit log.
- Argon2id passwords, lockout after 5 wrong tries, per-address limits, and sessions with CSRF tokens and idle and absolute timeouts.
- Optional two-step login with an authenticator app, which an admin can require and reset. Active Directory shows as coming later.
- An audit log of sign-ins, failures, locks, account changes and settings changes, in the window, in `audit.jsonl` and optionally to syslog.
- Keys (Telegram, Discord, SNMP, two-step login) are sealed with Windows DPAPI on Windows, in both modes. Older files still load.
- PC mode works as before, and now also refuses any connection that isn't from this PC.
- Needs Go 1.26 to build. Adds `golang.org/x/crypto` and `golang.org/x/sys`.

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
