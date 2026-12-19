# expiry

Stamp: 1.8.0

Things that run out, and an alert before they do: TLS certificates read from devices, FortiGate licenses reported over SNMP, renewal dates typed in Edit (`core.Due`), and each device's warranty date (`core.Asset.Warranty`).

## Files

| File | Job |
|---|---|
| `expiry.go` | `Watch`: certificate targets, `Scan`, `Items`, `Review` (the alert stages), `Words`, `expiry.json` |

## Interface

- `New(path)`, then set `Report` (the engine's `Report`) and `Licenses` (the poller's `Licenses`), `Sync(cfg)`, `Loop(stop)`.
- `CheckNow()` reads the certificates again; `Items()` lists everything, soonest first, with when certificates were read.

## The rules

- Certificates are read from a device's web page when it starts with `https://`, and from its TCP checks on TLS ports (`tlsPorts`). Once a day, when a new target appears, and when asked. The read uses `checks.TLSCert`: open TLS, read the certificate, close. Trust is not judged.
- Alerts: once when an item comes within `Settings.WarnDays`, once within 7 days, once when expired. `expiry.json` remembers the stage sent and the date; a new date starts again. `Review` runs every hour.

## How to change it

- A new source: add it in `Items` with its own `Kind`, and to the window's `KIND` in `ui/expiry.js`.
- Tests replace `Read` and `Licenses`, and pass the time to `Review`.

## Gotchas

- Licenses come only from devices with an SNMP profile whose last poll worked. A license with no date is left out.
