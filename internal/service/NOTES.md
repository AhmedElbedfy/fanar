# service

Stamp: 1.5.0

Server mode as a Windows service. Linux, Proxmox and Docker come later; on those systems the functions return an error that says to run `fanar -server` in the foreground.

## Files

| File | Job |
|---|---|
| `service.go` | `Name`, `Options`, `Installed` |
| `service_windows.go` | `Install`, `Uninstall`, `Start`, `Stop`, `Status`, `Run` (the service handler), `IsService`, `DefaultData` |
| `service_other.go` | The same names for other systems |

## What Install does

1. Needs an admin terminal.
2. Copies `fanar.exe` to `%ProgramFiles%\Fanar` (stopping an older service first).
3. Makes `%ProgramData%\Fanar` and sets its permissions with `icacls`: SYSTEM and Administrators full control, LocalService modify, no one else.
4. Adds the service "Fanar": automatic start, runs as `NT AUTHORITY\LocalService` (no admin rights), restarts after a crash.
5. Adds a Windows Firewall rule for the port, from the local subnet only, on domain and private networks.
6. Starts it.

Uninstall removes the service and the firewall rule and keeps the data folder.

## How to change it

- Linux later: add `service_linux.go` with a systemd unit, and keep the names the same so `internal/app` doesn't change.
- Check the Windows build from any system: `GOOS=windows go vet ./...`.

## Gotchas

- None of the Windows code can run in CI. Test install, uninstall, a reboot and a crash restart by hand on a Windows Server before a release.
- LocalService can't read files inside a user's folder, which is why the exe is copied to Program Files.
