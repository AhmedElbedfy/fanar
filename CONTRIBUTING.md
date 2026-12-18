# Contributing to Fanar

Thanks for helping. Fanar is small on purpose: a network monitor that one person can install in a minute and understand in an afternoon.

## Before you start

- Open an issue first for anything bigger than a small fix, so we can agree on the idea.
- Read [AGENTS.md](AGENTS.md). It is written for AI helpers, but it is also the quickest map of the code for people.

## Making a change

1. Fork, and make a branch from `main`.
2. Make the change in the feature's folder under `internal/` or in `ui/`.
3. Add or update tests next to the code.
4. Read that folder's `NOTES.md`, fix what changed, and set its `Stamp:` line to the next version.
5. Run:

   ```bash
   gofmt -l .
   go vet ./...
   go test ./...
   go run ./tools/notescheck
   ```

6. Open a pull request that says what changed, how to try it, and what you could not test (for example Windows, or a real device).

## Rules that keep Fanar safe

- No secrets in the repository, ever, not even in tests. Use made-up values that contain `TEST-not-a-real-`.
- Use only documentation addresses in examples and tests: 192.0.2.0/24, 198.51.100.0/24, 203.0.113.0/24.
- Fanar only reads from devices. No SNMP SET, no logins to devices.
- No new outside libraries without agreeing first.

To report a security problem, see [SECURITY.md](SECURITY.md) instead of opening an issue.
