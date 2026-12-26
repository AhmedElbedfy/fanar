# AGENTS.md: a guide for any AI working on Fanar

Fanar is a light network monitor: draw the network, see what is up or down, get alerts. It runs in PC mode (one person, this PC only) or server mode (a team, over HTTPS on the office network, with accounts). It is a single Go program with the window built in. People build it with AI help ("vibe coding"), so this file is the map. Read it first, then the `NOTES.md` of each folder you will touch.

## Working from a chat window

If you can't run commands (for example in Claude chat), ask the person for:

1. this file,
2. the `NOTES.md` of the folders the change needs,
3. the files those notes name.

Then give back whole files or exact edits, the new `Stamp:` line for each folder you changed, and the commands below for them to run.

## Map of folders

| Folder | Job | May import |
|---|---|---|
| `main.go` | Locks the main thread for the tray and calls `app.Run` | app |
| `internal/app` | Flags, data folder, port, wiring, shut-down | everything |
| `internal/core` | The map model and its validation, the data folder, events, version, helpers | nothing in Fanar |
| `internal/checks` | Ping, TCP and web checks on one device | core |
| `internal/monitor` | The engine: schedule, states, flapping, maintenance, history, alerts to raise | core, checks |
| `internal/alerts` | Telegram, Discord and email (SMTP, OAuth for Microsoft 365), and their keys | core, secrets |
| `internal/forward` | Events and audit entries as JSON syslog lines for Wazuh | core, audit |
| `internal/report` | Uptime report: totals from history, text, PDF, the weekly schedule | core |
| `internal/backup` | Configuration backups over SSH: logins, nightly run, encrypted versions, masking, diff | core, secrets |
| `internal/incident` | Notes on outages: text, cause, who and when | core |
| `internal/snapshot` | Backup and restore of Fanar: Argon2id + AES-256-GCM file, checks, staged restore applied at start | core, secrets |
| `internal/snmp` | SNMP profiles and secrets, polling, traffic, graphs | core, secrets |
| `internal/discovery` | Scan a subnet, and Draw the map for me (LLDP, CDP) | core, checks, snmp |
| `internal/isp` | ISP links: bursts of pings, loss, latency, jitter, states, history | core |
| `internal/expiry` | Certificates, FortiGate licenses and typed dates that run out, and their alerts | core, checks, snmp |
| `internal/server` | The window's HTTP API, its guard, sign-in routes and roles | features, ui |
| `internal/auth` | Server mode accounts, sessions, lockout, two-step login | core, secrets |
| `internal/ldap` | Active Directory sign-in: a small LDAP v3 client (BER on the standard library), LDAPS or StartTLS only, read-only; `ldaptest` is a fake directory for tests | secrets |
| `internal/audit` | Server mode audit log and syslog | core |
| `internal/https` | Server mode settings, TLS, certificate, the server's own names for the `hosts` check | core |
| `internal/service` | The Windows service; on Linux, running under systemd and `AsDataOwner` | nothing in Fanar |
| `internal/secrets` | DPAPI sealing of keys | nothing in Fanar |
| `internal/tray` | Windows tray icon, menu, popups, opening the window | core, monitor |
| `ui` | The window: HTML, CSS, JavaScript modules, embedded in the exe | nothing |
| `installer` | The Windows installer (MSI, WiX Toolset 5): PC and Server features, build and CI test scripts. Has its own `NOTES.md` | |
| `packaging/linux` | Linux server mode: the systemd unit, the `fanar-server` helper, the .deb, the .rpm, the tarball, the CI tests. Has its own `NOTES.md` | |
| `packaging/docker` | The container image: `Dockerfile` (copies a Linux build, no build steps), `compose.yaml`, `build.sh`, the CI test. Has its own `NOTES.md` | |
| `install.sh` | The Linux one-line install: download, SHA-256 check, .deb, .rpm or tarball, start | |
| `tools/notescheck` | The CI check that keeps the notes honest | nothing |
| `tools/docsgen` | Builds the docs site in `docs/` from `docs-src/`, the changelog page from CHANGELOG.md, and checks its links | core (the version) |
| `docs-src` | The documentation, written by hand: `nav.json`, `layout.html`, `pages/*.html`, `icons.json`, `assets/` (styles, search, theme) | |
| `docs` | Made by `tools/docsgen`; never edit its pages by hand. Also holds `preview.png` and `wazuh/` | |
| `res` | Windows icon and version info, and `icon.py` that draws the icons | |
| `examples` | A sample map using documentation addresses only | |

A feature folder never imports `server` or `app`. If two features need the same small helper, it goes in `core`.

## Conventions

- Go standard library first. The outside libraries are `gosnmp`, `golang.org/x/crypto` (Argon2id) and `golang.org/x/sys` (Windows). Ask the person before adding another.
- `gofmt`, `go vet` and the tests must pass. Errors the person sees are short plain-English sentences.
- Validate on the server. The window can be bypassed, so every value from it is checked in Go (`core.Config.Clean`, each feature's `Change`).
- Secrets (Telegram token, Discord webhook, SNMP communities and passwords, two-step login keys) live only in their own 0600 file in the data folder, sealed with `internal/secrets` (DPAPI on Windows). Never in `fanar.json`, backups, examples, logs, the audit log, git, or the window except as the last 4 characters. Passwords are only ever stored as Argon2id hashes.
- Server mode: every new API route is admin-only unless you add it to `routes` in `internal/server/access.go`. Never trust `X-Forwarded-For`; the client address is the connection's.
- Examples, tests and docs use documentation addresses only: 192.0.2.0/24, 198.51.100.0/24, 203.0.113.0/24. No real company names, hosts or keys.
- Anything that scans or touches the network runs only when the person starts it, on targets they type. SNMP only reads; never send SET.
- Keep the app generic, with no company or vendor branding.

## The notes rule

Each folder under `internal/`, and `ui/`, has a `NOTES.md`: what it does, its files, its interface, how to change it, and gotchas. Its first lines carry a stamp:

```
Stamp: 1.5.0
```

A second change within one version adds the date: `Stamp: 1.5.0 (2026-12-19)`.

When you change code in a folder (tests alone don't count):

1. Read its `NOTES.md`.
2. Fix anything that is no longer true. Keep it short and written by hand; never generate it from the code.
3. Set `Stamp:` to the version you are working on, even if the words were still right. Changing the stamp is how you say "I checked these notes".

`go run ./tools/notescheck` fails when a folder's code changed in a commit after its stamp last changed. CI runs it on every pull request. A new folder under `internal/` needs a `NOTES.md` too.

## Adding a feature

1. Make `internal/<feature>/` with the code, `doc.go`, tests and `NOTES.md`.
2. Give it a small interface: a constructor, and methods that take their own lock and return copies.
3. Keep secrets in the feature's own file, written with `core.WriteAtomic`.
4. Create it in `internal/app/app.go` and pass it to the server through `server.Options`.
5. Add routes in `internal/server` that only decode, call the feature, and reply.
6. Add the window part in `ui/` and list any new file in `ui/embed.go`.
7. Explain it in How Fanar works (`ui/add.js`), the README and the docs pages in `docs-src/pages`, run `go run ./tools/docsgen`, and add a CHANGELOG entry.

## Commands

```bash
go test ./...                  # all tests (add -race in CI)
go vet ./...
gofmt -l .                     # must print nothing
go run ./tools/notescheck      # notes are up to date
go run ./tools/docsgen         # rebuild docs/ after editing docs-src/ or CHANGELOG.md
go run ./tools/docsgen -check  # docs/ matches docs-src/ (CI runs it)
node --test ui/pick.test.mjs   # the window's logic for selecting, copying and moving devices
GOOS=windows go vet ./...      # the Windows-only files
pwsh installer/setup-wix.ps1; pwsh installer/build.ps1 -Exe fanar.exe   # the MSI, on Windows only
CGO_ENABLED=0 GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o fanar-linux . && packaging/linux/build.sh fanar-linux v1.17.0 amd64 dist   # the .deb, .rpm and tarball (needs rpmbuild: apt install rpm)
packaging/docker/build.sh fanar-linux v1.17.0 amd64 fanar:test && sudo sh packaging/docker/test.sh fanar:test   # the image, run and checked with compose.yaml
shellcheck -s sh -S warning install.sh packaging/linux/fanar-server packaging/linux/*.sh packaging/docker/*.sh   # the Linux scripts
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H windowsgui" -o fanar.exe .
go run . -data ./data-test     # PC mode; the window is at http://127.0.0.1:8470/
go run . -server -data ./data-server   # server mode in the foreground; https://localhost:8443/
```

The monitor tests run a simulated network with its own clock, so days take a second. Ping is not tested in CI because it needs root on Linux.

## Versions and releases

- Semantic versions. Bump `internal/core/version.go`, `res/fanar.rc`, `res/fanar.manifest` (then rebuild `rsrc_windows_amd64.syso`, see README), README and CHANGELOG together.
- One branch and one pull request per change. Never merge, tag or publish a release without the owner's yes. A `vX.Y.Z` tag starts the release build.

## Threat model

What Fanar protects, and from whom:

| Asset | Threat | Defence |
|---|---|---|
| Alert keys and SNMP secrets | Leaked through the map file, a backup, a screenshot of the window, an error message or git | Own 0600 files, sealed with DPAPI, masked in the window, scrubbed from errors, made-up keys in tests, gitleaks in CI |
| The email password or client secret | Sent in the clear, or to a fake mail server | Refused without TLS, TLS 1.2 or newer with the server's certificate checked, OAuth tokens kept in memory only; sealed like the other keys |
| Configuration backups | Stolen from the disk, shown to the wrong person, or the login sent to a machine pretending to be the device | Each version AES-256-GCM encrypted under a DPAPI-sealed key; admin-only routes; secrets masked in the window and raw download audited; SSH host key pinned at the first admin-started backup and checked before signing in; read-only logins, only fixed `show` commands, key login preferred |
| Fanar backup files | Read by whoever finds the file; a crafted file overwriting files outside the data folder or breaking Fanar | Argon2id (t=3, 64 MiB, 4 lanes) and AES-256-GCM with the header as additional data; restore checks every name, the map and (server mode) an admin account before staging; applied at the next start with the old data kept; admin-only and audited; passphrase never stored or logged |
| The status page | Showing more than the helpdesk needs, or to the wrong network | Off by default, admin turns it on; only map and device names and states; office-network guard unchanged |
| Pictures under maps | A file carrying script or hidden data | PNG or JPEG only, at most 6000 by 6000, decoded and encoded again; served as an image with nosniff |
| Syslog and Wazuh lines | Carrying secrets to another system | Lines are built from a fixed list of fields; passwords, keys, codes and tokens are never among them. Over UDP or TCP without TLS, so keep the syslog server on the office network |
| The API on 127.0.0.1 | A web page in the same browser posting to it (CSRF), DNS rebinding | Host and Origin checks, `Sec-Fetch-Site`, JSON-only writes, CSP with `frame-ancestors 'none'` |
| The window | Device names, notes and SNMP text carrying script | Elements built with `h()`, no `innerHTML` with outside text, CSP `default-src 'self'`; menus too; only `http(s)://` web pages open from a menu |
| Files dropped on the window | A crafted file, or a drop by mistake | Only `.json`, `.csv`, `.txt`, `.png` and `.jpg` are taken, up to 5 MB (6 MB for pictures); a map file replaces the map only after asking and goes through `Config.Clean` like any edit; a list only fills Paste a list as text; a picture goes through the same decode and re-encode as one picked in Edit; viewers can't drop; Ctrl Z undoes it |
| Devices on the network | Fanar used to change them, or to scan without asking | SNMP read-only; SSH only for configuration backups an admin turned on per device, read-only login, only the fixed `show` commands, host key pinned at the first admin-started backup; scans only on a subnet the person types, /20 at most. ISP link pings and certificate reads go only to addresses already in the map; a certificate read opens TLS, reads the certificate and closes, sending nothing |
| The data folder | A crash or full disk corrupting the map | Atomic writes, daily backups, refuse to start on a map it can't read |
| The release download | A swapped `fanar.exe`, MSI, Linux package or container image | SHA-256 file with each release, checked by `install.ps1` and `install.sh` before anything runs; built by GitHub Actions; the MSI is built around the published exe after its checksum is checked; the Linux files are tested on a systemd machine (the .rpm in Rocky Linux and openSUSE containers) before they are uploaded; the image is built around the published tarball's program after its checksum is checked, tested, then pushed to GHCR by the release workflow only. The packages and image are not signed with a key yet (the .rpm is installed with `--nogpgcheck` after the SHA-256 check) |
| The installer | Leaving the port open or the service behind, or replacing someone's data | Windows Installer removes the service, firewall rules and event source on uninstall and rolls back a failed install; the data folders are never removed or rewritten, and an update keeps them; downgrades refused |
| Libraries and Go | Known vulnerabilities | govulncheck in CI, builds with the newest Go |

### Server mode adds

| Asset | Threat | Defence |
|---|---|---|
| The window on the network | Anyone on the internet or another network, or a web page under another name (DNS rebinding) | Source address must be in `allow` (private ranges by default, never `0.0.0.0/0`), Windows Firewall rules for the local subnet or the MSI's `SERVERREMOTE` (never every address), optional `hosts` list that always passes the server's own names and addresses, which a rebinding page can't use |
| Traffic | Someone on the office network reading or changing it | HTTPS only, TLS 1.2 or newer, HSTS; the certificate fingerprint is printed so people can check the browser warning |
| Accounts | Guessing passwords, stolen passwords | Argon2id hashes, 12-character minimum, lockout after 5 wrong tries (settable 3 to 10) on passwords, directory passwords, codes and backup passphrases, names without accounts lock too, an address blocked after 20 wrong tries for any names, per-address rate limit, same error for wrong name or password, optional or required two-step login (TOTP, no code twice) |
| Locking out every admin | Guessing every admin name until all are locked | The server itself (127.0.0.1) is never blocked, `fanar user unlock` on the server, at least one local admin always kept |
| Directory sign-in | A fake domain controller, passwords on the wire, filter injection, an empty password taken as anonymous | LDAPS or StartTLS only with the certificate checked, filters built from bytes not text, empty passwords never sent, read-only bind account sealed with DPAPI, local accounts win a name clash |
| Sessions | Stolen or forged requests | Random 256-bit token stored hashed, `__Host-` cookie HttpOnly, Secure, SameSite=Strict, CSRF token on every change, 30-minute idle and 12-hour absolute timeouts, sign-out everywhere on a password change |
| Roles | A viewer or operator doing more than their role | Default-deny route table checked on the server for every request; only listed routes are open below admin; operators can't change settings; refusals are audited |
| Accountability | Not knowing who did what | Audit log of sign-ins, failures, locks, account and settings changes, and acknowledgements, with optional syslog or the Wazuh link; no secrets in it |
| The server | A flaw in Fanar used to take over Windows | The service runs as LocalService (no admin rights); the data folder is readable only by that account, SYSTEM and Administrators |
| The server (Linux) | A flaw in Fanar used to take over Linux | The systemd service runs as the system user `fanar` with no login shell, only `CAP_NET_RAW` for ping, `NoNewPrivileges`, a read-only system (`ProtectSystem=strict`), no home folders or devices, a system call filter; `/var/lib/fanar` 0700 and files 0600 (secrets are not sealed: no DPAPI on Linux); `sudo fanar user ...` switches to `fanar` so nothing is left owned by root; the firewall is opened only for the server's own private subnets, and only when ufw or firewalld is on |
| The server (Docker) | A flaw in Fanar used to take over the host, or the published port reaching more than the office | User 65532, no capabilities at all (ping uses the unprivileged ICMP socket), `no-new-privileges`, read-only system, distroless base with no shell, process and memory limits in `compose.yaml`; the volume 0700 and files 0600, readable by host root and the `docker` group (no DPAPI); `allow` still checks the real client address (Docker keeps it over IPv4), and `compose.yaml` publishes on IPv4 only, because Docker hands IPv6 connections in from its own private gateway address; the healthcheck checks the certificate's fingerprint, not just the port |
| First admin | Someone on the network claiming the empty server | A one-time setup code that only an administrator at the server can read: in the protected data folder, shown by `fanar setup-info` (Start > Fanar server setup) only after Windows grants administrator rights; on Linux by `install.sh` to the root who ran it, and by `sudo fanar-server info`; in Docker by `docker exec fanar fanar setup-info`, never in `docker logs` |

Not yet covered: rotating `audit.jsonl`, and signing the Linux packages and the image with a key. See SECURITY.md for reporting a problem.

## Before you open a pull request

- [ ] Tests added or updated, and `go test ./...`, `go vet ./...`, `gofmt -l .`, `node --test ui/pick.test.mjs` pass
- [ ] `NOTES.md` checked and stamped in every folder whose code changed
- [ ] No secrets, real addresses or company names in code, tests, examples or docs
- [ ] New input is validated in Go; request bodies are size-limited
- [ ] README, How Fanar works, the docs pages and CHANGELOG updated when people will notice the change, and `go run ./tools/docsgen` run
