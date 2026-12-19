# checks

Stamp: 1.6.0

One round of checks on one device: ping, TCP connects and a web page, all at the same time. It reports what answered and how fast. It does not decide up or down; `monitor` does.

## Files

| File | Job |
|---|---|
| `probe.go` | `Probe(device, timeout) []Part`, the TCP and web checks, and short error words (`no answer`, `refused`) |
| `cert.go` | `TLSCert`: opens TLS, reads the certificate's names and end date, closes. Used by `expiry` |
| `icmp_windows.go` | Ping through Windows' IcmpSendEcho, no admin rights needed |
| `icmp_other.go` | Ping on Linux and macOS with a raw socket (needs root or CAP_NET_RAW) |

## Interface

- `Probe(d core.Device, timeout) []Part`, where `Part` is one check's result.
- `Ping4(ip, timeout)`, also used by `discovery` to scan a subnet; `PingAddr(addr, timeout)` resolves a name first, for `isp`.
- `TLSCert(host, port, sni, timeout)` for `expiry`.

## How to change it

- A new kind of check: add a `xxxPart` function, call it from `Probe`, give it a `Kind` and a short `Name`, and add a test against a local server like `probe_test.go` does.
- Keep the error words short and plain; the window shows them as they are.

## Gotchas

- The web check skips certificate checks on purpose (device pages use self-signed certificates) and allows old ciphers for old printers and switches. It sends no credentials and reads only the status, so keep it that way.
- Ping is not tested in CI because it needs root on Linux.
