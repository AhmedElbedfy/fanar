package secrets

import (
	"encoding/base64"
	"errors"
	"strings"
)

// prefix marks a value sealed with DPAPI. A value without it is plain text,
// as files from older versions hold, and is still read.
const prefix = "dpapi:"

// ErrOtherAccount means the value was sealed by another Windows account or
// on another PC, so it cannot be opened here. The person must enter it again.
var ErrOtherAccount = errors.New("this key was saved by another Windows account or on another PC, so it can't be read here. Enter it again")

// Seal returns s ready to write to a file. Empty stays empty.
func Seal(s string) string {
	if s == "" || !available {
		return s
	}
	b, err := protect([]byte(s))
	if err != nil {
		return s // the file's permissions still protect it
	}
	return prefix + base64.StdEncoding.EncodeToString(b)
}

// Open reverses Seal. A plain value comes back as it is.
func Open(s string) (string, error) {
	if !strings.HasPrefix(s, prefix) {
		return s, nil
	}
	if !available {
		return "", ErrOtherAccount
	}
	b, err := base64.StdEncoding.DecodeString(s[len(prefix):])
	if err != nil {
		return "", ErrOtherAccount
	}
	out, err := unprotect(b)
	if err != nil {
		return "", ErrOtherAccount
	}
	return string(out), nil
}

// Sealed reports whether s is sealed, for tests and the How it works page.
func Sealed(s string) bool { return strings.HasPrefix(s, prefix) }

// Available reports whether secrets are really sealed on this system.
func Available() bool { return available }
