// Package auth is Fanar's own accounts for server mode: users with roles,
// Argon2id password hashes, lockout, per-address rate limits, sessions with
// CSRF tokens, and optional two-step login with an authenticator app. It has
// no HTTP code; internal/server calls it. See NOTES.md.
package auth
