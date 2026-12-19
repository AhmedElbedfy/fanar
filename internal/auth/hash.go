package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Argon2id settings: OWASP's minimum for Argon2id (19 MiB, 2 passes, 1
// thread). Fanar caps its own memory at 96 MiB, so at most two hashes run at
// once (see hashSlots).
const (
	argMem     = 19 * 1024
	argTime    = 2
	argThreads = 1
	argKeyLen  = 32
)

func hashPassword(pw string) string {
	salt := make([]byte, 16)
	rand.Read(salt)
	key := argon2.IDKey([]byte(pw), salt, argTime, argMem, argThreads, argKeyLen)
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argMem, argTime, argThreads, b64.EncodeToString(salt), b64.EncodeToString(key))
}

var errBadHash = errors.New("bad hash")

// checkPassword compares in constant time. It reads the settings from the
// hash, so hashes made with other settings still work.
func checkPassword(pw, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var mem, t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &mem, &t, &p); err != nil || mem == 0 || mem > 256*1024 || t == 0 || t > 10 || p == 0 {
		return false
	}
	b64 := base64.RawStdEncoding
	salt, err1 := b64.DecodeString(parts[4])
	want, err2 := b64.DecodeString(parts[5])
	if err1 != nil || err2 != nil || len(want) == 0 {
		return false
	}
	got := argon2.IDKey([]byte(pw), salt, t, mem, p, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}

// dummyHash is checked when the name is unknown, so a wrong name takes as
// long as a wrong password and names can't be guessed by timing.
var dummyHash = hashPassword("fanar-dummy-password-for-timing")
