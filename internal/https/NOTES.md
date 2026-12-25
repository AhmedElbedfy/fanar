# https

Stamp: 1.16.0

What server mode needs to be reached safely: `server.json`, TLS settings and a certificate.

## Files

| File | Job |
|---|---|
| `https.go` | `Config` (`server.json`), `List`, `Default`, `Load`, `Allowed`, `HostAllowed`, `OwnNames`, `TLS`, the self-signed certificate |
| `name_windows.go`, `name_other.go` | `fullName`: the computer's full DNS name (Windows: `GetComputerNameEx`; elsewhere the CNAME of the host name) |

## server.json

```json
{
 "addr": ":8443",
 "allow": ["10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"],
 "hosts": [],
 "cert": "",
 "key": "",
 "syslog": "192.0.2.20:514"
}
```

- `allow` defaults to the private ranges. `0.0.0.0/0` is refused: server mode is for the office network only.
- `allow` and `hosts` are `List`: a JSON list, or one text value split at commas, semicolons and spaces (people write `"hosts": "fanar"` by hand). Anything else is an error.
- `hosts` empty means any host name. With names, `HostAllowed` also passes `OwnNames`: localhost, 127.0.0.1, ::1, the host name, its CNAME and full DNS name, and the addresses of the up network cards (no link-local). They are looked up on the first call, then again in the background once a minute, so DNS never blocks a request. They can't be a DNS rebinding name, so they are safe to allow.
- `Load` adds `Notes` (for `fanar.log`, never fatal): keys it doesn't know, and `cert`/`key` pointing at `dir/tls/fanar.crt` and `fanar.key`, which it clears so the self-signed certificate keeps being renewed.
- With no `cert` and `key`, Fanar makes an ECDSA P-256 certificate for the server's name and addresses, valid 825 days, in `tls/`, and makes a new one 30 days before it ends.

## How to change it

- TLS stays at 1.2 or newer with Go's default ciphers. Don't add old versions or ciphers.
- A new setting: add it to `Config` with a safe default in `Default`, check it in `check`, and document it here and in the README.

## Gotchas

- `Default` clones `defaultAllow`: `json.Unmarshal` reuses a slice's array, so a shared one was overwritten by a custom `allow`.
- The port: with the MSI, the service gets `-port SERVERPORT`, and `internal/app` replaces the port in `addr` with it.

- The fingerprint printed at start lets people check the browser's certificate warning.
