package auth

import (
	"errors"

	"fanar/internal/ldap"
	"fanar/internal/secrets"
)

// DirView is the directory settings as the window sees them: everything but
// the read-only account's password.
type DirView struct {
	ldap.Config
	PasswordSet bool `json:"passwordSet"`
}

// Directory returns the directory settings without the password.
func (a *Auth) Directory() DirView {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refresh()
	c := a.f.LDAP
	set := c.BindPassword != ""
	c.BindPassword = ""
	return DirView{Config: c, PasswordSet: set}
}

// SetDirectory saves the directory settings. An empty password keeps the
// one already saved; a new one is sealed before it is written.
func (a *Auth) SetDirectory(c ldap.Config) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refresh()
	if c.BindPassword == "" {
		c.BindPassword = a.f.LDAP.BindPassword
	} else {
		if len(c.BindPassword) > 256 {
			return errors.New("That password is too long.")
		}
		c.BindPassword = secrets.Seal(c.BindPassword)
	}
	if err := c.Clean(); err != nil {
		return err
	}
	if c.On && a.localAdmins() == 0 {
		return ErrLastAdmin
	}
	a.f.LDAP = c
	return a.save()
}

// TryDirectory signs in to the directory with the read-only account and,
// when name is given, finds that person and the role their groups give,
// without their password. It is the admin's "test" button.
func (a *Auth) TryDirectory(name string) (ldap.Result, error) {
	a.mu.Lock()
	c := a.f.LDAP
	a.mu.Unlock()
	if err := c.Clean(); err != nil {
		return ldap.Result{}, err
	}
	if name == "" {
		return ldap.Result{}, ldap.Test(c)
	}
	return ldap.Lookup(c, name)
}
