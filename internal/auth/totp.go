package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// Two-step login with an authenticator app (RFC 6238): 6 digits, a new code
// every 30 seconds, SHA-1, which every authenticator app supports.

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

func newTOTPSecret() string {
	b := make([]byte, 20)
	rand.Read(b)
	return b32.EncodeToString(b)
}

func totpCode(secret string, step int64) string {
	key, err := b32.DecodeString(strings.ToUpper(secret))
	if err != nil {
		return ""
	}
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step))
	m := hmac.New(sha1.New, key)
	m.Write(msg[:])
	sum := m.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	v := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", v%1_000_000)
}

// totpCheck accepts the code for now, 30 seconds before or after, and only
// for a step later than last, so a code can't be used twice. It returns the
// step that matched.
func totpCheck(secret, code string, now time.Time, last int64) (int64, bool) {
	code = strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	if len(code) != 6 {
		return 0, false
	}
	step := now.Unix() / 30
	for _, s := range []int64{step - 1, step, step + 1} {
		if s > last && hmac.Equal([]byte(totpCode(secret, s)), []byte(code)) {
			return s, true
		}
	}
	return 0, false
}

// totpURI is what an authenticator app reads, typed in or as a QR code.
func totpURI(secret, user string) string {
	label := url.PathEscape("Fanar:" + user)
	return "otpauth://totp/" + label + "?secret=" + secret + "&issuer=Fanar&algorithm=SHA1&digits=6&period=30"
}
