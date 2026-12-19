# Security

## Reporting a problem

Please report security problems privately, through GitHub's "Report a vulnerability" button on the Security tab of this repository, not in a public issue. Say what you found, how to reproduce it, and which version. You'll get an answer as soon as the maintainer can look at it.

## Supported versions

Only the newest release gets fixes.

## How Fanar is built to be safe

- The window is served on 127.0.0.1 only, and the API refuses requests from other sites, other host names and HTML forms.
- Fanar only reads from devices: ping, TCP connects, a web page's status, and SNMP GET and WALK. It never sends SNMP SET and never signs in to a device.
- Scans run only when you start them, on the subnet you type, at most a /20.
- The Telegram token, the Discord webhook and SNMP secrets are kept in their own files in the data folder, readable only by your Windows user, and are never shown in full in the window, written to the map, its backups or the event log.
- Each release has a SHA-256 checksum, and `install.ps1` refuses a download that does not match.
- CI runs govulncheck and gitleaks on every pull request.

The threat model is in [AGENTS.md](AGENTS.md#threat-model).
