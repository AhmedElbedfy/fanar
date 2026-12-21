# core

Stamp: 1.14.1

The shared base. Every other folder may import it; it imports none of them.

## Files

| File | Job |
|---|---|
| `model.go` | `Config` (settings, maps, devices, cables, zones), a device's ISP links (`Wan`) and renewal dates (`Due`), `Event`, maintenance windows, `Config.Clean` (repairs or rejects what the window sends), `IsPrivate` |
| `store.go` | `Store`: the data folder. `fanar.json` with a daily backup in `backup/` (14 kept), and `events.jsonl` |
| `util.go` | `WriteAtomic` (write to .tmp, fsync, rename, retry for Windows antivirus), `Cut`, `CutRunes`, `Span`, `Itoa`, `Scrub`, `Tail4` |
| `version.go` | `Version`, the one place the app version lives; `Build()` for the window: `v1.13.0` when the release workflow set `Tag` with `-ldflags -X`, otherwise `1.13.0 dev (commit …)` from Go's build information |

## Interface

- `DefaultConfig()`, `(*Config).Clean() error`
- `OpenStore(dir)`, `Store.Path(name)`, `LoadConfig`, `SaveConfig`, `AppendEvent`, `LoadEvents`, `Close`
- `WriteAtomic` for every file that holds state or secrets (it creates files as 0600)

## How to change it

- A new field on `Device` or `Settings`: add it with a JSON tag, give it a safe zero value, and clamp it in `Clean`. Old `fanar.json` files must still load.
- Never put a secret (password, token, community) in `Config`. Secrets live in their feature's own file (see alerts and snmp).
- Bump `Version` here together with `res/fanar.rc`, `res/fanar.manifest`, README and CHANGELOG.

## Gotchas

- Quiet hours (`Settings.Quiet`), escalation minutes and the weekly report time are clamped in `Clean`; a bad time falls back to 22:00 and 07:00.
- Maps can sit inside maps (`Map.Parent`, drawn at `Map.At` on the parent). `tidyTree` in `Clean` drops a parent that is missing, makes a loop or goes past `MaxDepth`; `Within(id)` lists a map and everything inside it. `Map.Bg` describes a picture under the map; the picture itself is in `backdrops/`, written only by the server.
- `Device.Asset` holds serial, model, firmware, warranty (a date), tag and place, cleaned to one line each.
- `Config.AreaOf(dev)` gives the smallest area (zone) a device sits in, for grouped alerts and reports.
- An ISP link with no address yet is dropped by `Clean`, not refused, because the window saves while you type.

- `Clean` runs on every save from the window and on every load. It is the server-side validation, so keep it strict.
- `sample_test.go` loads `examples/fanar.sample.json` and fails if it uses any address outside the documentation ranges.
