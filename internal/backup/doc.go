// Package backup saves each chosen device's configuration every night over
// SSH, with a read-only login: FortiGate `show`, Cisco `show running-config`.
// Each version is encrypted on disk with AES-256-GCM under a key sealed with
// DPAPI, only kept when it changed, and compared line by line with the one
// before. Only admins can see them, and secrets are masked unless an admin
// downloads the file itself.
package backup
