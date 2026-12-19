package auth

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fanar/internal/secrets"
)

const pw = "correct horse battery"

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func newAuth(t *testing.T) (*Auth, *clock) {
	t.Helper()
	a, err := Open(filepath.Join(t.TempDir(), "users.json"))
	if err != nil {
		t.Fatal(err)
	}
	c := &clock{t: time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)}
	a.now = c.now
	if err := a.Add("ahmed", Admin, pw); err != nil {
		t.Fatal(err)
	}
	return a, c
}

func id(t *testing.T, a *Auth, name string) string {
	t.Helper()
	for _, v := range a.List() {
		if v.Name == name {
			return v.ID
		}
	}
	t.Fatalf("no %s", name)
	return ""
}

func TestHash(t *testing.T) {
	h := hashPassword(pw)
	if !strings.HasPrefix(h, "$argon2id$v=19$m=19456,t=2,p=1$") || strings.Contains(h, pw) {
		t.Errorf("hash %s", h)
	}
	if !checkPassword(pw, h) || checkPassword(pw+"x", h) || checkPassword(pw, "$argon2id$v=19$m=1,t=1,p=1$$") {
		t.Error("check is wrong")
	}
	if h == hashPassword(pw) {
		t.Error("no salt")
	}
}

func TestLoginAndSession(t *testing.T) {
	a, c := newAuth(t)
	if _, _, err := a.Login("ahmed", "wrong password!!", "", "192.0.2.1"); !errors.Is(err, ErrBadLogin) {
		t.Errorf("wrong password: %v", err)
	}
	if _, _, err := a.Login("nobody", pw, "", "192.0.2.1"); !errors.Is(err, ErrBadLogin) {
		t.Errorf("unknown name: %v", err)
	}
	tok, s, err := a.Login("AHMED", pw, "", "192.0.2.1")
	if err != nil || tok == "" || s.CSRF == "" {
		t.Fatalf("login: %v", err)
	}
	me, ok := a.Check(tok)
	if !ok || me.Name != "ahmed" || me.Role != Admin || me.CSRF != s.CSRF {
		t.Errorf("check: %+v %v", me, ok)
	}
	if _, ok := a.Check("forged"); ok {
		t.Error("a made-up cookie worked")
	}
	c.t = c.t.Add(IdleTimeout - time.Minute)
	if _, ok := a.Check(tok); !ok {
		t.Error("ended before the idle timeout")
	}
	c.t = c.t.Add(IdleTimeout + time.Minute)
	if _, ok := a.Check(tok); ok {
		t.Error("still signed in after the idle timeout")
	}
	tok, _, _ = a.Login("ahmed", pw, "", "192.0.2.2")
	for range 12*4 + 1 { // keep it busy for over 12 hours
		c.t = c.t.Add(15 * time.Minute)
		a.Check(tok)
	}
	if _, ok := a.Check(tok); ok {
		t.Error("still signed in after 12 hours")
	}
	tok, _, _ = a.Login("ahmed", pw, "", "192.0.2.3")
	a.Logout(tok)
	if _, ok := a.Check(tok); ok {
		t.Error("still signed in after signing out")
	}
}

func TestLockout(t *testing.T) {
	a, c := newAuth(t)
	for i := range MaxFails {
		a.Login("ahmed", "wrong password!!", "", "192.0.2."+string(rune('1'+i)))
	}
	if !a.Locked("ahmed") {
		t.Fatal("not locked after 5 wrong tries")
	}
	if _, _, err := a.Login("ahmed", pw, "", "192.0.2.9"); !errors.Is(err, ErrBadLogin) {
		t.Errorf("locked account signed in: %v", err)
	}
	c.t = c.t.Add(LockFor + time.Second)
	if _, _, err := a.Login("ahmed", pw, "", "192.0.2.9"); err != nil {
		t.Errorf("after the lock: %v", err)
	}
	// an admin can unlock early
	for range MaxFails {
		a.Login("ahmed", "wrong password!!", "", "198.51.100.1")
		c.t = c.t.Add(10 * time.Second)
	}
	a.Update(id(t, a, "ahmed"), Change{Unlock: true})
	if a.Locked("ahmed") {
		t.Error("unlock did not work")
	}
}

func TestRateLimitPerAddress(t *testing.T) {
	a, c := newAuth(t)
	names := []string{"ahmed", "junior", "third", "fourth"} // spread tries, so no account locks
	for _, n := range names[1:] {
		a.Add(n, Viewer, pw)
	}
	var slow int
	for i := range 20 {
		name := names[i%4]
		if _, _, err := a.Login(name, "wrong password!!"+name, "", "203.0.113.7"); err == ErrSlowDown {
			slow++
		}
	}
	if slow == 0 {
		t.Error("20 quick tries from one address were all allowed")
	}
	if _, _, err := a.Login("junior", pw, "", "203.0.113.8"); err != nil {
		t.Errorf("another address was slowed too: %v", err)
	}
	c.t = c.t.Add(time.Minute)
	if _, _, err := a.Login("ahmed", pw, "", "203.0.113.7"); err != nil {
		t.Errorf("still slowed after a minute: %v", err)
	}
}

func TestTwoStep(t *testing.T) {
	a, c := newAuth(t)
	uid := id(t, a, "ahmed")
	secret, uri, err := a.TOTPStart(uid)
	if err != nil || !strings.Contains(uri, "secret="+secret) || !strings.HasPrefix(uri, "otpauth://totp/Fanar:ahmed?") {
		t.Fatalf("start: %s %v", uri, err)
	}
	if a.List()[0].TwoStep {
		t.Error("on before it was confirmed")
	}
	if err := a.TOTPConfirm(uid, "000000"); err != ErrBadCode && totpCode(secret, c.t.Unix()/30) != "000000" {
		t.Errorf("wrong code confirmed: %v", err)
	}
	code := totpCode(secret, c.t.Unix()/30)
	if err := a.TOTPConfirm(uid, code); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(a.path)
	if strings.Contains(string(b), secret) && secrets.Available() {
		t.Error("the secret is in users.json unsealed")
	}
	if _, _, err := a.Login("ahmed", pw, "", "192.0.2.1"); err != ErrNeedCode {
		t.Errorf("no code: %v", err)
	}
	if _, _, err := a.Login("ahmed", pw, code, "192.0.2.1"); !errors.Is(err, ErrBadLogin) {
		t.Errorf("the code used to confirm worked again: %v", err)
	}
	c.t = c.t.Add(30 * time.Second)
	code = totpCode(secret, c.t.Unix()/30)
	if _, _, err := a.Login("ahmed", pw, code, "192.0.2.1"); err != nil {
		t.Errorf("right code: %v", err)
	}
	if _, _, err := a.Login("ahmed", pw, code, "192.0.2.1"); !errors.Is(err, ErrBadLogin) {
		t.Errorf("same code twice: %v", err)
	}
	// An admin resets it for a lost phone.
	a.Update(uid, Change{ResetTOTP: true})
	if _, _, err := a.Login("ahmed", pw, "", "192.0.2.1"); err != nil {
		t.Errorf("after reset: %v", err)
	}
}

func TestRFC6238(t *testing.T) {
	// RFC 6238 appendix B, SHA-1, last 6 digits.
	secret := b32.EncodeToString([]byte("12345678901234567890"))
	for _, c := range []struct {
		t    int64
		want string
	}{{59, "287082"}, {1111111109, "081804"}, {1234567890, "005924"}, {2000000000, "279037"}} {
		if got := totpCode(secret, c.t/30); got != c.want {
			t.Errorf("at %d: %s, want %s", c.t, got, c.want)
		}
	}
}

func TestRequire2FA(t *testing.T) {
	a, _ := newAuth(t)
	on := true
	a.Require2FA(&on)
	tok, _, _ := a.Login("ahmed", pw, "", "192.0.2.1")
	if me, _ := a.Check(tok); !me.MustEnroll {
		t.Error("not asked to set up two-step login")
	}
	if err := a.TOTPOff(id(t, a, "ahmed"), pw); err == nil {
		t.Error("turned off while required")
	}
}

func TestLastAdminStays(t *testing.T) {
	a, _ := newAuth(t)
	uid := id(t, a, "ahmed")
	if _, err := a.Delete(uid); err != ErrLastAdmin {
		t.Errorf("delete: %v", err)
	}
	if _, err := a.Update(uid, Change{Role: Viewer}); err != ErrLastAdmin {
		t.Errorf("demote: %v", err)
	}
	a.Add("second", Admin, pw)
	if _, err := a.Update(uid, Change{Role: Viewer}); err != nil {
		t.Errorf("demote with another admin: %v", err)
	}
}

func TestDeleteSignsOut(t *testing.T) {
	a, _ := newAuth(t)
	a.Add("junior", Viewer, pw)
	tok, _, _ := a.Login("junior", pw, "", "192.0.2.1")
	if _, err := a.Delete(id(t, a, "junior")); err != nil {
		t.Fatal(err)
	}
	if _, ok := a.Check(tok); ok {
		t.Error("deleted account still signed in")
	}
}

func TestPasswordRules(t *testing.T) {
	a, _ := newAuth(t)
	for _, bad := range []string{"short", "junior-is-my-password", strings.Repeat("x", 200)} {
		if err := a.Add("junior", Viewer, bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	if err := a.Add("ahmed", Viewer, pw); err != ErrNameTaken {
		t.Errorf("same name: %v", err)
	}
	if err := a.Add("bad name!", Viewer, pw); err == nil {
		t.Error("accepted a bad name")
	}
}

func TestChangePasswordAndReset(t *testing.T) {
	a, _ := newAuth(t)
	tok, _, _ := a.Login("ahmed", pw, "", "192.0.2.1")
	other, _, _ := a.Login("ahmed", pw, "", "192.0.2.2")
	if err := a.ChangePassword(tok, "not my password", "a brand new password"); err != ErrWrongOld {
		t.Errorf("wrong old: %v", err)
	}
	if err := a.ChangePassword(tok, pw, "a brand new password"); err != nil {
		t.Fatal(err)
	}
	if _, ok := a.Check(tok); !ok {
		t.Error("this session ended")
	}
	if _, ok := a.Check(other); ok {
		t.Error("other session still works after a password change")
	}
	temp, err := a.ResetByName("ahmed", true)
	if err != nil || len(temp) < MinPassword {
		t.Fatalf("reset: %q %v", temp, err)
	}
	if _, ok := a.Check(tok); ok {
		t.Error("still signed in after a reset")
	}
	tok, _, err = a.Login("ahmed", temp, "", "192.0.2.1")
	if me, _ := a.Check(tok); err != nil || !me.MustChange {
		t.Errorf("temporary password: %v %+v", err, me)
	}
}

func TestSetupCode(t *testing.T) {
	a, err := Open(filepath.Join(t.TempDir(), "users.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !a.NeedsSetup() {
		t.Fatal("no accounts, but no setup")
	}
	if err := a.Setup("anything", "ahmed", pw, "192.0.2.1"); err != ErrBadSetup {
		t.Errorf("no code set: %v", err)
	}
	a.SetSetupCode("ABCD-1234")
	if err := a.Setup("WRONG", "ahmed", pw, "192.0.2.1"); err != ErrBadSetup {
		t.Errorf("wrong code: %v", err)
	}
	if err := a.Setup("ABCD-1234", "ahmed", pw, "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	if err := a.Setup("ABCD-1234", "mallory", pw, "192.0.2.1"); err != ErrSetupDone {
		t.Errorf("second setup: %v", err)
	}
	if l := a.List(); len(l) != 1 || l[0].Role != Admin {
		t.Errorf("accounts %+v", l)
	}
}

func TestFileHoldsNoPasswords(t *testing.T) {
	a, _ := newAuth(t)
	b, _ := os.ReadFile(a.path)
	if strings.Contains(string(b), pw) {
		t.Error("password in users.json")
	}
	v, _ := json.Marshal(a.List())
	if strings.Contains(string(v), "argon2") || strings.Contains(string(v), "hash") {
		t.Errorf("the list shows the hash: %s", v)
	}
	if fi, _ := os.Stat(a.path); os.PathSeparator == '/' && fi.Mode().Perm()&0o077 != 0 {
		t.Errorf("users.json is %v", fi.Mode().Perm())
	}
}

func TestChangedOnDiskIsReloaded(t *testing.T) {
	a, _ := newAuth(t)
	b, _ := Open(a.path) // "fanar user reset" on the server, another process
	b.now = a.now
	temp, err := b.ResetByName("ahmed", false)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	os.Chtimes(a.path, time.Now(), time.Now().Add(time.Second)) // some file systems keep coarse times
	if _, _, err := a.Login("ahmed", temp, "", "192.0.2.1"); err != nil {
		t.Errorf("the running Fanar did not see the reset: %v", err)
	}
	_ = errors.New
}

func TestRoles(t *testing.T) {
	a, _ := newAuth(t)
	if err := a.Add("op", Operator, pw); err != nil {
		t.Fatal(err)
	}
	if err := a.Add("x", "user", pw); err == nil {
		t.Error("accepted the old role name for a new account")
	}
	did, err := a.Update(id(t, a, "op"), Change{Role: Viewer})
	if err != nil || did != "op: role operator to viewer" {
		t.Errorf("%q %v", did, err)
	}
	if _, err := a.Update(id(t, a, "op"), Change{Role: "root"}); err == nil {
		t.Error("accepted a made-up role")
	}
	if !(Rank(Admin) > Rank(Operator) && Rank(Operator) > Rank(Viewer) && Rank("") == 0) {
		t.Error("ranks out of order")
	}
}

// Accounts saved as "user" before the roles were split load as viewers.
func TestOldUserRoleLoadsAsViewer(t *testing.T) {
	p := filepath.Join(t.TempDir(), "users.json")
	os.WriteFile(p, []byte(`{"users":[{"id":"a1","name":"old","role":"user","hash":"x","created":1}]}`), 0o600)
	a, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	if l := a.List(); len(l) != 1 || l[0].Role != Viewer {
		t.Errorf("got %+v", l)
	}
}
