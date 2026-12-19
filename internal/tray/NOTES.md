# tray

Stamp: 1.5.0

The lighthouse near the clock on Windows: its color shows the worst state, its menu opens the window or quits, and it shows popup alerts.

## Files

| File | Job |
|---|---|
| `tray_windows.go` | Win32 calls with no cgo: icon, menu, balloon alerts, `OpenWindow` (Edge or Chrome app window, else the default browser), `Fatal` message box |
| `tray_other.go` | Linux and macOS: no tray, waits for Ctrl+C |
| `look.go` | The icon color and tooltip for the current counts (tested) |
| `icons/` | Tray icons in 4 colors and 6 sizes, drawn by `res/icon.py` |

## Interface

`Run(engine, url, shutdown)`, `Quit()`, `OpenWindow(url)`, `Fatal(msg)`.

## How to change it

- Build and vet for Windows from any system: `GOOS=windows go vet ./...` and `GOOS=windows go build .`
- Redraw the icons with `python res/icon.py` (needs cairosvg).

## Gotchas

- The tray must run on the main OS thread; `main.go` locks it.
- `look_test.go` tests the color, the tooltip and that every icon file exists. The Win32 parts need a Windows desktop, so check them by hand on Windows.
