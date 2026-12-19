# audit

Stamp: 1.11.0

Who did what, in server mode: sign-ins, failures, locks, account changes and every settings change.

## Files

| File | Job |
|---|---|
| `audit.go` | `Log`: appends to `audit.jsonl` (0600), keeps the last 500 for the window, sends each line to syslog if set |

## Interface

- `Entry.UID` is the account's id, so one person's entries stay together after a rename. `User` is the name at the time.

- `Open(path, syslogAddr)`, `Add(Entry)`, `Recent()`, `Tap(fn)` (called with each entry, for the Wazuh link), `Close()`. A nil `*Log` does nothing, so PC mode needs no checks.
- Syslog: UDP, RFC 5424, facility auth, severity notice (warning for failures). Set `syslog` in `server.json`, like `"192.0.2.20:514"`.

## How to change it

- A new action: call `Add` where it happens, with a short `Action` word, and add its plain words to `loadAudit` in `ui/account.js`.

## Gotchas

- Never put a password, a code or a key in an entry. The tests check this.
- `clean` removes line breaks from names and details, so a crafted name can't forge a line.
- The file only grows. Rotating it is the admin's job for now.
