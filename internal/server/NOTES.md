# server

Stamp: 1.16.0

The HTTP side: serves `ui/` and the JSON API the window uses, in either mode.

## Files

| File | Job |
|---|---|
| `api.go` | `NewServer(Options)`, routes, the guard, state, live stream (SSE), history, saving the map, subnet scan |
| `snmp_api.go` | Routes for SNMP profiles, graphs and Draw the map for me |
| `monitor_api.go` | Routes for ISP links (`/api/isp...`) and renewals (`/api/expiry...`) |
| `backup_api.go` | Configuration backups (`/api/backup...`), all admin-only; the raw download writes an audit entry |
| `incident_api.go` | Notes on outages (`/api/incidents...`): anyone reads, operators write, the writer or an admin removes |
| `status_api.go` | The helpdesk status page's data (`/api/status`): public, server mode only, only when an admin turned it on; names and states only |
| `snapshot_api.go` | Backup and restore of Fanar (`/api/snapshot/...`), admin-only, audited; wrong passphrases count per admin (`auth.Guard`); restart as a service after a restore |
| `backdrop.go` | Pictures under maps: upload (operator, decoded and encoded again) and serving |
| `alert_api.go` | Acknowledge (`/api/ack`), the Wazuh link (`/api/forward...`) and the uptime report (`/api/report`, `/api/report.pdf`, `/api/report/send`) |
| `access.go` | Server mode: who may call each route (`routes`), sessions, CSRF, roles, audit of changes |
| `api.go` scans | `POST /api/scan/preview` counts a subnet or pattern; `POST /api/scan` needs `confirm` over 1,024 addresses (409 with the plan otherwise) and writes a `scan` audit entry. Both admin-only |
| `account.go` | Server mode: sign-in (local or directory; failures audited with the real reason, locks and address blocks too), first admin, your password and two-step login, people (rename, turn off), security (lock rules, unblock), directory settings and test (`/api/ldap`), audit log |

## Interface

- `NewServer(Options{Engine, Host, Dir, Quit, Alerts, SNMP, ISP, Expiry, Forward, Report, Weekly})` for PC mode. `ISP`, `Expiry`, `Forward` and `Weekly` may be nil in tests.
- `putConfig` passes a saved map to the SNMP poller, the ISP checker and the expiry watch.
- Add `Server: true, Auth, Audit, Net` for server mode. Then `Handler()`.

## The guard (keep it)

PC mode:
- Only 127.0.0.1 may connect, and only with the Host it listens on, so DNS rebinding fails.
- `Origin` must match and `Sec-Fetch-Site` must be same-origin, so other web pages in the same browser cannot reach the API.

Server mode:
- Only the networks in `server.json` may connect; when it has a `hosts` list, the Host must be in it or be one of the server's own names (`https.Config.HostAllowed`). The "wrong host" page names the Host it got, as plain text, cut at 100 characters.
- HTTPS only, HSTS, and `X-Frame-Options: DENY`.
- Every route not listed in `routes` in `access.go` is admin-only, so a new route is closed until someone opens it on purpose. Listed routes name the lowest role: viewer (look, Check now, the uptime report) or operator (`PUT /api/config`, the map and maintenance, Acknowledge). The Wazuh link, email and sending a report are admin-only.
- `putConfig` refuses a non-admin save that changes `Settings`, so operators edit the map but not the check settings.
- Changes need the session's `X-CSRF-Token`. The cookie is `__Host-fanar`: HttpOnly, Secure, SameSite=Strict.
- An account that must change its password or set up two-step login can only do that (`firstSteps`).
- Every change is written to the audit log with who, their role, from where, and whether it worked; so are refusals. Sign-ins log themselves.
- `/api/quit` is refused; the service stops from Windows.

Both modes: writes must be `application/json`, bodies are size-limited, CSP `default-src 'self'` with `frame-ancestors 'none'`, nosniff, no-referrer, no-store.

## How to change it

- A new route: decode with a size limit, validate, call the feature's method, reply with `send` or `fail` (plain-English message). If viewers or operators may call it, add it to `routes` with the lowest role allowed. Add a test in `api_test.go` or `remote_test.go`.
- Keep feature logic in the feature's folder. A handler should be a few lines.

## Gotchas

- Non-admins see `alerts` as null, `dir` empty and SNMP profiles without key endings in `/api/state`.
- Sessions live in memory: restarting Fanar signs everyone out.
