//go:build !windows

package secrets

import "errors"

// Linux and macOS have no DPAPI. The files are 0600, readable only by the
// account Fanar runs as.
const available = false

func protect([]byte) ([]byte, error)   { return nil, errors.New("no DPAPI here") }
func unprotect([]byte) ([]byte, error) { return nil, errors.New("no DPAPI here") }
