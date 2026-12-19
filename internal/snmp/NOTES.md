# snmp

Stamp: 1.8.0

Read-only SNMP: uptime, CPU, memory, interfaces, traffic, port errors and drops, port changes, FortiGate licenses, and serial number, model and firmware (ENTITY-MIB chassis entry, FortiGate system values, or sysDescr), polled every `SnmpEvery` seconds for devices that name a profile.

## Files

| File | Job |
|---|---|
| `snmp.go` | Profiles (v2c and v3) in `snmp.json`, the client, `Poller`, rates from counters, `snmp-history.bin` |
| `fake.go` | `FakeAgent` and `UseAgents`: fake devices for tests here, in `discovery` and in `server` |

## Interface

- `NewPoller`, `Sync(cfg)`, `Loop`, `Ask`, `View`, `Change`, `Profile`, `Live`, `Device`, `Points`, `Licenses` (for `expiry`), `SaveHistory`.
- `ExpiryTime` reads a FortiGate date such as "Sun Feb 10 21:00:00 2030".
- For `discovery`: `Asker`, `DialSNMP`, `Column`, `Index`, `Num`, `Text`, `SnmpError` and the `Oid*` constants.

## How to change it

- A new value to read: add its OID, read it in `poll`, add it to `Health`, and add it to `fortigate()` style fakes in tests.
- Test with `UseAgents` (fakes) or `agent_test.go` (a real UDP agent on 127.0.0.1).

## Gotchas

- Errors and drops are per minute from the change in 32-bit counters; a lower reading (a reset) gives -1. Up/down changes are counted by Fanar from poll to poll, so a change between two polls that ends where it started is missed. `ifLastChange` gives the time of the last one.
- Licenses are read on FortiGates only, at the first poll and every `metaEvery` polls.

- Never send SET. Fanar only reads.
- Secrets live only in `snmp.json` (0600), sealed with DPAPI on Windows (`sealed`, `opened`). The map names a profile by id. The window gets them masked, and `SnmpView.Public` hides even the last characters from users who are not admins.
- Counters wrap and devices reboot; `rate` handles both. Keep the tests for them passing.
