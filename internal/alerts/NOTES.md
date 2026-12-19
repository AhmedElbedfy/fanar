# alerts

Stamp: 1.5.0

Sends alerts to Telegram and Discord, and keeps the bot token and webhook safe.

## Files

| File | Job |
|---|---|
| `notify.go` | `Notifier`: settings in `alerts.json`, a queue of 32, sending, a test message, masking |

## Interface

- `NewNotifier(path)`, `Run(stop)`, `Alert(title, text, bad)` (never blocks), `Test(to)`, `View()`, `Change(AlertChange)`.
- The engine calls `Alert` through `Engine.OnRemote`.

## How to change it

- A new service: add its settings to `AlertConf`, a masked field to `AlertView`, input checks in `Change`, a sender like `telegram`, and tests against a fake server like `notify_test.go`.

## Gotchas

- Keys live only in `alerts.json` (0600), sealed with DPAPI on Windows (`internal/secrets`); `sealed` and `opened` do it on save and load, and plain keys from older files still load.
- Never in `fanar.json`, backups, git or logs. `View` shows only the last 4 characters, and errors pass through `core.Scrub` so a key never reaches the window.
- An empty key in a change means "keep the saved one".
- On HTTP 429 it waits for Retry-After once, up to 30 seconds.
