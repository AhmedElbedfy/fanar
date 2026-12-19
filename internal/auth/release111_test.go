package auth

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"fanar/internal/ldap"
)

func TestRenameAndManyAdmins(t *testing.T) {
	a, _ := newAuth(t)
	tok, _, err := a.Login("ahmed", pw, "", "192.0.2.1")
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Add("second", Admin, pw); err != nil {
		t.Fatal("a second admin:", err)
	}
	me := id(t, a, "ahmed")
	if _, err := a.Update(me, Change{Name: "Second"}); !errors.Is(err, ErrNameTaken) {
		t.Fatal("a taken name was given:", err)
	}
	if _, err := a.Update(me, Change{Name: "bad name!"}); err == nil {
		t.Fatal("a bad name was given")
	}
	did, err := a.Update(me, Change{Name: "netadmin"})
	if err != nil || did != "ahmed: renamed to netadmin" {
		t.Fatalf("rename: %q %v", did, err)
	}
	if v, ok := a.Check(tok); !ok || v.Name != "netadmin" || v.ID != me {
		t.Fatal("the session did not follow the rename", v, ok)
	}
	if _, _, err := a.Login("ahmed", pw, "", "192.0.2.1"); err == nil {
		t.Fatal("the old name still signs in")
	}
	if _, _, err := a.Login("netadmin", pw, "", "192.0.2.1"); err != nil {
		t.Fatal("the new name:", err)
	}
	if _, err := a.ResetByName("netadmin", false); err != nil {
		t.Fatal("console reset after a rename:", err)
	}
}

func TestLastLocalAdmin(t *testing.T) {
	a, _ := newAuth(t)
	me := id(t, a, "ahmed")
	off := true
	for _, ch := range []Change{{Role: Viewer}, {Disabled: &off}} {
		if _, err := a.Update(me, ch); !errors.Is(err, ErrLastAdmin) {
			t.Fatalf("%+v on the last admin: %v", ch, err)
		}
	}
	if _, err := a.Delete(me); !errors.Is(err, ErrLastAdmin) {
		t.Fatal("deleted the last admin:", err)
	}
	// An admin from the directory does not count: it can't sign in when the
	// directory is down.
	dirOn(t, a)
	if _, _, err := a.Login("alice", "TEST-not-a-real-alice", "", "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Delete(me); !errors.Is(err, ErrLastAdmin) {
		t.Fatal("a directory admin let the last local admin go:", err)
	}
	a.Add("second", Admin, pw)
	tok, _, _ := a.Login("ahmed", pw, "", "192.0.2.1")
	if did, err := a.Update(me, Change{Disabled: &off}); err != nil || did != "ahmed: turned off, signed out everywhere" {
		t.Fatalf("turn off with a second admin: %q %v", did, err)
	}
	if _, ok := a.Check(tok); ok {
		t.Fatal("a turned-off account kept its session")
	}
	if _, _, err := a.Login("ahmed", pw, "", "192.0.2.1"); !errors.Is(err, ErrBadLogin) {
		t.Fatal("a turned-off account signed in:", err)
	}
	if _, err := a.Update(id(t, a, "second"), Change{Role: Viewer}); !errors.Is(err, ErrLastAdmin) {
		t.Fatal("the last admin that can sign in was demoted:", err)
	}
	on := false
	a.Update(me, Change{Disabled: &on})
	if _, _, err := a.Login("ahmed", pw, "", "192.0.2.1"); err != nil {
		t.Fatal("turned on again:", err)
	}
}

// dirOn turns on a pretend directory: alice is an admin, bob an operator,
// carol is in no Fanar group, and "down" means it can't be reached.
func dirOn(t *testing.T, a *Auth) *int {
	t.Helper()
	calls := 0
	a.directory = func(c ldap.Config, name, pw string) (ldap.Result, error) {
		calls++
		name = ldap.Short(name, c.UserAttr)
		users := map[string]ldap.Result{"alice": {Name: "alice", Role: Admin}, "bob": {Name: "bob", Role: Operator}, "ahmed": {Name: "ahmed", Role: Admin}}
		switch {
		case c.Host == "down.example.com":
			return ldap.Result{}, &ldap.DownError{Err: errors.New("no route")}
		case name == "carol":
			return ldap.Result{}, ldap.ErrNoGroup
		case pw != "TEST-not-a-real-"+name:
			return ldap.Result{}, ldap.ErrWrongPassword
		}
		r, ok := users[name]
		if !ok {
			return ldap.Result{}, ldap.ErrNoUser
		}
		return r, nil
	}
	err := a.SetDirectory(ldap.Config{On: true, Host: "dc1.corp.example.com", BaseDN: "DC=corp,DC=example,DC=com", BindDN: "CN=fanar-read,DC=corp,DC=example,DC=com", BindPassword: "TEST-not-a-real-bind", AdminGroup: "CN=Fanar Admins,DC=corp,DC=example,DC=com"})
	if err != nil {
		t.Fatal(err)
	}
	return &calls
}

func TestDirectorySignIn(t *testing.T) {
	a, c := newAuth(t)
	calls := dirOn(t, a)
	if v := a.Directory(); !v.PasswordSet || v.BindPassword != "" {
		t.Fatal("the window sees the bind password", v)
	}
	tok, _, err := a.Login(`CORP\alice`, "TEST-not-a-real-alice", "", "192.0.2.1")
	if err != nil {
		t.Fatal(err)
	}
	v, _ := a.Check(tok)
	if v.Name != "alice" || v.Role != Admin || v.Source != FromDir {
		t.Fatalf("%+v", v)
	}
	if _, err := a.Update(v.ID, Change{Role: Viewer}); !errors.Is(err, ErrFromDir) {
		t.Fatal("a directory role was changed in Fanar:", err)
	}
	if _, err := a.Update(v.ID, Change{Name: "alice2"}); !errors.Is(err, ErrFromDir) {
		t.Fatal("a directory account was renamed:", err)
	}
	if _, err := a.ResetByName("alice", false); !errors.Is(err, ErrFromDir) {
		t.Fatal("a directory account got a Fanar password:", err)
	}
	// The local account wins over the directory, in any spelling.
	n := *calls
	for _, name := range []string{"ahmed", `CORP\ahmed`, "ahmed@corp.example.com"} {
		if _, _, err := a.Login(name, "TEST-not-a-real-ahmed", "", "192.0.2.2"); !errors.Is(err, ErrBadLogin) {
			t.Fatalf("%s from the directory took over the local account: %v", name, err)
		}
	}
	if *calls != n {
		t.Fatal("a local name was sent to the directory")
	}
	// Wrong passwords lock the directory account in Fanar, and once it is
	// locked the directory is not asked again.
	var last error
	for range MaxFails {
		_, _, last = a.Login("alice", "wrong-password-x", "", "198.51.100.1")
		c.t = c.t.Add(7 * time.Second)
	}
	var le *LoginError
	if !errors.As(last, &le) || !le.Locked || le.Reason != "directory: wrong password in the directory" {
		t.Fatalf("not locked: %+v", le)
	}
	n = *calls
	if _, _, err := a.Login("alice", "TEST-not-a-real-alice", "", "198.51.100.1"); !errors.Is(err, ErrBadLogin) || *calls != n {
		t.Fatal("a locked directory account signed in or reached the directory:", err)
	}
	// A name only in the directory, or nowhere, locks the same way.
	for range MaxFails {
		_, _, last = a.Login("bob", "wrong-password-x", "", "198.51.100.2")
		c.t = c.t.Add(7 * time.Second)
	}
	if !a.Locked("bob") {
		t.Fatal("a directory name with no account yet did not lock")
	}
	if _, _, err := a.Login("carol", "TEST-not-a-real-carol", "", "192.0.2.3"); !errors.As(err, &le) || le.Reason != "directory: not in a Fanar group in the directory" {
		t.Fatal("no group:", err)
	}
	// A directory that can't be reached is not a wrong password.
	d := a.Directory().Config
	d.Host = "down.example.com"
	if err := a.SetDirectory(d); err != nil {
		t.Fatal(err)
	}
	if _, _, err := a.Login("dave", "x-password-x", "", "192.0.2.4"); !errors.Is(err, ErrDirDown) {
		t.Fatal("down:", err)
	}
	if _, _, err := a.Login("ahmed", pw, "", "192.0.2.4"); err != nil {
		t.Fatal("the local admin can't sign in while the directory is down:", err)
	}
}

func TestLockPolicy(t *testing.T) {
	a, c := newAuth(t)
	p, err := a.LockPolicy(&Policy{MaxFails: 3, LockMinutes: 5, IPMaxFails: 1})
	if err != nil || p != (Policy{MaxFails: 3, LockMinutes: 5, IPMaxFails: 10}) {
		t.Fatalf("%+v %v", p, err)
	}
	if p, _ := a.LockPolicy(&Policy{MaxFails: 99, LockMinutes: 99999}); p.MaxFails != 10 || p.LockMinutes != 240 || p.IPMaxFails != IPMaxFails {
		t.Fatalf("not kept inside bounds: %+v", p)
	}
	a.LockPolicy(&Policy{MaxFails: 3, LockMinutes: 5})
	for i := range 3 {
		a.Login("ahmed", "wrong password!!", "", fmt.Sprintf("192.0.2.%d", i+1))
	}
	if !a.Locked("ahmed") {
		t.Fatal("not locked after 3")
	}
	c.t = c.t.Add(5*time.Minute + time.Second)
	if _, _, err := a.Login("ahmed", pw, "", "192.0.2.9"); err != nil {
		t.Fatal("after 5 minutes:", err)
	}
}

func TestAddressBlock(t *testing.T) {
	a, c := newAuth(t)
	var last error
	for i := range IPMaxFails {
		_, _, last = a.Login(fmt.Sprintf("guess%d", i%7), "wrong password!!", "", "203.0.113.5")
		c.t = c.t.Add(7 * time.Second)
	}
	var le *LoginError
	if !errors.As(last, &le) || !le.Blocked {
		t.Fatalf("not blocked after %d wrong tries: %v", IPMaxFails, last)
	}
	if _, _, err := a.Login("ahmed", pw, "", "203.0.113.5"); !errors.Is(err, ErrBlocked) {
		t.Fatal("a blocked address signed in:", err)
	}
	if b := a.Blocks(); len(b) != 1 || b[0].IP != "203.0.113.5" {
		t.Fatal(b)
	}
	if _, _, err := a.Login("ahmed", pw, "", "192.0.2.1"); err != nil {
		t.Fatal("another address was blocked too:", err)
	}
	if a.Unblock() < 1 || len(a.Blocks()) != 0 {
		t.Fatal("unblock")
	}
	if _, _, err := a.Login("ahmed", pw, "", "203.0.113.5"); err != nil {
		t.Fatal("after unblock:", err)
	}
	// The server's own console is never blocked.
	for i := range IPMaxFails + 5 {
		a.Login(fmt.Sprintf("guess%d", i%7), "wrong password!!", "", "127.0.0.1")
		c.t = c.t.Add(7 * time.Second)
	}
	if _, _, err := a.Login("ahmed", pw, "", "127.0.0.1"); err != nil {
		t.Fatal("the console was blocked:", err)
	}
}

func TestWrongCodesLock(t *testing.T) {
	a, c := newAuth(t)
	me := id(t, a, "ahmed")
	secret, _, _ := a.TOTPStart(me)
	code := totpCode(secret, c.t.Unix()/30)
	if err := a.TOTPConfirm(me, code); err != nil {
		t.Fatal(err)
	}
	for range MaxFails {
		a.Login("ahmed", pw, "000000", "192.0.2.1")
		c.t = c.t.Add(7 * time.Second)
	}
	if !a.Locked("ahmed") {
		t.Fatal("wrong two-step codes did not lock the account")
	}
}

func TestGuard(t *testing.T) {
	a, c := newAuth(t)
	for i := range MaxFails {
		if err := a.Guard("restore:x"); err != nil {
			t.Fatal("guarded too soon")
		}
		if locked := a.GuardFail("restore:x"); locked != (i == MaxFails-1) {
			t.Fatal("locked at", i)
		}
	}
	if !errors.Is(a.Guard("restore:x"), ErrGuarded) || a.Guard("restore:y") != nil {
		t.Fatal("guard")
	}
	c.t = c.t.Add(LockFor + time.Second)
	if a.Guard("restore:x") != nil {
		t.Fatal("still guarded after the lock time")
	}
}

func TestDummyPasswordSignsNobodyIn(t *testing.T) {
	a, _ := newAuth(t)
	if _, _, err := a.Login("nobody", "fanar-dummy-password-for-timing", "", "192.0.2.1"); !errors.Is(err, ErrBadLogin) {
		t.Fatal(err)
	}
}
