# auth

Stamp: 1.5.0 (2026-12-19)

Fanar's own accounts for server mode. No HTTP here; `internal/server` calls it.

## Files

| File | Job |
|---|---|
| `auth.go` | Accounts in `users.json`, roles, lockout, rate limits, sessions, admin changes, your own password, setup code |
| `hash.go` | Argon2id: 19 MiB, 2 passes, 1 thread (OWASP's minimum), constant-time compare |
| `totp.go` | Two-step login (RFC 6238): 6 digits, 30 seconds, SHA-1, one step either side, no code twice |

## Interface

- `Open`, `NeedsSetup`, `SetSetupCode`, `Setup`, `Login`, `Check`, `Logout`, `Locked`
- `Rank(role)` for "at least this role" checks
- Admins: `List`, `Add`, `Update(id, Change)`, `Delete`, `Require2FA`, `ResetByName` (for `fanar user reset`)
- Your account: `ChangePassword`, `TOTPStart`, `TOTPConfirm`, `TOTPOff`

## The rules

| Rule | Value |
|---|---|
| Roles | admin (everything), operator (also the map and maintenance), viewer (look, and check now); `Rank` orders them. Old `"user"` accounts load as viewer |
| Password | 12 to 128 characters, not your name |
| Lock | 5 wrong passwords or codes in a row, for 15 minutes |
| Rate limit | 10 sign-in tries at once per address, then 1 every 6 seconds |
| Session | random 32 bytes, stored hashed, ends after 30 minutes idle or 12 hours |
| Last admin | can't be removed or made a user |

## How to change it

- Change a limit in the constants at the top of `auth.go`, here, in How Fanar works (`ui/add.js`) and in the Security card (`ui/account.js`).
- Tests use a fake clock (`a.now`), so lockouts and timeouts take no real time.

## Gotchas

- Sign-in errors all read the same, and an unknown name still runs a hash, so names can't be guessed.
- At most two Argon2id hashes run at once, because Fanar caps its memory at 96 MiB.
- `users.json` is reloaded when it changes on disk, so `fanar user reset` works while the service runs.
- TOTP keys are sealed with `internal/secrets`.
