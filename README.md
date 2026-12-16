# Fanar (فنار)

A small network monitor for one PC. Draw the network, see what is up and what is down.

![The map with the main firewall down, using made-up test data](docs/preview.png)

## Start

1. Build `fanar.exe` (see [Build](#build)) and put it in a folder you can write to, for example `C:\Tools\Fanar`.
2. Run it. The map opens in its own window, and a lighthouse icon appears near the clock.
3. Choose **Draw it**, **Paste a list** or **Scan a subnet**.

Closing the window does not stop monitoring. To stop it, right-click the lighthouse and choose **Quit and stop monitoring**.

**Start with Windows:** press `Win+R`, run `shell:startup`, and put a shortcut to `fanar.exe` there. Add ` -hidden` to the end of the shortcut's Target to start it without opening the window.

## What the states mean

| State | Meaning |
|---|---|
| Up | It answers |
| Warning | It answers, but it is slow or one of its port or web checks fails |
| Down | 3 checks in a row missed, and the path to it works |
| Unreachable | No answer, because everything upstream of it is down. No alert of its own |
| Not visible | No device answers at all, so this PC is probably off the network. Outages are not recorded |
| Paused | You paused it for planned work |

The arrow on a cable points from the upstream device to the one behind it. Drawing a cable from A to B makes A upstream. A device with two upstream cables is unreachable only when both are down.

## Checks

- **Ping** (IPv4), **TCP ports** and a **web page**, any mix per device.
- A web page counts as working for any answer below HTTP 500. Self-signed certificates are accepted, because only the answer matters.
- Fanar never signs in to a device and stores no passwords.

## Files

Everything is in the `data` folder beside `fanar.exe`:

| File | Content |
|---|---|
| `fanar.json` | Maps, devices, settings |
| `events.jsonl` | The log |
| `history.bin` | Latency and uptime: every check for 2 hours, 5-minute averages for 8 days, daily totals for 400 days |
| `backup\` | The map as it was, for the last 14 days it changed |

**Update:** quit Fanar, replace `fanar.exe`, start it again. The `data` folder stays as it is.

## Options

```
fanar.exe -hidden          start in the tray only
fanar.exe -port 9000       use another local port (default 8470)
fanar.exe -data D:\Fanar   use another data folder
```

The window is served on `127.0.0.1` only, so other PCs cannot open it.

## Build

Install [Go](https://go.dev/dl/) 1.24 or newer, then run `build.bat`. It runs the tests and creates `fanar.exe` in this folder. There are no other dependencies.

From Linux or macOS:

```bash
go test ./...
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H windowsgui" -o fanar.exe .
```

## Code map

| File | Job |
|---|---|
| `main.go` | Start-up, data folder, port |
| `model.go` | Maps, devices, cables, and validation |
| `probe.go`, `icmp_*.go` | Ping, TCP and web checks |
| `engine.go` | Scheduling, and the rules for down, unreachable and off-network |
| `store.go` | Files in `data` |
| `api.go` | Local API, live updates, subnet scan |
| `tray_windows.go` | Tray icon and notifications |
| `web/` | The window: `map.js`, `panel.js`, `app.js`, `util.js` |
| `res/` | Icons and Windows version info. `rsrc_windows_amd64.syso` is built from `fanar.rc` |
| `engine_test.go` | Simulated network tests |

Fonts: Alexandria and IBM Plex Sans Arabic, both under the SIL Open Font License (`web/fonts`).
