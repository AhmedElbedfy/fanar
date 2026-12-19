# snapshot

Stamp: 1.11.0

Backup and restore of Fanar itself: the whole data folder in one file, encrypted with a passphrase.

## Files

| File | Job |
|---|---|
| `snapshot.go` | `Export`, `Open` (decrypt and check), `Backup.Stage`, `Apply` (at start), the file format |

## The file

`FANARBK1`, Argon2id time, memory (KiB) and lanes, 16-byte salt, 12-byte nonce, then AES-256-GCM of a zip, with the header as additional data. The zip holds the data folder's files and `manifest.json` (Fanar's version, when, which PC, and where the opened keys were).

## The rules (keep them)

- In server mode a restore needs `HasAdmin`: a local admin that is not turned off (not one from the directory).
- Keys sealed with DPAPI are opened into the file (`Opened` lists file and JSON path) and sealed again by `Stage`. A key that won't open stays sealed and is counted in `Unsealed`.
- `Open` changes nothing on disk. It refuses a wrong passphrase or changed byte (GCM, `ErrWrongPassphrase`, which the server counts like a wrong password), names outside the data folder, files over 256 MB in all, a map that fails `Config.Clean`, and broken JSON.
- `Stage` writes to `restore-pending/` and writes `.ready` last; `Apply` applies only a stage with `.ready`, moves the current data to `before-restore-<time>/` first, and keeps the running audit log and `fanar.log`.
- `server` refuses, in server mode, a backup with no admin account, and audits every export and restore.

## How to change it

- A new file in the data folder is included without change here. A file that must never go in a backup goes in `skip`.
- A change to the format needs a new magic and a reader for the old one.

## Gotchas

- Tests replace `isSealed`, `open` and `seal`, since DPAPI exists only on Windows.
- Export holds the whole file in memory; 256 MB is the limit for that reason.
