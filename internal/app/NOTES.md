# app

Stamp: 1.17.0 (2026-12-26)

Start-up and shut-down, and the commands. The only folder that knows all the others.

As a service (Windows, or systemd with Fanar's unit), an error that stops server mode is written to `fanar.log` in the data folder (nobody sees stderr), and `internal/service` puts it in the event log.

`openStore` finishes a restore that waits in the data folder (`snapshot.Apply`) before anything opens it; server mode writes that to the audit log.

## Files

| File | Job |
|---|---|
| `app.go` | `Run`: the commands, flags, the features every mode runs (`start`: engine, alerts, SNMP, ISP links, renewals, the Wazuh link, the weekly report, configuration backups (off with a reason if `backup.json` can't be opened), notes on outages; `shutdown`), and PC mode |
| `pcdata.go` | Where PC mode keeps its data, and the one-time copy from the one-line install |
| `server.go` | Server mode (`serve`), the setup code for the first admin, `server-info.json`, `fanar service ...` and `fanar user list/unlock/reset` |
| `setupinfo.go` | `fanar setup-info`: addresses, setup code, certificate fingerprint for an administrator. In the Docker image (`service.InContainer`) it names `https://DOCKER-HOST:PORT/` instead of the container's addresses. `setupinfo_windows.go`: the message box and asking Windows for administrator rights (`ShellExecute` "runas") |
| `datadir_other.go` | `closeDataFolder`: at server mode's start on Linux and macOS, a data folder Fanar owns that others may open is set to 0700, with a line in `fanar.log`. Windows: nothing (the ACL) |
| `health.go` | `fanar health [-q]`: exit code 0 when server mode answers `GET /api/ping` on 127.0.0.1 with the certificate whose fingerprint is in `server-info.json`. The Docker image's `HEALTHCHECK` |
| `console_windows.go` | Lets the commands print in the terminal, since `fanar.exe` is a window app |

## Commands

```
fanar                               PC mode: this PC only, tray icon, no sign-in
fanar -server [-data DIR]           server mode in the foreground (any system); systemd runs this too
fanar service install [-data DIR]   Windows: install and start the service (admin terminal)
fanar service uninstall|start|stop|status
fanar user list                     the accounts, their roles, and which are locked
fanar user unlock NAME              end a lock now (works while the service runs)
fanar user reset NAME [-totp]       new temporary password; -totp also removes two-step login
fanar setup-info [-window]          server mode: the addresses, the setup code while there is no account, the certificate fingerprint
fanar health [-q] [-data DIR]       server mode: 0 when it answers with its own certificate, 1 otherwise
fanar -server -port N               server mode on port N instead of addr's port (the MSI's service does this with SERVERPORT)
```

In PowerShell, add `| Out-Host` so it waits for the command and shows its output.

## PC mode's data folder

`-data`, else `data` beside the program. A program under Program Files (the MSI) uses `%LOCALAPPDATA%\Fanar` instead, one per Windows user, and the first time copies the one-line install's `%LOCALAPPDATA%\Programs\Fanar\data` there (`pcdata.go`: to a temporary folder, then renamed; the old folder is never changed; if the copy fails it keeps using the old folder). It never uses the service's `%ProgramData%\Fanar`, so PC mode and the service can run on one machine.

## What server mode does at start

1. Data folder: `-data`, or `%ProgramData%\Fanar` (`service.DefaultData`; `/var/lib/fanar` on a Linux install).
2. Reads `server.json` (writes the default the first time), makes or loads the certificate, opens `users.json` and `audit.jsonl`.
3. With no accounts, writes a one-time setup code to `setup-code.txt` and deletes it once the first admin exists.
4. Listens with TLS on `addr` (its port replaced by `-port` when given), writes `server-info.json` (version, port, fingerprint, start time; nothing secret), then runs until Windows, systemd (SIGTERM) or Ctrl+C stops it. Progress, and `server.json`'s `Notes`, go to `fanar.log`. After a restore, a service (or the Docker image) exits with code 1 so Windows, systemd (`Restart=on-failure`) or Docker's restart policy starts it again. The setup-code log line names the right way to see it for each (`service.Hint`).

`fanar user ...` calls `service.AsDataOwner` first, so on Linux `sudo fanar user reset NAME` writes `users.json` as the fanar account.

## fanar setup-info

Reads `server-info.json`, `users.json` and `setup-code.txt` in the data folder (waiting up to 20 s for a server that is just starting) and the server's names from `https.OwnNames`. Only administrators can read that folder: without the rights, on Windows it starts itself again with the "runas" verb (UAC) and `-elevated`, so it never loops; elsewhere it says to use sudo. On Linux, `fanar-server info` (packaging/linux) runs it with sudo's rights. `-window` shows a message box (the Start menu item "Fanar server setup"), which Ctrl+C copies. Never show the setup code to anyone the data folder doesn't already trust.

## How to change it

- A new feature: build it in its own folder, then create it in `start` and pass it to `server.NewServer` through `Options`.
- Keep these files to wiring. Logic belongs in a feature folder.

## Gotchas

- PC mode binds to 127.0.0.1 only. Never make the PC-mode window reachable from another PC; that is what server mode is for.
