# alerts

Stamp: 1.7.0 (2026-12-19)

Sends alerts to Telegram, Discord and email, and keeps the bot token, webhook and email password or secret safe.

## Files

| File | Job |
|---|---|
| `notify.go` | `Notifier`: settings in `alerts.json`, a queue of 32, sending, a test message, escalations and reports, masking |
| `mail.go` | Email over SMTP: `MailConf`, checks, building the message (with attachments), STARTTLS or TLS, password or OAuth 2 (client credentials) for Microsoft 365 |

## Interface

- `NewNotifier(path)`, `Run(stop)`, `Alert(title, text, bad)` (never blocks), `Escalate(title, text)`, `Report(title, text, file, data)`, `AnyOn()`, `Test(to)`, `View()`, `Change(AlertChange)`.
- The engine calls `Alert` through `Engine.OnRemote`.

## How to change it

- A new service: add its settings to `AlertConf`, a masked field to `AlertView`, input checks in `Change`, a sender like `telegram`, and tests against a fake server like `notify_test.go`.

## Gotchas

- Keys live only in `alerts.json` (0600), sealed with DPAPI on Windows (`internal/secrets`); `sealed` and `opened` do it on save and load, and plain keys from older files still load.
- Never in `fanar.json`, backups, git or logs. `View` shows only the last 4 characters, and errors pass through `core.Scrub` so a key never reaches the window.
- An empty key in a change means "keep the saved one".
- Email refuses a password or secret without TLS, checks the server's certificate (TLS 1.2+), and keeps OAuth tokens in memory only. `mail_test.go` runs a fake SMTP server and a fake token server; no real mail is ever sent by the tests.
- Changing the sign-in kind drops the saved password or secret.
- On HTTP 429 it waits for Retry-After once, up to 30 seconds.
