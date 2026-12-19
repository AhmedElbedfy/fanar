# secrets

Stamp: 1.5.0

Seals small secrets before they go into a file in the data folder: the Telegram token, the Discord webhook, SNMP communities and passwords, and two-step login keys.

## Files

| File | Job |
|---|---|
| `secrets.go` | `Seal`, `Open`, `Sealed`, `Available`, `ErrOtherAccount` |
| `dpapi_windows.go` | Windows DPAPI (CryptProtectData) for the current account, with Fanar's own entropy |
| `dpapi_other.go` | Linux and macOS: no sealing; the 0600 file permissions protect them |

## Interface

- `Seal(s) string` before writing; `Open(s) (string, error)` after reading.
- A sealed value starts with `dpapi:`. A value without it is plain and opens as it is, so files from older versions still load.

## How to change it

- Never remove the plain-value path; old files depend on it.
- A new kind of secret: seal it on save and open it on load in its own feature, like `alerts` and `snmp` do.

## Gotchas

- DPAPI ties a value to one Windows account on one PC. Moving the data folder from PC mode (your account) to the service (LocalService), or to another PC, makes sealed values unreadable: `Open` returns `ErrOtherAccount`, and the feature asks for the key again.
