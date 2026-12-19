# discovery

Stamp: 1.12.0

Finds devices, only when the user starts it, only on the subnets and patterns the user types (a subnet at most a /20, a scan at most 16,384 addresses).

## Files

| File | Job |
|---|---|
| `scan.go` | Scan: ping every address, 32 at a time and at most 200 a second, and look up names. `LocalNets` suggests this PC's subnets |
| `pattern.go` | What a scan covers: subnets, single addresses and patterns like `192.168.x.200-210`, `10.1-40.0.254`, `10.20.1,5,9.1`; `Plan` counts them without sending anything |
| `discover.go` | Draw the map for me: ping, then SNMP for name, model and LLDP/CDP neighbours, then devices and cables pointing away from the top device |

## Interface

- `Scan.Start(text)`, `Scan.View()`, `ErrScanBusy`
- `Targets(text)`, `Plan(text)` (count, subnets, first, last, whether to ask, seconds), `MaxScan`, `ConfirmOver`, `ErrTooMany`
- `Discovery.Start(text, profile)`, `Discovery.View(root)`, `ErrBusy`
- `LocalNets()`

## How to change it

- A new neighbour protocol: add a reader like `lldp` or `cdp` that returns `[]neighbour`, call it from `discoverOne`, and test it with `snmp.FakeAgent` tables in `discover_test.go`.

## Gotchas

- Never start a scan on your own; the user must ask, and must type the target.
- `x` in the last part is 1-254 (no network or broadcast); elsewhere 0-255. A plain `a.b.c.0` still means its /24, as before 1.12.0.
- The count is checked before any list is built, so `10.x.x.x` is refused at once.
- Names from devices are cut to safe lengths before they reach the map.
