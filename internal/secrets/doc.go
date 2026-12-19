// Package secrets seals small secrets before they are written to the data
// folder. On Windows it uses DPAPI, so only the same Windows account on the
// same PC can open them. Elsewhere it stores them as they are and relies on
// the file's permissions. See NOTES.md.
package secrets
