// Package snapshot saves everything in Fanar's data folder to one file
// encrypted with a passphrase, and restores it: settings, accounts, keys,
// history, logs and configuration backups. The passphrase is stretched with
// Argon2id and the file sealed with AES-256-GCM, so a wrong passphrase or a
// changed byte is refused before anything is replaced.
//
// Keys that Fanar seals with DPAPI only open on the PC and Windows account
// that sealed them, so the file holds them opened (inside the encryption),
// and a restore seals them again for the account that runs Fanar there.
// That is what lets a backup move to a new server.
package snapshot
