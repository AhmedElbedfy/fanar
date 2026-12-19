# ldaptest

Stamp: 1.11.0

A fake LDAP directory for Fanar's tests, in `internal/ldap` and `internal/server`. Not used by `fanar.exe`.

- `Start(startTLS, bindDN, bindPW)` listens on 127.0.0.1 with a fresh self-signed certificate; trust it with the server's `CA`.
- `Add(Person)` and `Nest(group, parent)` fill it; `Binds()` lists the DNs that tried to bind, so a test can see that nothing was sent over an unchecked connection or with an empty password.
- It understands just what Fanar sends: bind (refused before TLS), search with `and`, equality on `objectClass` and `sAMAccountName`, the in-chain member-of rule, StartTLS and unbind.
