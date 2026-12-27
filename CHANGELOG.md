# Changelog

One entry per version. Newest first.

## Unreleased

- **Screenshots:** README and the docs show the current window from the sample map: the map in dark and light mode, Now, Devices and the server sign-in page. The link preview picture is made from the dark map.
- **Shared links show a preview:** every docs page now has a canonical address and Open Graph and Twitter tags, so a link to the docs in LinkedIn, X or a chat app shows Fanar's title, the page's description and a 1280x640 picture of the map (made-up test data). The site also gets `sitemap.xml`, `robots.txt` and a "page not found" page with links back to the docs.
- **README and docs say where Fanar runs:** one Windows PC, or a team server on Windows Server, Linux or Docker, instead of Windows only. The release steps and the version example show the current version.
- **Example addresses:** the scan examples in README and the docs use documentation addresses (192.0.2.0/24) and 172.16.x for the cross-subnet pattern, instead of 10.20.x.
- **Docs website:** the pages count visits with Athar, the author's own counter: no cookies, nothing stored in the browser. Security says what is sent. The Fanar program is unchanged and still makes no calls home.
- **Docs:** Troubleshooting has "Forgot your username or password", with the commands for Windows, Linux and Docker, who can run them and what they show. Accounts points to the same steps.

## 1.17.0 (2026-12-26)

Server mode in Docker, and an .rpm for RHEL, Rocky, Alma, Fedora and openSUSE.

- **Docker image:** `ghcr.io/ahmedelbedfy/fanar` for amd64 and arm64, tagged `X.Y.Z`, `X.Y` and `latest`. `docker compose up -d` with [packaging/docker/compose.yaml](packaging/docker/compose.yaml), then `docker exec fanar fanar setup-info` shows the setup code and the certificate fingerprint. The setup code is never in `docker logs`.
- **Locked down:** the image is distroless static (no shell, no package manager), runs as user 65532 with no capabilities at all, `no-new-privileges` and a read-only system, its data in the volume `/var/lib/fanar` (0700, files 0600). The compose file publishes 8443 on IPv4 only, because Docker hands IPv6 connections in from its own private gateway address, which Fanar's `allow` list would let in.
- **Built from the release:** each release's image is built around the program in that release's Linux tarball, after its SHA-256 is checked, run and checked with the compose file on amd64 and arm64, then pushed to GitHub's container registry by the release workflow. Dependabot keeps the pinned base image up to date.
- **The data folder closed:** server mode on Linux makes its data folder 0700 at start when Fanar owns it and others may open it, and says so in `fanar.log` (a volume made by some Docker builders starts at 0755; the files were 0600 either way).
- **fanar health:** exit code 0 when server mode answers on its port with the certificate it started with (the fingerprint in `server-info.json`). The image's health check runs it, so `docker ps` shows `healthy`.
- **Ping without root on Linux:** without `CAP_NET_RAW`, Fanar now uses the unprivileged ICMP socket where `net.ipv4.ping_group_range` allows it. Docker allows it in every container, so the image needs no capability for ping. The systemd service still uses its raw socket.
- **In the image** the log, `setup-info` and its hints say `docker exec fanar fanar ...` and `https://DOCKER-HOST:PORT/` instead of the container's own addresses, and after a restore Fanar exits so the restart policy starts it again to finish it. On Linux the setup-code line now says `sudo fanar-server info` instead of the Windows Start menu item.
- **The .rpm:** each release gets `fanar-vX.Y.Z-linux-amd64.rpm` and `-arm64.rpm` with their `.sha256`: the same program, helper, sandboxed service, user and data folder as the .deb. `install.sh` installs it with dnf, yum or zypper on RHEL 8 and newer, Rocky, Alma, Fedora and openSUSE, after its SHA-256 check (the package isn't signed with a GPG key yet). A server installed from the tarball with 1.16.0 moves to the .rpm the next time the line runs, keeping its data. `dnf remove fanar` keeps the data, as `apt remove` does.
- **SELinux:** the .rpm's files get the system's normal labels and the service runs as `unconfined_service_t`, inside its systemd sandbox, so no policy module is needed.
- **Tested in CI** on every pull request: the image on amd64 and arm64 (28 checks: user, no capabilities, read-only, TLS 1.2, IPv4 only, health, setup code by `docker exec` and not in the log, fingerprint, first admin, `fanar user`, ping with no capability, a restart and a new container keeping the data, the volume's owner and mode, no shell); the .rpm in Rocky Linux 9 on amd64 and arm64 (dnf, firewalld on) and openSUSE Leap 15.6 (zypper); the .deb and tarball as before; the release does the same before it uploads. Not tested: SELinux enforcing, Docker Desktop, Podman, rootless Docker, Kubernetes, Proxmox.
- **Docs:** a new page, Server mode in Docker; Server mode on Linux has the .rpm and SELinux; the FAQ, Server mode and Security follow.

## 1.16.0 (2026-12-25)

No hand edits after the MSI: a Server mode install now works without touching `server.json`, and the steps that stay are in one Start menu item.

Server mode also runs on Linux now: one line installs it as a sandboxed systemd service and prints everything needed to sign in.

- **Fanar server setup** (Start menu, Server mode): shows an administrator the addresses to open Fanar at, the setup code for the first admin while there is no account, and the certificate fingerprint to compare with the browser's warning. Windows asks for administrator rights first (UAC), because the data folder stays closed to everyone else. The same as text: `fanar setup-info` (any install). **Fanar server** in the Start menu opens `https://localhost:PORT/`. The installer's last page points to both.
- **The port in one place:** the MSI starts the service with `-port SERVERPORT`, so `SERVERPORT` sets the port Fanar listens on and the firewall rules together; `addr`'s port in `server.json` isn't used then, and `fanar.log` says so. In 1.15.0 it set only the rules. `-port` also works with `-server` in a terminal.
- **SERVERREMOTE** (MSI): who the firewall rules let in, `LocalSubnet` by default, such as `SERVERREMOTE="LocalSubnet,198.51.100.0/24"` for other subnets, branches or a VPN. Both are remembered for updates and read at an install or an update to a newer version. A value that lets every address in (`*`, `Any`, `/0`) is refused and nothing is installed.
- **hosts lets in the server's own names:** with a `hosts` list, `localhost`, `127.0.0.1`, `::1`, the computer name, its full DNS name and its current IP addresses always work, so the list only needs extra names such as a DNS alias. They can't be a DNS rebinding name, which is what the list guards against. The *wrong host* page now names the host Fanar got. Fanar writes `"hosts": []` instead of `null`.
- **allow and hosts take text too:** `"hosts": "fanar, 192.0.2.10"` is read as a list instead of stopping the service. Each item is checked as before, so `0.0.0.0/0` and an empty `allow` are still refused.
- **cert and key pointing at Fanar's own files** in the `tls` folder now count as none, so Fanar keeps renewing its certificate. `fanar.log` says so, and names any key in `server.json` that Fanar doesn't know.
- **Fixed:** a custom `allow` list could overwrite the built-in private ranges for the next read of `server.json` in the same process.
- **Docs:** After setup (Install and update) lists what is automatic and what is left for PC mode, Server mode and both; the MSI properties table; server.json, hosts, Changing the port and The firewall rule (Server mode) and Troubleshooting follow these changes. README has the same in short. Also from Dec 25: server.json's lists, hosts matching and its errors, each with its fix, and the changelog page marks the newest version after an Unreleased section.
- **Tested in CI on Windows Server:** the Start menu items, `fanar setup-info` showing the setup code, addresses and fingerprint, an install with `SERVERPORT=9443` and `SERVERREMOTE` putting the service, the rules and the answer on 9443, the next update keeping them, and `SERVERREMOTE` that allows everyone refused. Not tested: the UAC prompt and window of Fanar server setup, the installer's pages, Kaspersky or another HIPS.
- **Linux install:** `curl -fsSL https://github.com/AhmedElbedfy/fanar/releases/latest/download/install.sh | sudo sh`. It finds the newest release for amd64 or arm64, checks its SHA-256 before anything runs, installs the `.deb` on Debian, Ubuntu and Proxmox, or the tarball on other systemd distributions (RHEL, Rocky, Alma, Fedora, SUSE), starts the service and prints the addresses, the certificate's SHA-256 fingerprint and the setup code. No file to open or edit. `sudo fanar-server info` shows them again.
- **Each release gets** `fanar-vX.Y.Z-linux-amd64.deb`, `fanar-vX.Y.Z-linux-arm64.deb`, the two `.tar.gz` and `install.sh`, each with its `.sha256`. They are built from the tag and tested on a systemd machine of the same architecture before they are uploaded.
- **The Linux service:** the system user `fanar` (no login shell), `/var/lib/fanar` 0700 with 0600 files, starts on boot, restarts after a crash (and after a restore, to finish it). Its only privilege is `CAP_NET_RAW`, for ping; the system is read-only to it, with no home folders, devices or kernel changes and a system call filter. `systemd-analyze security` rates it 1.7 (OK). Secrets are protected by these permissions; Linux has no DPAPI to seal them.
- **Linux firewall:** with ufw active or firewalld running, TCP 8443 is opened from the server's own private subnets only, the rules are recorded, moved when the port changes (`sudo fanar-server configure`) and removed on uninstall. `FANAR_FIREWALL=0` leaves it alone.
- **Linux updates and removal:** run the line again to update; the data, accounts and certificate are kept, and an older version is refused. `install.sh --uninstall` or `apt remove fanar` removes the service, program and rules, and keeps `/var/lib/fanar` and the user. `--from DIR` installs from files copied to an offline server.
- **Linux commands:** `sudo fanar user list|unlock|reset` find `/var/lib/fanar` and switch to the `fanar` account first, so nothing is left owned by root. `fanar service install` on Linux points to the Linux setup.
- **Linux tested in CI** on every pull request: Ubuntu 24.04 amd64 (the .deb and the tarball, ufw on), Ubuntu 24.04 arm64 (the .deb) and Rocky Linux 9 in a container (the tarball, firewalld on): install, the user, permissions and capabilities, HTTPS and TLS 1.2 minimum, the setup code and fingerprint shown, creating the first admin with it, ping inside the sandbox, `fanar user` as root, a crash restart, an update keeping the data, a downgrade refused, uninstall keeping the data, and installing again. Not tested: Proxmox itself, SELinux enforcing, and other distributions.
- **Not yet:** an .rpm package (the tarball covers those systems), Docker.
- **Docs (Linux):** a new page, Server mode on Linux; Linux in Server mode, the FAQ and Security.

## 1.15.0 (2026-12-24)

An installer (MSI) with PC mode, Server mode or both, so Windows Installer, not `fanar.exe`, makes the changes that host intrusion prevention blocks.

- **The installer:** each release gets `fanar-vX.Y.Z.msi` and its `.sha256`, built around the published `fanar-vX.Y.Z.exe` after its checksum is checked. Pick **PC mode** (on by default; a Start menu shortcut for every user, and optionally Start with Windows), **Server mode** (the service as LocalService, automatic start, restart after a crash, the data folder only administrators, SYSTEM and the service can open, firewall rules "Fanar server (domain)" and "Fanar server (private)" for TCP 8443 from the local subnet, the event log source) or both. Silent installs: `msiexec /i fanar-vX.Y.Z.msi MODE=pc|server|both [STARTUP=1] [SERVERPORT=8443] /qn`.
- **Why:** Kaspersky's Host Intrusion Prevention, and others like it, put an unsigned new program in a restricted group that may not add a service, change folder permissions or add firewall rules, so `fanar.exe service install` was blocked while Fanar itself ran fine. Windows Installer (`msiexec`, signed by Microsoft) now makes those changes.
- **Updates:** run the newer MSI, by double-click or silently. It keeps the modes and the port, stops the service, replaces the program and starts it again; the data folders are never removed or rewritten. An older MSI does not replace a newer one. Uninstall in Settings > Apps removes the program, shortcut, service, rules and event source, and keeps the data.
- **Both modes on one machine:** each keeps its own data (PC mode per user in `%LOCALAPPDATA%\Fanar`, the service in `C:\ProgramData\Fanar`), on its own port and its own copy of the program (`C:\Program Files\Fanar\fanar.exe` and `C:\Program Files\Fanar\Server\fanar.exe`). Devices on both maps are checked twice.
- **PC mode's data folder:** a `fanar.exe` under Program Files keeps its data in `%LOCALAPPDATA%\Fanar`, never beside the program. The first time, it copies a one-line install's `%LOCALAPPDATA%\Programs\Fanar\data` there, through a temporary folder; the old folder is left as it was. Copies of `fanar.exe` anywhere else keep their `data` folder beside them as before.
- **Moving from `service install`:** the MSI stops and replaces the old service, removes its firewall rule "Fanar" and keeps `C:\ProgramData\Fanar`. `fanar service install` and `service uninstall` now refuse to change a service the installer owns, and say to use the MSI or Settings > Apps.
- **Tested in CI on Windows Server** (GitHub's `windows-latest`), on every pull request and before each MSI is published: taking over a `service install` service, the service running as LocalService and answering on 8443, the firewall rules, the data folder's permissions, an update keeping the mode and data, a downgrade refused, uninstall keeping the data, PC mode's map copy, and both modes together. Not tested: Kaspersky or another HIPS, and the tray on a real desktop. The MSI is not signed yet (see Code signing policy).
- **Docs:** Install with the installer, both modes on one machine, silent installs, updates and moving from older installs (Install and update); Install it with the installer (Server mode); Kaspersky or another HIPS blocks service install (Troubleshooting); the MSI in Code signing policy.

## 1.14.1 (2026-12-21)

The Windows service says why it didn't start, and uninstall works on a stuck service.

- **Why it didn't start:** when the service stops with an error, the reason now goes to `fanar.log` in the data folder and to the Application event log under the source **Fanar**. Before, it was lost, so a service that kept failing showed only "Starting" and "Stopped". `service install` adds the event log source and `service uninstall` removes it.
- **A stuck service is removed properly:** a service stuck in "Starting" can't take a stop request, so `service uninstall` used to mark it for deletion and leave its process running, half removed, with "Failed to Read Description. Error Code: 2" in Services. Uninstall, and install over an old copy, now end a service process that doesn't stop within 20 seconds, then wait for Windows to finish removing it.
- **Plain answers:** when Windows is still removing the old service, install and uninstall say to close Services, Event Viewer and Task Manager, or restart Windows, instead of an error code. `service status` shows the process number.
- **Docs:** new troubleshooting for a service that won't start, stays at "Starting" or won't delete, and for which address to open (PC mode `http://127.0.0.1:8470/`, the service `https://localhost:8443/`); a new section in Server mode, "When the service won't stop or won't go away", with the manual removal steps.
- Not tested on Windows here: the service code can't run in CI. Test install, a failed start, uninstall of a stuck service and a reboot by hand before the release.

## 1.14.0 (2026-12-21)

A Now page for when something breaks, Search everything with Ctrl K, and hover cards on devices.

- **Now:** a new page, second in the side bar, with only what is down, warning or going down and up, the longest first. Each line shows for how long and since when, why it has its colour, the maps it is on, and its buttons: Acknowledge, Check now, maintenance (1 to 8 hours or until you end it), outage notes and Show on map. Tiles count what is down, warning, unreachable, flapping and in maintenance; Acknowledge all and Check all are at the top, and what is in maintenance is listed with End. The side bar's count of problems now sits on Now, and a phone opens on Now. The Alerts page keeps renewals and the log, with one line and an Open Now button at the top.
- **Search everything (Ctrl K, or Cmd K on a Mac):** type part of a device's name, its IP address, type or notes, a map's name, or what you want to do (add a device, paste a list, scan, edit the map, wall screen, dark mode, check every device, acknowledge all, uptime report, outage notes, sign out) and press Enter. Before you type it lists what is down or warning. Matching ignores case and the Arabic letter forms people type either way (أ إ آ and ا, ة and ه, ى and ي). Actions follow the role: a viewer is not offered changes, and scans are for admins in server mode. The search box's list also offers it.
- **Hover cards:** rest the mouse on a device on the map, or on its name in Devices, to see its latency now, its 24-hour average and uptime, a graph of the last 24 hours (red where it did not answer), its last change, and Check now, Acknowledge, maintenance for an hour, its web page and Details, without opening the panel. Mouse only, and not while you edit or drag.
- **The download carries the version in its name**, such as `fanar-v1.14.0.exe` and `fanar-v1.14.0.exe.sha256`, so copies are easy to tell apart. The one-line install and `service install` still install it as `fanar.exe`, so the Start menu shortcut, Start with Windows and the service keep working after updates. `install.ps1` takes both the new name and the old `fanar.exe` of earlier releases.
- **Read-only Cisco login for backups:** the steps the window shows now add `access-class FANAR-SSH in` on `line vty 0 15`, keep a line for the admin network so nobody locks themselves out, and warn about `aaa new-model`. Before, the steps made the FANAR-SSH access list but never attached it, so any address that could reach the switch could try the login. If you set up a switch from the older steps, add that line. (Added to this entry on 2026-12-27; the fix shipped in 1.14.0.)
- Nothing new talks to the server: the three use the routes the window already had (`/api/history`, `/api/check`, `/api/ack`, and map changes through `/api/config`), so roles and the audit log work as before. Search ranking has tests in `ui/pick.test.mjs`.

## 1.13.0 (2026-12-20)

Right-click menus, selecting several devices anywhere, and drag and drop.

- **Right-click menus** on devices, cables, areas, map boxes, map tabs, the map itself and the rows of Devices, with the actions that fit each one: check now, acknowledge, maintenance, pause, edit, connect, move or also show on another map, copy, duplicate, open the device's web page, delete. A long press opens them on a phone or tablet, and Shift F10 or the menu key from the keyboard; arrows, Enter and Escape work inside. Viewers get only what they may do.
- **Several devices at once, outside Edit too:** Ctrl or Shift click, Shift-drag a box (with Ctrl it adds), Ctrl A. In Devices: Shift-click for a run of rows, Ctrl-click, tick boxes, a box to tick every row shown, Shift with the arrow keys, and Delete. One panel for the selection: check now, acknowledge, maintenance, pause, and for operators and admins change type, SNMP profile or upstream, move to a map, line up, delete.
- **Drag and drop:** drag devices onto a map box or a map tab to move them to that map (Ctrl keeps them here too); drag map tabs to reorder them; drop a Fanar map file, a CSV or text list of devices, or a PNG or JPEG picture onto the window.
- **Copy, paste and duplicate:** Ctrl C copies devices (and their names and addresses as text), Ctrl V pastes them at the pointer, Ctrl D duplicates them. Copies have no address, web page, ISP links, renewal dates or asset details, so nothing is checked twice by mistake. Spreadsheet rows with IP addresses pasted on the map open Paste a list.
- **Redo** button beside Undo, Ctrl Y, and Shift with the arrows to nudge further.
- **Fixed:** pressing Enter in a box of the device edit panel sent you to the Devices page and ended editing, and Escape emptied the box you were typing in. A leftover listener for the search box listened to every box; the search box keeps its own.
- Only `http://` and `https://` web pages open from a menu. The window's own logic for selecting, copying and moving devices has tests (`node --test ui/pick.test.mjs`), run in CI.

## 1.12.0 (2026-12-19)

A map for each area, scans by pattern, clearer status colors, and the version in the window.

- **A map for each area:** an area on a map can become a map of its own, one at a time or all at once. Its devices, smaller areas and map boxes move to the new map at the same places, the old map shows one box for it, connected devices outside it show on the new map too, and alerts stay grouped by area. Ctrl Z undoes it.
- **Down at zero is quiet:** the Down counter at the top is red only when something is down; at zero it is grey like the others. A counter that is lit now has a soft background with dark text, and the red, amber and green used for text are darker in the light theme, so they read at 4.5:1 or better on the page and on the map.
- **Which version is running:** shown at the bottom of the side bar and in Settings > About: `v1.12.0` for a release, or `1.12.0 dev (commit …)` for a build of your own. It comes from the release tag and from git, not typed by hand. The helpdesk status page doesn't show it.
- **Scan a pattern:** besides a subnet, a scan takes patterns such as `192.168.x.200-210` (the same addresses in every subnet), `10.1-40.0.254` or lists like `10.20.1,5,9.1`, several at once. The window shows the number of addresses first, more than 1,024 asks before it starts, one scan covers at most 16,384, and pings are paced to 200 a second. Admins only in server mode, and audited.

## 1.11.1 (2026-12-19)

- The "Find a device" box at the top no longer spills over the Add device button. The field now fits inside its box at every window width, and the box, with its rounded corners, shows that it has focus.

## 1.11.0 (2026-12-19)

Admin names, several admins, Active Directory sign-in, and locks on every way in.

- **Admin names:** the first admin gets any name at setup, and any local account can be renamed in Settings > People. Sessions and the audit trail follow the account's id, which the audit log now records.
- **Several admins:** as many as you need. Accounts can be turned off and on. Fanar always keeps one local admin that can sign in: the last one can't be removed, turned off or demoted, and a directory admin doesn't count.
- **Active Directory sign-in:** LDAPS or StartTLS only, with the certificate checked; a read-only bind account whose password is sealed with DPAPI; Active Directory groups give Admin, Operator or Viewer, groups inside groups included if you want; local accounts keep working and always win a clash of names. Two-step login applies. A test button shows the role someone would get. Written on Go's standard library: no new modules.
- **Locks on every way in:** wrong local or directory passwords, two-step codes and backup passphrases all count. Accounts lock, names with no account lock the same way, and an address with too many wrong tries for any names is blocked. The numbers can be set in Settings > Security, inside safe bounds. Admins unlock accounts and end blocks; every lock, block and unlock is in the audit log. The server itself is never blocked, and `fanar user unlock NAME` and `fanar user list` work on the server.
- Wazuh rules for blocked addresses and directory setting changes.
- The release build no longer fails when a release for the tag was already made by hand on GitHub: it adds `fanar.exe` and its checksum to that release. It also always builds with the newest Go.

## 1.10.0 (2026-12-19)

A status page for the helpdesk, and backup and restore of Fanar itself.

- **Status page:** in server mode, `/status.html` shows each map and whether its devices are up, to anyone on the office network without signing in, once an admin turns it on. Optionally with device names. Never addresses, reasons or settings.
- **Backup and restore of Fanar:** one file with everything Fanar keeps, encrypted with a passphrase (Argon2id and AES-256-GCM). Keys are opened inside the file and sealed again on restore, so a backup moves to a new server. A restore is checked first, changes nothing if anything is wrong, is finished at the next start, and keeps the data as it was. Admins only; every backup and restore is in the audit log.
- Wazuh rules for backups and restores of Fanar.

## 1.9.0 (2026-12-19)

The phone view and notes on outages.

- **Phone view:** on a narrow screen Fanar opens on Alerts, the map has a map list at the top with maps inside maps indented, two fingers pinch to zoom and move, the device panel and dialogs slide up from the bottom, the Devices table keeps the main columns, and buttons are larger on touch screens. Fanar can be added to the home screen.
- **Notes on outages:** write what happened and what was done on any outage, and pick a cause. Shown on the Alerts page, in the device panel under Outages and notes, in a list of the last 30 days with Export CSV, and in the uptime report and its PDF. Operators and admins write; the writer or an admin deletes; both go to the audit log.
- New file in the data folder: `incidents.json`.

## 1.8.0 (2026-12-19)

Maps inside maps, asset details and nightly configuration backups.

- **Maps inside maps:** a map can sit inside another, up to six deep, such as Egypt, Cairo, Branch 7, the rack. Each one shows on its parent as a box with the state of everything inside it; click it to open, and the names at the top lead back. A map can have a picture under it (PNG or JPEG), which Fanar draws again from its pixels.
- **Asset details:** serial number, model, firmware, warranty, asset tag and place for each device. Read over SNMP (ENTITY-MIB and FortiGate) where the device shares them, typed in, or imported from a CSV file matched by IP or name. Warranty dates are warned about like renewals.
- **Configuration backups:** each night, over SSH with a read-only login, FortiGate `show` and Cisco `show running-config`. Versions are kept only when something changed, encrypted with AES-256-GCM under a DPAPI-sealed key, compared line by line, and shown with secrets masked. The device's SSH key is saved at the first backup, which an admin starts, and checked every time. Admins only; a raw download goes to the audit log. Logins can use a key Fanar makes, so the device never learns a secret.
- Wazuh rules for changed configurations, failed backups and raw downloads.
- New files in the data folder: `backup.json`, `backups\` and `backdrops\`.
- Uses `golang.org/x/crypto/ssh`, part of a module Fanar already uses. No new modules.

## 1.7.0 (2026-12-19)

Smarter alerts, email, a Wazuh link and an uptime report.

- **Quiet hours:** Telegram, Discord and email alerts wait between two times you set, and one summary goes out when they end. A big outage (as many devices at once as you choose) still goes out. The window and the Windows notification show everything as before.
- **Acknowledge and escalation:** a down device has an Acknowledge button on the Alerts page and in its panel, with Acknowledge all. Everyone sees who took it. An outage nobody acknowledged alerts once more, marked as escalated, after the minutes you set. In server mode operators and admins can acknowledge; it goes to the audit log.
- **One alert for an area:** when most of an area on the map goes down together, one line such as "Branch 7: 3 devices are down" instead of one per device. On by default.
- **Email:** alerts, escalations and the weekly report by SMTP, with STARTTLS or TLS. For Microsoft 365: a relay connector with no password, or sign-in as a Microsoft 365 app (OAuth, client secret). A password works too, but Microsoft turns SMTP basic auth off by default from the end of December 2026. The password or secret is sealed like the other keys and never sent without TLS.
- **Uptime report:** on the Alerts page for yesterday, 7 or 30 days, with a PDF to download. Optionally every week on the day and hour you pick, to every alert service that is on: text to Telegram and Discord, PDF to email and Telegram.
- **Wazuh and syslog:** events and, in server mode, the audit log go out as JSON syslog lines over UDP or TCP. `docs/wazuh` has a decoder and rules.
- New files in the data folder: `forward.json` and `report.json`. `alerts.json` can now hold email settings.
- No new libraries. The PDF is written by Fanar itself.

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
