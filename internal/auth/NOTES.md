# auth

Stamp: 1.11.0

Fanar's own accounts for server mode. No HTTP here; `internal/server` calls it.

## Files

| File | Job |
|---|---|
| `auth.go` | Accounts in `users.json`, roles, lockout, rate limits, sessions, admin changes, your own password, setup code |
| `hash.go` | Argon2id: 19 MiB, 2 passes, 1 thread (OWASP's minimum), constant-time compare |
| `totp.go` | Two-step login (RFC 6238): 6 digits, 30 seconds, SHA-1, one step either side, no code twice |
| `lock.go` | The lock rules (`Policy`), wrong tries for names with no account, address blocks, and `Guard` for other secrets such as a backup passphrase |
| `directory.go` | The directory settings in `users.json` (`SetDirectory` seals the read-only password), and the admin's test |

## Interface

- `Open`, `NeedsSetup`, `SetSetupCode`, `Setup`, `Login`, `Check`, `Logout`, `Locked`
- Every failed `Login` is a `*LoginError`: its message is what the person sees; `Reason`, `Locked` and `Blocked` are for the audit log. `ErrBlocked` and `ErrDirDown` come back as they are.
- Locks: `LockPolicy`, `Blocks`, `Unblock`, `Guard`, `GuardFail`, `GuardOK`
- Directory: `Directory`, `SetDirectory`, `TryDirectory`
- `Rank(role)` for "at least this role" checks
- Admins: `List`, `Add`, `Update(id, Change)` (name, role, turned off, password, two-step, unlock, sign out), `Delete`, `Require2FA`, `ResetByName` (for `fanar user reset`)
- Your account: `ChangePassword`, `TOTPStart`, `TOTPConfirm`, `TOTPOff`

## The rules

| Rule | Value |
|---|---|
| Roles | admin (everything), operator (also the map and maintenance), viewer (look, and check now); `Rank` orders them. Old `"user"` accounts load as viewer |
| Password | 12 to 128 characters, not your name |
| Lock | 5 wrong passwords or codes in a row, for 15 minutes; settable 3 to 10 tries and 5 to 240 minutes. Names with no account lock the same way (in memory) |
| Address block | 20 wrong tries from one address for any names, for the lock time; settable 10 to 200. Loopback (the server itself) is never blocked |
| Rate limit | 10 sign-in tries at once per address, then 1 every 6 seconds |
| Session | random 32 bytes, stored hashed, ends after 30 minutes idle or 12 hours |
| Last admin | the last local admin that can sign in can't be removed, turned off or demoted. Directory admins don't count |
| Directory accounts | made at the first sign-in (`Source: "ldap"`, no hash); name and role follow the directory at every sign-in; can't be renamed, demoted or given a Fanar password. A local account with the same name always wins |

## How to change it

- Change a limit in the constants at the top of `auth.go`, here, in How Fanar works (`ui/add.js`) and in the Security card (`ui/account.js`).
- Tests use a fake clock (`a.now`), so lockouts and timeouts take no real time.

## Gotchas

- Sign-in errors all read the same, and an unknown name still runs a hash, so names can't be guessed.
- At most two Argon2id hashes run at once, because Fanar caps its memory at 96 MiB.
- `users.json` is reloaded when it changes on disk, so `fanar user reset` works while the service runs.
- TOTP keys are sealed with `internal/secrets`.
- A locked account or name is not sent to the directory, so Fanar doesn't use up the domain's own lockout.
- Wrong tries for names, addresses and guards live in memory: a restart forgets them. Account locks are in `users.json`, so `fanar user unlock` works while the service runs.
- A rename keeps the id, so sessions and the audit trail (`uid` in `audit.jsonl`) follow it.
