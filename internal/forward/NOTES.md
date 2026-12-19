# forward

Stamp: 1.8.0

Sends events and, in server mode, audit entries to a Wazuh manager or any syslog server, one JSON line each.

## Files

| File | Job |
|---|---|
| `forward.go` | `Forwarder`: settings in `forward.json`, a queue of 500, `line` (RFC 3164, local0), `Event`, `Audit`, `Test`, `View`, `Change` |

## Interface

- `New(path)`, `Run(stop)`, `Event(core.Event)` (the engine's `OnEvent`), `Audit(audit.Entry)` (the audit log's `Tap`), `Test()`, `View()`, `Change(Conf)`.
- `docs/wazuh/` has the decoder and rules that read these lines. Change them when a field changes.

## The line

- `<PRI>Mmm dd hh:mm:ss host fanar: {json}`. PRI is local0.info, or local0.warning for alerts and failures.
- Events carry `fanar:"event"`, `kind`, `device`, `device_id`, `from`, `to`, `reason`, `what`, `by`, `seconds`, `maintenance`, `level` (alert, warning, info). Audit entries carry `fanar:"audit"`, `action`, `user`, `srcip`, `ok`, `detail`.

## How to change it

- A new field: add it in `Event` or `Audit` with a plain name, check that it can never hold a secret, and update `docs/wazuh` and the test.

## Gotchas

- Never put a password, key, token or code in a line. Fields come from a fixed list, not from whole structs.
- Backup events: `to` is changed, failed (level warning) or ok; `backup-download` is an audit action.
- `Event` and `Audit` never block: when 500 lines wait, new ones are dropped.
- TCP lines end with a newline (octet stuffing), which is what Wazuh's TCP syslog reads.
