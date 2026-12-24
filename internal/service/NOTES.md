# service

Stamp: 1.15.0

Server mode as a Windows service. Linux, Proxmox and Docker come later; on those systems the functions return an error that says to run `fanar -server` in the foreground.

## Files

| File | Job |
|---|---|
| `service.go` | `Name`, `Options`, `Installed` |
| `service_windows.go` | `Install`, `Uninstall`, `Start`, `Stop`, `Status`, `Run` (the service handler), `Report` (Application event log), `IsService`, `DefaultData` |
| `service_other.go` | The same names for other systems |

## What Install does

1. Needs an admin terminal.
2. Copies `fanar.exe` to `%ProgramFiles%\Fanar` (stopping an older service first).
3. Makes `%ProgramData%\Fanar` and sets its permissions with `icacls`: SYSTEM and Administrators full control, LocalService modify, no one else.
4. Adds the service "Fanar": automatic start, runs as `NT AUTHORITY\LocalService` (no admin rights), restarts after a crash.
5. Adds the event log source "Fanar" in the Application log (`eventlog.InstallAsEventCreate`).
6. Adds a Windows Firewall rule for the port, from the local subnet only, on domain and private networks.
7. Starts it.

Uninstall removes the service, the firewall rule and the event log source, and keeps the data folder.

## The installer (MSI)

`installer/fanar.wxs` makes the same changes through Windows Installer, for machines where host intrusion prevention blocks `fanar.exe` from making them. Its service runs `%ProgramFiles%\Fanar\Server\fanar.exe` and its firewall rules have other names ("Fanar server (domain)", "Fanar server (private)"). Install and Uninstall refuse a service whose path is that one (`fromInstaller`), so Windows Installer's record stays true. Keep the two in step: a change to the service settings here goes in `fanar.wxs` too.

## Stopping and removal

- `stopAndWait` asks the service to stop and waits 20 seconds. If it still runs (a service in StartPending can't take a stop request), it ends the service's process by its PID from the SCM, never its own.
- Windows only marks a service for deletion; it goes once its process has ended and every handle to it is closed (Services, Event Viewer, Task Manager hold handles). Until then Services shows "Failed to Read Description. Error Code: 2" and create or update returns `ERROR_SERVICE_MARKED_FOR_DELETE` (1072). Install and Uninstall turn that into `errPending`, a plain sentence.
- When `Run`'s function returns an error, the handler writes it to the event log with `Report`, then stops with exit code 1, so the recovery actions restart it. `internal/app` also writes it to `fanar.log`.

## How to change it

- Linux later: add `service_linux.go` with a systemd unit, and keep the names the same so `internal/app` doesn't change.
- Check the Windows build from any system: `GOOS=windows go vet ./...`.

## Gotchas

- None of the Windows code can run in CI. Test install, uninstall, a reboot and a crash restart by hand on a Windows Server before a release.
- LocalService can't read files inside a user's folder, which is why the exe is copied to Program Files.
