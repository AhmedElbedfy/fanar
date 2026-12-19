# monitor

Stamp: 1.10.0

The engine. It decides when each device is checked, what state it is in, and when to alert.

## Files

| File | Job |
|---|---|
| `engine.go` | `Engine`, the check loop, the state rules, flapping, maintenance, alert text, live updates |
| `engine_view.go` | Every method other folders call. Each takes the lock itself |
| `history.go` | `history.bin`: 2 hours of every check, 8 days of 5-minute buckets, 400 daily totals |

## Interface

`NewEngine`, `SetConfig`, `Settings`, `Config`, `Loop`, `CheckNow`, `OnRemote`, `OnEscalate`, `OnEvent`, `Ack`, `Totals`, `Report` (events and alerts from `isp` and `expiry`), `Quiet`, `InMaint`, `Watch` (tray), `Restore`, `Note`, `MarshalState`, `Events`, `Subscribe`, `AllStats`, `History`, `ApplyConfig`, `SaveHistory`, `LoadHistory`.

## The rules, in short

- Down needs `Fails` missed checks in a row (default 3), with fast retries after the first miss.
- A device whose every upstream neighbour (a cable with `dep`) is down is unreachable, not down, so one firewall gives one alert.
- When nothing private answers, this PC is off the network ("blind"), so nothing is called down.
- Down 3 times in 30 minutes is flapping: one alert, then quiet until it is steady for 15 minutes.
- Maintenance keeps checking and logging but sends no alerts and counts no downtime.
- `Report` takes `wan` and `expiry` events from other features: logged like any event, alerted with the device alerts (one message for what arrives together), never during the device's maintenance. `alertText` words them, and `backup` events (failed backups) too.

- Quiet hours hold remote alerts (the tray popup still shows) and send one summary when they end, unless `QuietBreak` or more devices go down in one batch.
- An outage nobody acknowledged escalates once after `EscalateMin`, through `OnEscalate`. Time in quiet hours, maintenance or flapping doesn't count; the timer starts again when quiet hours end. `Ack` stops it and logs an `ack` event.
- With `GroupAreas`, `alertText` folds devices of the same area that went down together into one line.

## How to change it

- Add a rule in `judge` or `set`, then a test in `engine_test.go`, `flap_test.go`, `maint_test.go` or `policy_test.go`. Those run a simulated network with its own clock (`newWorld`), so days take a second.
- A new question from the window: add a method in `engine_view.go` that locks, copies and returns. Never hand out `e.devs` or `e.cfg` without the lock.

## Gotchas

- Most methods in `engine.go` expect `e.mu` held. Only `engine_view.go` methods lock.
- The `history.bin` format starts with `FANAR1`. Change it only with a new magic and a reader for the old one.
