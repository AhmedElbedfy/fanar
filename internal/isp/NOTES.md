# isp

Stamp: 1.6.0

ISP links: each device can list links (`core.Wan`) with an address on the far side. Every round, Fanar sends a burst of pings to each one and keeps loss, latency and jitter.

## Files

| File | Job |
|---|---|
| `isp.go` | `Checker`: rounds, `Burst`, the state rules, `View`, `Points`, `Uptime`, `isp-history.bin` |

## Interface

- `New(historyPath, ping)`, then set `Report` (the engine's `Report`) and `Quiet` (the engine's `Quiet`), `Sync(cfg)`, `Loop(stop)`.
- `CheckNow(dev)`, `View()`, `Points(dev, wan, "24h"|"7d"|"30d")`, `Uptime(dev, wan, from)` for reports, `SaveHistory()`.

## The rules

- A round is poor when more than `Wan.LossLimit()` percent is lost or the average is above `Wan.MsLimit()` ms; down when nothing answers.
- 3 poor or down rounds in a row change the state; 2 good rounds bring it back. A link that starts fine says nothing.
- Each change is reported as a `wan` event. The alert is dropped (the event is still logged) when `Quiet(dev)` says the device itself is down or unreachable, or this PC sees nothing. The engine drops it during maintenance.
- Paused devices are not checked.

## How to change it

- Tests replace `Ping` (see `line` in `isp_test.go`) and call `apply` with made-up rounds, so they need no network or root.
- The history is gob. A change to `Hist`, `Round` or `Bucket` that gob can't read moves the old file to `.damaged`, so add fields rather than change them.

## Gotchas

- Pings run one after another with a 200 ms gap, so a round of 5 takes about a second; 16 links run at once.
- A new address for a link starts its history again.
