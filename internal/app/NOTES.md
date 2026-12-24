# app

Stamp: 1.15.0

Start-up and shut-down, and the commands. The only folder that knows all the others.

As a Windows service, an error that stops server mode is written to `fanar.log` in the data folder (nobody sees stderr), and `internal/service` puts it in the event log.

`openStore` finishes a restore that waits in the data folder (`snapshot.Apply`) before anything opens it; server mode writes that to the audit log.

## Files

| File | Job |
|---|---|
| `app.go` | `Run`: the commands, flags, the features every mode runs (`start`: engine, alerts, SNMP, ISP links, renewals, the Wazuh link, the weekly report, configuration backups (off with a reason if `backup.json` can't be opened), notes on outages; `shutdown`), and PC mode |
| `server.go` | Server mode (`serve`), the setup code for the first admin, `fanar service ...` and `fanar user list/unlock/reset` |
| `console_windows.go` | Lets the commands print in the terminal, since `fanar.exe` is a window app |

## Commands

```
fanar                               PC mode: this PC only, tray icon, no sign-in
fanar -server [-data DIR]           server mode in the foreground (any system)
fanar service install [-data DIR]   Windows: install and start the service (admin terminal)
fanar service uninstall|start|stop|status
fanar user list                     the accounts, their roles, and which are locked
fanar user unlock NAME              end a lock now (works while the service runs)
fanar user reset NAME [-totp]       new temporary password; -totp also removes two-step login
```

In PowerShell, add `| Out-Host` so it waits for the command and shows its output.

## What server mode does at start

1. Data folder: `-data`, or `%ProgramData%\Fanar` (`service.DefaultData`).
2. Reads `server.json` (writes the default the first time), makes or loads the certificate, opens `users.json` and `audit.jsonl`.
3. With no accounts, writes a one-time setup code to `setup-code.txt` and deletes it once the first admin exists.
4. Listens with TLS on `addr`, then runs until Windows (or Ctrl+C) stops it. Progress goes to `fanar.log`.

## How to change it

- A new feature: build it in its own folder, then create it in `start` and pass it to `server.NewServer` through `Options`.
- Keep these files to wiring. Logic belongs in a feature folder.

## Gotchas

- PC mode binds to 127.0.0.1 only. Never make the PC-mode window reachable from another PC; that is what server mode is for.
