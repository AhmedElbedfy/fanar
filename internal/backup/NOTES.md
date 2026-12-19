# backup

Stamp: 1.8.0

Configuration backups over SSH: logins, the nightly run, encrypted versions, masking secrets, and comparing versions.

## Files

| File | Job |
|---|---|
| `backup.go` | `Manager`: `backup.json` (logins, devices, the file key), `Run`, `Night`, `Loop`, encrypted versions, `View`, `Versions`, `Text`, `Compare` |
| `ssh.go` | `fetch`: SSH with a terminal, the fixed commands for each kind, answering the pager, host key check |
| `text.go` | `Mask`, `normal` (what versions are compared by), `tidy` and `extract` (the configuration out of a session), `Diff` |

## Interface

- `New(path, dir)`, set `Report` (the engine's) and `Hour`, then `Sync(cfg)` on every saved map, and `Loop(stop)`.
- `SetLogin`, `SetDevice`, `Trust`, `Forget`, `Run(id, first)`, `View`, `Versions`, `Text(id, t, raw)`, `Compare`.
- Tests set `Fetch`; `backup_test.go` runs a fake FortiGate and a fake Cisco SSH server on 127.0.0.1.

## The rules (keep them)

- Only the commands in `commands` are ever typed, then `exit`. A new kind of device gets its own fixed list of read-only commands; never take a command from the window.
- The device's SSH key is pinned at the first backup, and only `Run(id, true)` (an admin's press) may pin one. A different key stops the backup before any login is sent.
- Each version is AES-256-GCM, with the device id and time as additional data, under a 32-byte key sealed with `secrets` in `backup.json`. Versions are written only when `normal` differs; 60 kept.
- `View` never contains a password or private key; `Public` is the public key, which is not secret.
- `Text(raw=false)` and `Compare` mask secrets. Only the raw download (admin, audited in `server`) gives them.

## Gotchas

- `Mask` errs on the side of hiding: a line with "key" or "secret" in a Cisco configuration loses its last word in the window. FortiGate settings are masked only when the setting's own name ends in password, secret, psk, key and the like, so `set keylife` stays.
- A FortiGate SNMP community is `set name` inside `config system snmp community`; `Mask` follows the config blocks for that.
- `extract` looks for `#config-version=` (FortiGate) or `Current configuration`/`version` (Cisco) and the last `end`. A login without rights prints an error instead, which gives "printed no configuration".
- Waiting is by silence and by the prompt coming back, so a slow device can take up to two minutes; a whole session is capped at three.
- On systems without DPAPI (tests, Linux builds) the key and logins are protected only by the file's 0600.
