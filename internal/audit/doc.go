// Package audit records who did what in server mode: sign-ins, failures,
// lockouts, user changes and settings changes. It writes audit.jsonl in the
// data folder and, if set, sends each line to a syslog server. See NOTES.md.
package audit
