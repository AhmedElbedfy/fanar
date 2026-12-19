# https

Stamp: 1.5.0

What server mode needs to be reached safely: `server.json`, TLS settings and a certificate.

## Files

| File | Job |
|---|---|
| `https.go` | `Config` (`server.json`), `Default`, `Load`, `Allowed`, `TLS`, the self-signed certificate |

## server.json

```json
{
 "addr": ":8443",
 "allow": ["10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"],
 "hosts": ["fanar.corp.example"],
 "cert": "",
 "key": "",
 "syslog": "192.0.2.20:514"
}
```

- `allow` defaults to the private ranges. `0.0.0.0/0` is refused: server mode is for the office network only.
- `hosts` empty means any host name.
- With no `cert` and `key`, Fanar makes an ECDSA P-256 certificate for the server's name and addresses, valid 825 days, in `tls/`, and makes a new one 30 days before it ends.

## How to change it

- TLS stays at 1.2 or newer with Go's default ciphers. Don't add old versions or ciphers.
- A new setting: add it to `Config` with a safe default in `Default`, check it in `check`, and document it here and in the README.

## Gotchas

- The fingerprint printed at start lets people check the browser's certificate warning.
