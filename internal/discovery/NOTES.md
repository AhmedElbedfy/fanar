# discovery

Stamp: 1.4.0

Finds devices, only when the user starts it, only on the subnet the user types (at most a /20).

## Files

| File | Job |
|---|---|
| `scan.go` | Scan a subnet: ping every address, 32 at a time, and look up names. `LocalNets` suggests this PC's subnets |
| `discover.go` | Draw the map for me: ping, then SNMP for name, model and LLDP/CDP neighbours, then devices and cables pointing away from the top device |

## Interface

- `Scan.Start(text)`, `Scan.View()`, `ErrScanBusy`
- `Discovery.Start(text, profile)`, `Discovery.View(root)`, `ErrBusy`
- `LocalNets()`

## How to change it

- A new neighbour protocol: add a reader like `lldp` or `cdp` that returns `[]neighbour`, call it from `discoverOne`, and test it with `snmp.FakeAgent` tables in `discover_test.go`.

## Gotchas

- Never start a scan on your own; the user must ask, and must type the target.
- Names from devices are cut to safe lengths before they reach the map.
