package ldap_test

import (
	"errors"
	"slices"
	"testing"

	"fanar/internal/ldap"
	"fanar/internal/ldap/ldaptest"
)

const (
	base     = "DC=corp,DC=example,DC=com"
	svcDN    = "CN=fanar-read,OU=Service,DC=corp,DC=example,DC=com"
	svcPW    = "TEST-not-a-real-bind-password"
	admins   = "CN=Fanar Admins,OU=Groups,DC=corp,DC=example,DC=com"
	ops      = "CN=Fanar Operators,OU=Groups,DC=corp,DC=example,DC=com"
	helpdesk = "CN=Helpdesk,OU=Groups,DC=corp,DC=example,DC=com"
	aliceDN  = "CN=Alice,OU=Staff,DC=corp,DC=example,DC=com"
)

func fake(t *testing.T, startTLS bool) (*ldaptest.Server, ldap.Config) {
	t.Helper()
	s, err := ldaptest.Start(startTLS, svcDN, svcPW)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	s.Add(ldaptest.Person{DN: aliceDN, Name: "alice", Password: "TEST-not-a-real-alice-pw", Groups: []string{admins}})
	s.Add(ldaptest.Person{DN: "CN=Bob,OU=Staff,DC=corp,DC=example,DC=com", Name: "bob", Password: "TEST-not-a-real-bob-pw", Groups: []string{helpdesk}})
	s.Add(ldaptest.Person{DN: "CN=Carol,OU=Staff,DC=corp,DC=example,DC=com", Name: "carol", Password: "TEST-not-a-real-carol-pw"})
	s.Nest(helpdesk, ops) // Helpdesk is inside Fanar Operators
	mode := ldap.ModeLDAPS
	if startTLS {
		mode = ldap.ModeStartTLS
	}
	c := ldap.Config{On: true, Host: s.Host, Port: s.Port, Mode: mode, CA: s.CA, BaseDN: base, BindDN: svcDN, BindPassword: svcPW, Nested: true, AdminGroup: admins, OperatorGrp: ops}
	if err := c.Clean(); err != nil {
		t.Fatal(err)
	}
	return s, c
}

func TestBER(t *testing.T) {
	for _, n := range []int{0, 1, 127, 128, 255, 256, 300, 65535, 1 << 20, -1, -128, -129} {
		p, rest, err := ldap.Parse(ldap.Int(n).Bytes())
		if err != nil || len(rest) != 0 || p.IntValue() != n {
			t.Fatalf("%d: got %d %v", n, p.IntValue(), err)
		}
	}
	long := ldap.Octets(string(make([]byte, 70000)))
	if p, _, err := ldap.Parse(long.Bytes()); err != nil || len(p.Value) != 70000 {
		t.Fatal("long octets", err)
	}
	for _, bad := range [][]byte{{0x30}, {0x30, 0x80, 0, 0}, {0x30, 0x05, 1}, {0x1f, 1, 1}, {0x30, 0x85, 1, 1, 1, 1, 1}} {
		if _, _, err := ldap.Parse(bad); err == nil {
			t.Fatalf("%x read", bad)
		}
	}
	deep := ldap.Octets("x")
	for range 40 {
		deep = ldap.Seq(deep)
	}
	if _, _, err := ldap.Parse(deep.Bytes()); err == nil {
		t.Fatal("40 levels deep read")
	}
}

func TestSignIn(t *testing.T) {
	for _, startTLS := range []bool{false, true} {
		s, c := fake(t, startTLS)
		r, err := ldap.Authenticate(c, "alice", "TEST-not-a-real-alice-pw")
		if err != nil || r.Role != ldap.Admin || r.Name != "alice" || r.DN != aliceDN {
			t.Fatalf("alice: %+v %v", r, err)
		}
		for _, n := range []string{`CORP\alice`, "alice@corp.example.com", "ALICE"} {
			if _, err := ldap.Authenticate(c, n, "TEST-not-a-real-alice-pw"); err != nil {
				t.Fatalf("%s: %v", n, err)
			}
		}
		if r, err := ldap.Authenticate(c, "bob", "TEST-not-a-real-bob-pw"); err != nil || r.Role != ldap.Operator {
			t.Fatalf("bob through the nested group: %+v %v", r, err)
		}
		if _, err := ldap.Authenticate(c, "alice", "wrong-password-here"); !errors.Is(err, ldap.ErrWrongPassword) {
			t.Fatal("wrong password:", err)
		}
		if _, err := ldap.Authenticate(c, "carol", "TEST-not-a-real-carol-pw"); !errors.Is(err, ldap.ErrNoGroup) {
			t.Fatal("no group:", err)
		}
		if _, err := ldap.Authenticate(c, "nobody", "whatever-password"); !errors.Is(err, ldap.ErrNoUser) {
			t.Fatal("no user:", err)
		}
		for _, n := range []string{"*", "a*", "alice)(objectClass=*", ""} {
			if _, err := ldap.Authenticate(c, n, "TEST-not-a-real-alice-pw"); !errors.Is(err, ldap.ErrNoUser) {
				t.Fatalf("%q matched someone: %v", n, err)
			}
		}
		before := len(s.Binds())
		if _, err := ldap.Authenticate(c, "alice", ""); !errors.Is(err, ldap.ErrWrongPassword) {
			t.Fatal("empty password:", err)
		}
		if len(s.Binds()) != before {
			t.Fatal("an empty password reached the directory")
		}
	}
}

func TestNestedOff(t *testing.T) {
	_, c := fake(t, false)
	c.Nested = false
	if _, err := ldap.Authenticate(c, "bob", "TEST-not-a-real-bob-pw"); !errors.Is(err, ldap.ErrNoGroup) {
		t.Fatal("nested group counted while off:", err)
	}
}

func TestCertificateChecked(t *testing.T) {
	for _, startTLS := range []bool{false, true} {
		s, c := fake(t, startTLS)
		c.CA = ""
		var down *ldap.DownError
		if _, err := ldap.Authenticate(c, "alice", "TEST-not-a-real-alice-pw"); !errors.As(err, &down) {
			t.Fatal("an unknown certificate was accepted:", err)
		}
		if slices.Contains(s.Binds(), aliceDN) || slices.Contains(s.Binds(), svcDN) {
			t.Fatal("a password went over an unchecked connection")
		}
	}
}

func TestServiceAccount(t *testing.T) {
	_, c := fake(t, false)
	if err := ldap.Test(c); err != nil {
		t.Fatal(err)
	}
	c.BindPassword = "TEST-not-a-real-wrong"
	var down *ldap.DownError
	if err := ldap.Test(c); !errors.As(err, &down) {
		t.Fatal("wrong service password:", err)
	}
	if _, err := ldap.Authenticate(c, "alice", "TEST-not-a-real-alice-pw"); !errors.As(err, &down) {
		t.Fatal("sign-in with a broken service account:", err)
	}
}

func TestTwoWithOneName(t *testing.T) {
	s, c := fake(t, false)
	s.Add(ldaptest.Person{DN: "CN=Alice Two,OU=Staff,DC=corp,DC=example,DC=com", Name: "alice", Password: "TEST-not-a-real-x", Groups: []string{admins}})
	if _, err := ldap.Authenticate(c, "alice", "TEST-not-a-real-alice-pw"); !errors.Is(err, ldap.ErrTooMany) {
		t.Fatal("two accounts with one name:", err)
	}
}

func TestClean(t *testing.T) {
	good := ldap.Config{Host: "dc1.corp.example.com", BaseDN: base, BindDN: svcDN, BindPassword: "x", AdminGroup: admins, On: true}
	if err := good.Clean(); err != nil || good.Port != 636 || good.Mode != ldap.ModeLDAPS || good.UserAttr != "sAMAccountName" {
		t.Fatalf("%+v %v", good, err)
	}
	st := ldap.Config{Mode: ldap.ModeStartTLS}
	if st.Clean(); st.Port != 389 {
		t.Fatal("StartTLS port", st.Port)
	}
	plain := ldap.Config{Mode: "plain"}
	if plain.Clean(); plain.Mode != ldap.ModeLDAPS {
		t.Fatal("plain LDAP was kept")
	}
	for _, bad := range []ldap.Config{
		{Host: "ldaps://dc1.corp.example.com"},
		{Host: "dc1", Port: 70000},
		{UserAttr: "a b"},
		{BaseDN: "no equals sign"},
		{CA: "not a certificate"},
		{On: true, Host: "dc1"},
		{On: true, Host: "dc1", BaseDN: base, BindDN: svcDN},
		{On: true, Host: "dc1", BaseDN: base, BindDN: svcDN, BindPassword: "x"},
	} {
		if err := bad.Clean(); err == nil {
			t.Fatalf("%+v was accepted", bad)
		}
	}
}
