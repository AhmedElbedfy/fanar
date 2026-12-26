# service

Stamp: 1.17.0

Server mode as a Windows service, and the small part of the Linux service that lives in Go. On Linux, systemd and the package own the service (`packaging/linux`); `Install`, `Uninstall`, `Start`, `Stop` and `Status` return an error that points to the Linux setup page.

## Files

| File | Job |
|---|---|
| `service.go` | `Name`, `Options`, `Installed`, `InContainer` (true when `FANAR_CONTAINER=docker`, which the Docker image sets), `Hint` (how an administrator runs a Fanar command here: the Start menu or an admin terminal, `sudo`, `sudo fanar-server info`, or `docker exec`) |
| `service_windows.go` | `Install`, `Uninstall`, `Start`, `Stop`, `Status`, `Run` (the service handler), `Report` (Application event log), `IsService`, `DefaultData` |
| `service_other.go` | Linux and macOS: `IsService` (true when `FANAR_SERVICE=systemd`, which Fanar's unit sets), `Run` (SIGTERM closes stop), `DefaultData` (`/var/lib/fanar` when it exists), and the Windows-only commands as errors |
| `owner_linux.go` | `AsDataOwner`: run as root on a data folder another account owns, switch to that account (so `sudo fanar user ...` never leaves root-owned files the service can't read) |
| `owner_other.go` | `AsDataOwner` does nothing |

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

- The Linux unit, the package and install.sh are in `packaging/linux` (its NOTES.md). A change to how server mode starts may need the unit changed too.
- Check the Windows build from any system: `GOOS=windows go vet ./...`.

## Gotchas

- `AsDataOwner` uses `syscall.Setuid`, which Go applies to every thread on Linux since Go 1.16. It only ever moves from root to another account, never up.
- None of the Windows code can run in CI. Test install, uninstall, a reboot and a crash restart by hand on a Windows Server before a release.
- LocalService can't read files inside a user's folder, which is why the exe is copied to Program Files.
