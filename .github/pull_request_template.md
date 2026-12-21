## What changes

Before:

After:

## How to try it

## What you couldn't test

For example Windows, server mode, or a real device.

## Checklist

- [ ] `gofmt -l .` prints nothing, and `go vet ./...`, `go test ./...` and `node --test ui/pick.test.mjs` pass
- [ ] `NOTES.md` read and its `Stamp:` updated in every folder whose code changed (`go run ./tools/notescheck`)
- [ ] No secrets, real addresses, host names or company names in code, tests, examples or docs
- [ ] New input is checked in Go, and request bodies are size-limited
- [ ] README, How Fanar works and CHANGELOG updated where people will notice the change
