# Security

## Reporting a problem

Please report security problems privately, through GitHub's "Report a vulnerability" button on the Security tab of this repository, not in a public issue. Say what you found, how to reproduce it, and which version. You'll get an answer as soon as the maintainer can look at it.

## Supported versions

Only the newest release gets fixes.

## How Fanar is built to be safe

- In PC mode the window is served on 127.0.0.1 only, and the API refuses requests from other sites, other host names and HTML forms.
- In server mode Fanar answers only the office networks in `server.json`, over HTTPS (TLS 1.2 or newer), and everyone signs in with their own account: Argon2id password hashes, lockout after 5 wrong tries (local passwords, directory passwords, two-step codes and backup passphrases), blocking of an address after 20 wrong tries for any names, optional two-step login, CSRF tokens, secure cookies and session timeouts. Every sign-in and change goes to an audit log. The Windows service runs as LocalService, without admin rights.
- Fanar only reads from devices: ping, TCP connects, a web page's status, and SNMP GET and WALK. It never sends SNMP SET. The only time it signs in to a device is a configuration backup that an admin turned on for that device: over SSH, with a read-only login, typing only `show` commands, and only to a device whose SSH key matches the one saved at its first backup.
- Scans run only when you start them, on the subnet you type, at most a /20.
- Active Directory sign-in uses only LDAPS or StartTLS with the certificate checked, binds with a read-only account whose password is sealed with DPAPI, never sends an empty password, and builds search filters from bytes so a name can't change them. Fanar always keeps a local admin, so a directory that is down or wrong never locks everyone out.
- In server mode, the only page that answers without signing in is the helpdesk status page, and only after an admin turns it on. It shows map and device names and their states, nothing else.
- A backup of Fanar is encrypted with the admin's passphrase (Argon2id and AES-256-GCM). It holds every key Fanar keeps, so it is only as safe as that passphrase. Restores are checked before anything changes, and the old data is kept.
- The Telegram token, the Discord webhook, SNMP secrets and two-step login keys are kept in their own files in the data folder, readable only by Fanar's Windows account and sealed with Windows DPAPI, and are never shown in full in the window, written to the map, its backups, the event log or the audit log.
- Each release has a SHA-256 checksum, and `install.ps1` refuses a download that does not match.
- CI runs govulncheck and gitleaks on every pull request.

The threat model is in [AGENTS.md](AGENTS.md#threat-model).
