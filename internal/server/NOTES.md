# server

Stamp: 1.4.0

The HTTP side: serves `ui/` and the JSON API the window uses, and nothing else.

## Files

| File | Job |
|---|---|
| `api.go` | `NewServer(Options)`, routes, the guard, state, live stream (SSE), history, saving the map, subnet scan |
| `snmp_api.go` | Routes for SNMP profiles, graphs and Draw the map for me |

## Interface

- `NewServer(Options{Engine, Host, Dir, Quit, Alerts, SNMP})`, then `Handler()`.

## The guard (keep it)

- Only the Host it listens on (`127.0.0.1:port` or `localhost:port`), so DNS rebinding fails.
- `Origin` must match, and `Sec-Fetch-Site` must be same-origin, so other web pages in the same browser cannot reach the API.
- Writes must be `application/json`, so a plain HTML form cannot post.
- Headers: CSP `default-src 'self'`, `frame-ancestors 'none'`, nosniff, no-referrer, no-store.
- Request bodies are size-limited with `http.MaxBytesReader`.

## How to change it

- A new route: decode with a size limit, validate, call the feature's method, and reply with `send` or `fail` (plain-English message). Add a test in `api_test.go`.
- Keep feature logic in the feature's folder. A handler should be a few lines.
