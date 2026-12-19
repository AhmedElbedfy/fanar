// Package service runs Fanar's server mode as a Windows service that starts
// on boot, under the low-privilege LocalService account, and installs and
// removes it. Other systems get a plain error for now, so Linux and Docker
// can be added later without changing the callers. See NOTES.md.
package service
