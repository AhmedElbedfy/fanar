# ldap

Stamp: 1.11.0

Active Directory (or any LDAP v3) sign-in for server mode. `internal/auth` calls it; it never writes to the directory.

## Files

| File | Job |
|---|---|
| `ber.go` | BER encode and decode: definite lengths only, at most 4 MB a message and 32 levels deep |
| `client.go` | One connection: LDAPS or StartTLS (TLS 1.2 or newer, certificate checked), bind, search, unbind; filters built as packets |
| `directory.go` | `Config` (the `ldap` part of `users.json`) and `Clean`, `Authenticate`, `Lookup` (for the test button), `Test`, `Short` |
| `ldaptest/` | A fake directory for tests: LDAPS or StartTLS on 127.0.0.1 with its own certificate, people, groups inside groups |

## How a sign-in goes

1. Connect over LDAPS, or plain LDAP then StartTLS. There is no way without TLS.
2. Bind as the read-only account (its password is sealed with `internal/secrets`).
3. Search under the base for `objectClass=user` and the name attribute (`sAMAccountName`) equal to the name, at most 1 result. `CORP\name` and `name@domain` are cut to `name`.
4. Role: the first of the admin, operator and viewer groups in the person's `memberOf`. With `nested`, Active Directory's rule `1.2.840.113556.1.4.1941` also finds groups inside groups. No group: no sign-in.
5. A new connection binds as the person with their password. An empty password is never sent, because most directories take it as an anonymous bind and say yes.

## Errors

`ErrWrongPassword`, `ErrNoUser`, `ErrNoGroup` and `ErrTooMany` are counted as wrong tries by `auth`. A `*DownError` (can't connect, certificate refused, read-only account refused) is not: the person sees that the directory could not be reached, and the audit log gets why.

## Gotchas

- Filter values go into the packet as bytes, so `*` or `)(` in a name match nothing; no escaping code is needed.
- `CA` is optional and public: the PEM of the company CA, when Windows doesn't trust the domain controllers already. There is no "skip certificate check".
- Active Directory sends search references for other partitions; they are skipped, not followed.
- The tests use only `ldaptest`. Never point them at a real directory.
