package ldap

import (
	"crypto/x509"
	"encoding/pem"
	"errors"
	"net"
	"regexp"
	"strings"

	"fanar/internal/secrets"
)

// Modes. Both use TLS; there is no plain LDAP.
const (
	ModeLDAPS    = "ldaps"
	ModeStartTLS = "starttls"
)

// Roles, as in internal/auth.
const (
	Admin    = "admin"
	Operator = "operator"
	Viewer   = "viewer"
)

// Config is the directory part of users.json. BindPassword is sealed with
// internal/secrets and never leaves the server.
type Config struct {
	On           bool   `json:"on"`
	Host         string `json:"host"`
	Port         int    `json:"port"`
	Mode         string `json:"mode"`
	CA           string `json:"ca,omitempty"` // PEM of the authority that signed the domain controllers, if not in Windows
	BaseDN       string `json:"baseDN"`
	BindDN       string `json:"bindDN"`
	BindPassword string `json:"bindPassword,omitempty"`
	UserAttr     string `json:"userAttr"` // sAMAccountName for Active Directory
	Nested       bool   `json:"nested"`   // count groups inside groups (Active Directory only)
	AdminGroup   string `json:"adminGroup"`
	OperatorGrp  string `json:"operatorGroup"`
	ViewerGroup  string `json:"viewerGroup"`
}

var (
	hostRe = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)
	attrRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]{0,40}$`)
)

func okDN(s string) bool {
	return len(s) <= 512 && !strings.ContainsAny(s, "\x00\r\n") && (s == "" || strings.Contains(s, "="))
}

// Clean checks the settings and fills defaults. It returns a plain-English
// reason when something is wrong.
func (c *Config) Clean() error {
	t := strings.TrimSpace
	c.Host, c.BaseDN, c.BindDN, c.UserAttr = t(c.Host), t(c.BaseDN), t(c.BindDN), t(c.UserAttr)
	c.AdminGroup, c.OperatorGrp, c.ViewerGroup, c.CA = t(c.AdminGroup), t(c.OperatorGrp), t(c.ViewerGroup), t(c.CA)
	if c.Mode != ModeStartTLS {
		c.Mode = ModeLDAPS
	}
	if c.Port == 0 {
		c.Port = map[string]int{ModeLDAPS: 636, ModeStartTLS: 389}[c.Mode]
	}
	if c.UserAttr == "" {
		c.UserAttr = "sAMAccountName"
	}
	switch {
	case c.Host != "" && net.ParseIP(c.Host) == nil && !hostRe.MatchString(c.Host):
		return errors.New("Type the domain controller's name, such as dc1.corp.example.com, with no ldaps:// in front.")
	case c.Port < 1 || c.Port > 65535:
		return errors.New("The port is a number from 1 to 65535.")
	case !attrRe.MatchString(c.UserAttr):
		return errors.New("The name attribute is one word, such as sAMAccountName.")
	case !okDN(c.BaseDN) || !okDN(c.BindDN) || !okDN(c.AdminGroup) || !okDN(c.OperatorGrp) || !okDN(c.ViewerGroup):
		return errors.New("A DN looks like CN=Fanar Admins,OU=Groups,DC=corp,DC=example,DC=com.")
	case len(c.CA) > 64<<10:
		return errors.New("The certificate authority is too long.")
	}
	if c.CA != "" {
		blk, _ := pem.Decode([]byte(c.CA))
		if blk == nil || blk.Type != "CERTIFICATE" {
			return errors.New("Paste the authority's certificate in PEM form, starting with -----BEGIN CERTIFICATE-----.")
		}
		if _, err := x509.ParseCertificate(blk.Bytes); err != nil {
			return errors.New("That certificate could not be read.")
		}
	}
	if c.On {
		switch {
		case c.Host == "" || c.BaseDN == "" || c.BindDN == "":
			return errors.New("Fill in the server, the search base and the read-only account before turning it on.")
		case c.BindPassword == "":
			return errors.New("Type the read-only account's password before turning it on.")
		case c.AdminGroup == "" && c.OperatorGrp == "" && c.ViewerGroup == "":
			return errors.New("Choose at least one group, or nobody from the directory can sign in.")
		}
	}
	return nil
}

// Errors from Authenticate. The person signing in only ever sees Fanar's
// usual "wrong name, password or code"; these are for the audit log.
var (
	ErrWrongPassword = errors.New("wrong password in the directory")
	ErrNoUser        = errors.New("no such account in the directory")
	ErrNoGroup       = errors.New("not in a Fanar group in the directory")
	ErrTooMany       = errors.New("more than one directory account has that name")
)

// DownError is a directory Fanar could not reach, or that refused the
// read-only account. It is a fault to fix, not a wrong password.
type DownError struct{ Err error }

func (e *DownError) Error() string { return "the directory could not be used: " + e.Err.Error() }
func (e *DownError) Unwrap() error { return e.Err }

// Result is who signed in.
type Result struct {
	Name string // as the directory spells it
	DN   string
	Role string
}

// Short reduces DOMAIN\name and name@domain to name, which is what
// sAMAccountName holds.
func Short(name, attr string) string {
	name = strings.TrimSpace(name)
	if i := strings.LastIndex(name, `\`); i >= 0 {
		name = name[i+1:]
	}
	if strings.EqualFold(attr, "sAMAccountName") {
		if i := strings.Index(name, "@"); i >= 0 {
			name = name[:i]
		}
	}
	return name
}

// Authenticate checks name and password against the directory and returns
// the role its groups give.
func Authenticate(cfg Config, name, pw string) (Result, error) {
	if pw == "" { // an empty password would be an anonymous bind
		return Result{}, ErrWrongPassword
	}
	r, err := Lookup(cfg, name)
	if err != nil {
		return Result{}, err
	}
	k, err := dial(&cfg)
	if err != nil {
		return Result{}, &DownError{err}
	}
	defer k.close()
	if err := k.bind(r.DN, pw); err != nil {
		if errors.Is(err, errWrongPassword) {
			return Result{}, ErrWrongPassword
		}
		return Result{}, &DownError{err}
	}
	return r, nil
}

// Lookup finds the person and their role with the read-only account,
// without their password. The admin's "test" button uses it too.
func Lookup(cfg Config, name string) (Result, error) {
	name = Short(name, cfg.UserAttr)
	if name == "" || len(name) > 128 {
		return Result{}, ErrNoUser
	}
	k, err := serviceConn(&cfg)
	if err != nil {
		return Result{}, err
	}
	defer k.close()
	es, err := k.search(cfg.BaseDN, scopeSub, and(equal("objectClass", "user"), equal(cfg.UserAttr, name)), []string{cfg.UserAttr, "memberOf"}, 1)
	switch {
	case errors.Is(err, errTooMany):
		return Result{}, ErrTooMany
	case err != nil:
		return Result{}, &DownError{err}
	case len(es) == 0:
		return Result{}, ErrNoUser
	}
	e := es[0]
	r := Result{Name: name, DN: e.DN}
	if v := e.Attrs[lower(cfg.UserAttr)]; len(v) > 0 && v[0] != "" {
		r.Name = v[0]
	}
	member := map[string]bool{}
	for _, g := range e.Attrs["memberof"] {
		member[normDN(g)] = true
	}
	for _, g := range []struct{ dn, role string }{{cfg.AdminGroup, Admin}, {cfg.OperatorGrp, Operator}, {cfg.ViewerGroup, Viewer}} {
		if g.dn == "" {
			continue
		}
		in := member[normDN(g.dn)]
		if !in && cfg.Nested {
			found, err := k.search(e.DN, scopeBase, inChain("memberOf", g.dn), []string{"1.1"}, 1)
			if err != nil {
				return Result{}, &DownError{err}
			}
			in = len(found) == 1
		}
		if in {
			r.Role = g.role
			return r, nil
		}
	}
	return Result{}, ErrNoGroup
}

// Test signs in with the read-only account and nothing more.
func Test(cfg Config) error {
	k, err := serviceConn(&cfg)
	if err != nil {
		return err
	}
	k.close()
	return nil
}

func serviceConn(cfg *Config) (*conn, error) {
	pw, err := secrets.Open(cfg.BindPassword)
	if err != nil {
		return nil, &DownError{errors.New("the read-only account's password could not be opened on this server; type it again")}
	}
	k, err := dial(cfg)
	if err != nil {
		return nil, &DownError{err}
	}
	if err := k.bind(cfg.BindDN, pw); err != nil {
		k.close()
		if errors.Is(err, errWrongPassword) {
			err = errors.New("the directory refused the read-only account's name or password")
		}
		return nil, &DownError{err}
	}
	return k, nil
}

// normDN compares DNs loosely: case and spaces around , and = don't count.
func normDN(s string) string {
	var b strings.Builder
	for _, part := range strings.Split(s, ",") {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		k, v, _ := strings.Cut(part, "=")
		b.WriteString(lower(strings.TrimSpace(k)) + "=" + lower(strings.TrimSpace(v)))
	}
	return b.String()
}

func lower(s string) string { return strings.ToLower(s) }
