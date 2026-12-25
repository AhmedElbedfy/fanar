//go:build !linux

package service

// AsDataOwner does nothing outside Linux. On Windows the service's data
// folder is shared with Administrators, so an admin terminal can change it.
func AsDataOwner(string) error { return nil }
