# app

Stamp: 1.4.0

Start-up and shut-down. The only folder that knows all the others.

## Files

| File | Job |
|---|---|
| `app.go` | Flags, the port, the data folder, wiring, clean shut-down |

## What it does

1. Flags: `-port` (default 8470, tries the next 9), `-data` (data folder), `-hidden` (start in the tray).
2. If Fanar already runs on that port, it opens the window and exits.
3. Data folder: `data` beside `fanar.exe`, else `%LOCALAPPDATA%\Fanar`.
4. Loads the map, events and history, starts the engine, alerts, SNMP poller and server, then the tray.
5. On quit: logs "stop", saves history, closes files.

## How to change it

- A new feature: build it in its own folder, then create it here and pass it to `server.NewServer` through `Options`.
- Keep this file to wiring. Logic belongs in a feature folder.

## Gotchas

- The listener binds to 127.0.0.1 only. The window must never be reachable from another PC in this mode.
