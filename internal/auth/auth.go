package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"fanar/internal/core"
	"fanar/internal/ldap"
	"fanar/internal/secrets"
)

// Roles, from most to least. An admin can do everything. An operator can
// also edit the map and start or end maintenance. A viewer can look at the
// maps, the history and the alerts, and ask for a check now.
const (
	Admin    = "admin"
	Operator = "operator"
	Viewer   = "viewer"
)

// Rank orders the roles, so a check can ask "at least an operator".
func Rank(role string) int {
	switch role {
	case Admin:
		return 3
	case Operator:
		return 2
	case Viewer:
		return 1
	}
	return 0
}

// validRole is true for the three roles.
func validRole(r string) bool { return Rank(r) > 0 }

var errBadRole = errors.New("The role is admin, operator or viewer.")

// Limits. Change them here and in NOTES.md. MaxFails, LockFor and
// IPMaxFails are the defaults; an admin can change them (see lock.go).
const (
	MaxFails    = 5                // wrong passwords or codes in a row before a lock
	LockFor     = 15 * time.Minute // how long a lock lasts
	IPMaxFails  = 20               // wrong tries from one address, any names, before it is blocked
	IdleTimeout = 30 * time.Minute // a session ends after this long with no request
	MaxSession  = 12 * time.Hour   // and after this long in any case
	ipBurst     = 10               // sign-in tries per address at once...
	ipRefill    = 6 * time.Second  // ...then one more every 6 seconds
	MinPassword = 12
	MaxPassword = 128
)

// The errors a person may see. Sign-in failures all read the same, so they
// don't tell whether a name exists.
var (
	ErrBadLogin   = errors.New("Wrong name, password or code. Too many wrong tries lock the account for a while.")
	ErrBlocked    = errors.New("Too many wrong tries from this computer, so it is blocked for a while. An admin can unblock it in Settings.")
	ErrDirDown    = errors.New("Fanar could not reach the directory to check that password. Try again in a minute, or sign in with a local account.")
	ErrNeedCode   = errors.New("Enter the 6-digit code from your authenticator app.")
	ErrSlowDown   = errors.New("Too many tries from this computer. Wait a minute and try again.")
	ErrBadSetup   = errors.New("That setup code is not right. On the server, an administrator sees it in Start > Fanar server setup, or in setup-code.txt in Fanar's data folder.")
	ErrSetupDone  = errors.New("Fanar already has an admin. Sign in instead.")
	ErrLastAdmin  = errors.New("Fanar needs at least one local admin that can sign in, so this one can't be removed, turned off or given another role.")
	ErrFromDir    = errors.New("This account comes from the directory: its name and role follow the directory and its groups, and its password is changed there.")
	ErrNoUser     = errors.New("That user is gone.")
	ErrBadCode    = errors.New("That code is not right. Check the time on your phone and try the newest code.")
	ErrWrongOld   = errors.New("Your current password is not right.")
	ErrNameTaken  = errors.New("That name is taken.")
	errNoTOTPWait = errors.New("Start setting up the authenticator app first.")
)

var (
	nameRe     = regexp.MustCompile(`^[A-Za-z0-9._-]{2,40}$`)
	errBadName = errors.New("Use 2 to 40 letters, digits, dots, dashes or underscores for the name.")
)

// Account is one person, as saved in users.json.
type Account struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Role        string `json:"role"`
	Hash        string `json:"hash"`                  // Argon2id
	TOTP        string `json:"totp,omitempty"`        // sealed; set once confirmed
	TOTPPending string `json:"totpPending,omitempty"` // sealed; while setting up
	LastStep    int64  `json:"lastStep,omitempty"`    // last TOTP step used, so no code works twice
	Fails       int    `json:"fails,omitempty"`
	LockedUntil int64  `json:"lockedUntil,omitempty"`
	MustChange  bool   `json:"mustChange,omitempty"` // set by a password reset
	Created     int64  `json:"created"`
	LastLogin   int64  `json:"lastLogin,omitempty"`
	Source      string `json:"source,omitempty"`   // "" for a local account, "ldap" for one from the directory
	Disabled    bool   `json:"disabled,omitempty"` // can't sign in until an admin turns it on again
}

// FromDir is the Source of accounts made at their first sign-in with the
// directory. They have no password in Fanar.
const FromDir = "ldap"

// View is what the window may see of an account: no hash, no secret.
type View struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Role       string `json:"role"`
	TwoStep    bool   `json:"twoStep"`
	Locked     bool   `json:"locked"`
	MustChange bool   `json:"mustChange"`
	Created    int64  `json:"created"`
	LastLogin  int64  `json:"lastLogin"`
	Source     string `json:"source"`
	Disabled   bool   `json:"disabled"`
}

type file struct {
	Users      []Account   `json:"users"`
	Require2FA bool        `json:"require2FA"` // everyone must use an authenticator app
	Lock       Policy      `json:"lock"`       // when wrong tries lock an account or an address
	LDAP       ldap.Config `json:"ldap"`       // sign-in with the directory; its password is sealed
}

// Session is one signed-in browser.
type Session struct {
	UserID  string
	CSRF    string // sent back in X-CSRF-Token on every change
	Created time.Time
	Seen    time.Time
}

type bucket struct {
	tokens float64
	at     time.Time
}

// Auth holds the accounts and the sessions. Sessions live in memory, so a
// restart signs everyone out.
type Auth struct {
	mu        sync.Mutex
	path      string
	mtime     time.Time
	f         file
	sessions  map[string]*Session // key: SHA-256 of the cookie value
	ips       map[string]*bucket
	tries     map[string]*tries // wrong tries for names with no account, addresses, and restores
	setupCode string
	directory func(ldap.Config, string, string) (ldap.Result, error) // ldap.Authenticate; tests swap it
	hashSlots chan struct{}
	now       func() time.Time
}

// Open reads users.json at path, or starts with no accounts.
func Open(path string) (*Auth, error) {
	a := &Auth{path: path, sessions: map[string]*Session{}, ips: map[string]*bucket{}, tries: map[string]*tries{}, hashSlots: make(chan struct{}, 2), now: time.Now, directory: ldap.Authenticate}
	if err := a.load(); err != nil {
		return nil, err
	}
	return a, nil
}

func (a *Auth) load() error {
	st, err := os.Stat(a.path)
	if errors.Is(err, os.ErrNotExist) {
		a.f, a.mtime = file{}, time.Time{}
		return nil
	}
	if err != nil {
		return err
	}
	b, err := os.ReadFile(a.path)
	if err != nil {
		return err
	}
	var f file
	if err := json.Unmarshal(b, &f); err != nil {
		return errors.New("users.json could not be read: " + err.Error())
	}
	for i := range f.Users {
		if f.Users[i].Role == "user" { // the name for viewer before roles were split
			f.Users[i].Role = Viewer
		}
	}
	a.f, a.mtime = f, st.ModTime()
	return nil
}

// refresh reloads users.json when someone changed it outside Fanar, for
// example with "fanar user reset" while the service runs.
func (a *Auth) refresh() {
	if st, err := os.Stat(a.path); err == nil && !st.ModTime().Equal(a.mtime) {
		a.load()
	}
}

func (a *Auth) save() error {
	b, _ := json.MarshalIndent(a.f, "", " ")
	if err := core.WriteAtomic(a.path, b); err != nil {
		return err
	}
	if st, err := os.Stat(a.path); err == nil {
		a.mtime = st.ModTime()
	}
	return nil
}

func (a *Auth) find(id string) *Account {
	for i := range a.f.Users {
		if a.f.Users[i].ID == id {
			return &a.f.Users[i]
		}
	}
	return nil
}

func (a *Auth) byName(name string) *Account {
	for i := range a.f.Users {
		if strings.EqualFold(a.f.Users[i].Name, name) {
			return &a.f.Users[i]
		}
	}
	return nil
}

// localAdmins counts the local admins that can sign in. Fanar keeps at
// least one, so a directory that is down or wrong never locks everyone out.
func (a *Auth) localAdmins() int {
	n := 0
	for _, u := range a.f.Users {
		if u.Role == Admin && u.Source == "" && !u.Disabled {
			n++
		}
	}
	return n
}

// keeps is true when u is the last local admin that can sign in.
func (a *Auth) keeps(u *Account) bool {
	return u.Role == Admin && u.Source == "" && !u.Disabled && a.localAdmins() == 1
}

func randText(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func key(token string) string {
	s := sha256.Sum256([]byte(token))
	return hex.EncodeToString(s[:])
}

// hash runs Argon2id with at most two at a time, so a burst of sign-ins
// can't use all of Fanar's memory. Call it without the lock held.
func (a *Auth) hash(fn func()) {
	a.hashSlots <- struct{}{}
	defer func() { <-a.hashSlots }()
	fn()
}

// checkNewPassword returns a plain-English reason when a password is too weak.
func checkNewPassword(name, pw string) error {
	switch {
	case len([]rune(pw)) < MinPassword:
		return errors.New("Use at least 12 characters. A few words with spaces is easy to remember.")
	case len(pw) > MaxPassword:
		return errors.New("That password is too long. Use at most 128 characters.")
	case strings.EqualFold(strings.TrimSpace(pw), name), strings.Contains(strings.ToLower(pw), strings.ToLower(name)) && len(name) > 3:
		return errors.New("Don't use your name in your password.")
	}
	return nil
}

// ---------- First admin ----------

// SetSetupCode sets the one-time code that lets the first admin be created
// from the browser. app writes it to setup-code.txt for the person at the
// server to read.
func (a *Auth) SetSetupCode(code string) {
	a.mu.Lock()
	a.setupCode = code
	a.mu.Unlock()
}

// NeedsSetup is true while there are no accounts.
func (a *Auth) NeedsSetup() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refresh()
	return len(a.f.Users) == 0
}

// Setup creates the first admin, if code matches the setup code.
func (a *Auth) Setup(code, name, pw, ip string) error {
	if err := a.allow(ip); err != nil {
		return err
	}
	a.mu.Lock()
	a.refresh()
	if len(a.f.Users) > 0 {
		a.mu.Unlock()
		return ErrSetupDone
	}
	ok := a.setupCode != "" && subtle.ConstantTimeCompare([]byte(strings.TrimSpace(code)), []byte(a.setupCode)) == 1
	a.mu.Unlock()
	if !ok {
		return ErrBadSetup
	}
	return a.Add(name, Admin, pw)
}

// ---------- Sign in ----------

// allow is a per-address rate limit on sign-in tries. It returns ErrBlocked
// for an address with too many wrong tries, and ErrSlowDown when tries come
// too fast.
func (a *Auth) allow(ip string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	if a.blocked(ip, now) {
		return ErrBlocked
	}
	b := a.ips[ip]
	if b == nil {
		if len(a.ips) > 10000 { // forget old addresses
			a.ips = map[string]*bucket{}
		}
		b = &bucket{tokens: ipBurst, at: now}
		a.ips[ip] = b
	}
	b.tokens = min(ipBurst, b.tokens+now.Sub(b.at).Seconds()/ipRefill.Seconds())
	b.at = now
	if b.tokens < 1 {
		return ErrSlowDown
	}
	b.tokens--
	return nil
}

// Login checks a name, a password and, when the account uses one, a code.
// It returns the cookie value and the session. When the account needs a code
// and none was given, it returns ErrNeedCode and counts no failure. A name
// with no local account is checked with the directory, when it is on.
//
// Every failure is a *LoginError: the person sees its plain message, and the
// audit log gets its Reason and whether it just locked an account or
// blocked an address.
func (a *Auth) Login(name, pw, code, ip string) (string, *Session, error) {
	if err := a.allow(ip); err != nil {
		return "", nil, err
	}
	name = strings.TrimSpace(name)
	a.mu.Lock()
	a.refresh()
	dir := a.f.LDAP
	u := a.byName(name)
	if u == nil && dir.On {
		u = a.byName(ldap.Short(name, dir.UserAttr))
		if u != nil && u.Source == "" { // CORP\admin is never the local admin
			a.mu.Unlock()
			return a.badName(name, ip, "the name belongs to a local account")
		}
	}
	useDir := dir.On && (u == nil || u.Source == FromDir)
	hash, id, locked := dummyHash, "", false
	if u != nil {
		hash, id, locked = u.Hash, u.ID, u.LockedUntil > a.now().Unix()
	}
	nameKey := "name:" + strings.ToLower(ldap.Short(name, dir.UserAttr))
	if u == nil {
		locked = a.tooMany(nameKey, a.now())
	}
	a.mu.Unlock()

	good, reason := false, "wrong password"
	var res ldap.Result
	switch {
	case useDir && locked:
		reason = "locked" // the directory is not asked, so its own lockout is not used up
	case useDir:
		var err error
		res, err = a.directory(dir, name, pw)
		var down *ldap.DownError
		switch {
		case err == nil:
			good = true
		case errors.As(err, &down):
			return "", nil, &LoginError{Reason: "directory: " + down.Err.Error(), base: ErrDirDown}
		default:
			reason = "directory: " + err.Error()
		}
	default:
		switch {
		case u == nil:
			reason = "no such account"
		case u.Source == FromDir:
			hash, reason = dummyHash, "directory sign-in is off"
		}
		local := u != nil && u.Source == ""
		a.hash(func() { good = checkPassword(pw, hash) && local })
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	if useDir && good {
		v, err := a.fromDir(res, now)
		if err != nil {
			return "", nil, a.failName(nameKey, ip, now, err.Error())
		}
		id = v.ID
	}
	u = a.find(id)
	if u == nil {
		return "", nil, a.failName(nameKey, ip, now, reason)
	}
	if u.LockedUntil > now.Unix() {
		return "", nil, a.failIP(ip, now, &LoginError{Reason: "locked", base: ErrBadLogin})
	}
	if !good {
		return "", nil, a.failAccount(u, ip, now, reason)
	}
	if u.Disabled {
		return "", nil, a.failIP(ip, now, &LoginError{Reason: "account turned off", base: ErrBadLogin})
	}
	if u.TOTP != "" {
		if strings.TrimSpace(code) == "" {
			return "", nil, ErrNeedCode
		}
		secret, err := secrets.Open(u.TOTP)
		step, ok := totpCheck(secret, code, now, u.LastStep)
		if err != nil || !ok {
			return "", nil, a.failAccount(u, ip, now, "wrong two-step code")
		}
		u.LastStep = step
	}
	u.Fails, u.LockedUntil, u.LastLogin = 0, 0, now.Unix()
	a.save()
	for k, old := range a.sessions { // forget ended sessions
		if now.Sub(old.Seen) > IdleTimeout || now.Sub(old.Created) > MaxSession {
			delete(a.sessions, k)
		}
	}
	token := randText(32)
	s := &Session{UserID: u.ID, CSRF: randText(24), Created: now, Seen: now}
	a.sessions[key(token)] = s
	return token, s, nil
}

// badName fails a sign-in before any password check, with the lock held
// released by the caller.
func (a *Auth) badName(name, ip, reason string) (string, *Session, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return "", nil, a.failName("name:"+strings.ToLower(name), ip, a.now(), reason)
}

// fromDir finds or makes the account for someone the directory let in, and
// gives it the role the directory's groups give. Call with the lock held.
func (a *Auth) fromDir(r ldap.Result, now time.Time) (*Account, error) {
	u := a.byName(r.Name)
	switch {
	case u != nil && u.Source == "":
		return nil, errors.New("a local account has the directory name " + r.Name)
	case u == nil:
		if !nameRe.MatchString(r.Name) {
			return nil, errors.New("the directory name can't be used in Fanar")
		}
		if len(a.f.Users) >= 100 {
			return nil, errors.New("Fanar keeps at most 100 accounts")
		}
		a.f.Users = append(a.f.Users, Account{ID: randText(9), Name: r.Name, Role: r.Role, Source: FromDir, Created: now.Unix()})
		u = &a.f.Users[len(a.f.Users)-1]
	}
	u.Name, u.Role = r.Name, r.Role
	return u, nil
}

// Me is the signed-in person, as the window sees them.
type Me struct {
	View
	CSRF       string `json:"csrf"`
	MustEnroll bool   `json:"mustEnroll"` // an admin requires two-step login and this account has none
}

// Check finds the session for a cookie value. It ends sessions that were
// idle too long or are too old, and sessions of deleted accounts.
func (a *Auth) Check(token string) (Me, bool) {
	if token == "" {
		return Me{}, false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refresh()
	k := key(token)
	s := a.sessions[k]
	now := a.now()
	if s == nil {
		return Me{}, false
	}
	u := a.find(s.UserID)
	if u == nil || u.Disabled || now.Sub(s.Seen) > IdleTimeout || now.Sub(s.Created) > MaxSession {
		delete(a.sessions, k)
		return Me{}, false
	}
	s.Seen = now
	return Me{View: view(*u, now), CSRF: s.CSRF, MustEnroll: a.f.Require2FA && u.TOTP == ""}, true
}

// Logout ends one session.
func (a *Auth) Logout(token string) {
	a.mu.Lock()
	delete(a.sessions, key(token))
	a.mu.Unlock()
}

// endSessions signs a user out everywhere except, optionally, one session.
func (a *Auth) endSessions(userID, keepToken string) {
	keep := key(keepToken)
	for k, s := range a.sessions {
		if s.UserID == userID && (keepToken == "" || k != keep) {
			delete(a.sessions, k)
		}
	}
}

func view(u Account, now time.Time) View {
	return View{ID: u.ID, Name: u.Name, Role: u.Role, TwoStep: u.TOTP != "", Locked: u.LockedUntil > now.Unix(), MustChange: u.MustChange, Created: u.Created, LastLogin: u.LastLogin, Source: u.Source, Disabled: u.Disabled}
}

// ---------- Managing accounts (admins) ----------

// List returns every account, without hashes or secrets.
func (a *Auth) List() []View {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refresh()
	out := []View{}
	for _, u := range a.f.Users {
		out = append(out, view(u, a.now()))
	}
	return out
}

// Add creates an account.
func (a *Auth) Add(name, role, pw string) error {
	name = strings.TrimSpace(name)
	if !nameRe.MatchString(name) {
		return errBadName
	}
	if !validRole(role) {
		return errBadRole
	}
	if err := checkNewPassword(name, pw); err != nil {
		return err
	}
	var h string
	a.hash(func() { h = hashPassword(pw) })
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refresh()
	if a.byName(name) != nil {
		return ErrNameTaken
	}
	if len(a.f.Users) >= 100 {
		return errors.New("Fanar keeps at most 100 accounts.")
	}
	a.f.Users = append(a.f.Users, Account{ID: randText(9), Name: name, Role: role, Hash: h, Created: a.now().Unix()})
	return a.save()
}

// Change is what an admin may change on another account. Empty fields stay.
type Change struct {
	Name       string `json:"name"` // a new name; sessions and the audit trail follow the account's id
	Disabled   *bool  `json:"disabled"`
	Role       string `json:"role"`
	Password   string `json:"password"`   // a new password; they must change it at sign-in
	ResetTOTP  bool   `json:"resetTotp"`  // remove two-step login, for a lost phone
	Unlock     bool   `json:"unlock"`     // end a lock now
	SignOutAll bool   `json:"signOutAll"` // end every session of this account
}

// Update changes an account. It returns a short description for the audit log.
func (a *Auth) Update(id string, ch Change) (string, error) {
	var h string
	if ch.Password != "" {
		a.mu.Lock()
		u := a.find(id)
		name := ""
		if u != nil {
			name = u.Name
		}
		a.mu.Unlock()
		if err := checkNewPassword(name, ch.Password); err != nil {
			return "", err
		}
		a.hash(func() { h = hashPassword(ch.Password) })
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refresh()
	u := a.find(id)
	if u == nil {
		return "", ErrNoUser
	}
	old := u.Name
	var did []string
	if u.Source == FromDir && (ch.Name != "" && ch.Name != u.Name || ch.Role != "" && ch.Role != u.Role || h != "") {
		return "", ErrFromDir
	}
	if n := strings.TrimSpace(ch.Name); n != "" && n != u.Name {
		if !nameRe.MatchString(n) {
			return "", errBadName
		}
		if o := a.byName(n); o != nil && o.ID != u.ID {
			return "", ErrNameTaken
		}
		did = append(did, "renamed to "+n)
		u.Name = n
	}
	if ch.Role != "" && ch.Role != u.Role {
		if !validRole(ch.Role) {
			return "", errBadRole
		}
		if a.keeps(u) {
			return "", ErrLastAdmin
		}
		did = append(did, "role "+u.Role+" to "+ch.Role)
		u.Role = ch.Role
	}
	if ch.Disabled != nil && *ch.Disabled != u.Disabled {
		if *ch.Disabled && a.keeps(u) {
			return "", ErrLastAdmin
		}
		u.Disabled = *ch.Disabled
		if u.Disabled {
			did = append(did, "turned off")
			ch.SignOutAll = true
		} else {
			did = append(did, "turned on")
		}
	}
	if h != "" {
		u.Hash, u.MustChange = h, true
		did = append(did, "password reset")
		ch.SignOutAll = true
	}
	if ch.ResetTOTP && (u.TOTP != "" || u.TOTPPending != "") {
		u.TOTP, u.TOTPPending, u.LastStep = "", "", 0
		did = append(did, "two-step login removed")
	}
	if ch.Unlock {
		u.Fails, u.LockedUntil = 0, 0
		delete(a.tries, "name:"+strings.ToLower(u.Name))
		did = append(did, "unlocked")
	}
	if ch.SignOutAll {
		a.endSessions(u.ID, "")
		did = append(did, "signed out everywhere")
	}
	if len(did) == 0 {
		return "", nil
	}
	return old + ": " + strings.Join(did, ", "), a.save()
}

// Delete removes an account and ends its sessions.
func (a *Auth) Delete(id string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refresh()
	u := a.find(id)
	if u == nil {
		return "", ErrNoUser
	}
	if a.keeps(u) {
		return "", ErrLastAdmin
	}
	name := u.Name
	a.endSessions(id, "")
	a.f.Users = slices.DeleteFunc(a.f.Users, func(x Account) bool { return x.ID == id })
	return name, a.save()
}

// Require2FA reports, or with on != nil sets, whether everyone must use an
// authenticator app.
func (a *Auth) Require2FA(on *bool) (bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refresh()
	if on != nil && *on != a.f.Require2FA {
		a.f.Require2FA = *on
		return a.f.Require2FA, a.save()
	}
	return a.f.Require2FA, nil
}

// ResetByName is for "fanar user reset" on the server: it sets a new
// temporary password, unlocks the account and, with totp, removes two-step
// login. It returns the temporary password.
func (a *Auth) ResetByName(name string, totp bool) (string, error) {
	a.mu.Lock()
	u := a.byName(name)
	a.mu.Unlock()
	if u == nil {
		return "", ErrNoUser
	}
	if u.Source == FromDir {
		return "", ErrFromDir
	}
	pw := strings.ReplaceAll(randText(12), "_", "x")
	_, err := a.Update(u.ID, Change{Password: pw, ResetTOTP: totp, Unlock: true})
	return pw, err
}

// ---------- Your own account ----------

// ChangePassword changes your own password and signs out your other sessions.
func (a *Auth) ChangePassword(token, old, pw string) error {
	me, ok := a.Check(token)
	if !ok {
		return ErrNoUser
	}
	if me.Source == FromDir {
		return ErrFromDir
	}
	if err := checkNewPassword(me.Name, pw); err != nil {
		return err
	}
	a.mu.Lock()
	u := a.find(me.ID)
	hash := ""
	if u != nil {
		hash = u.Hash
	}
	a.mu.Unlock()
	var good bool
	var h string
	a.hash(func() { good = checkPassword(old, hash) })
	if !good {
		return ErrWrongOld
	}
	a.hash(func() { h = hashPassword(pw) })
	a.mu.Lock()
	defer a.mu.Unlock()
	if u = a.find(me.ID); u == nil {
		return ErrNoUser
	}
	u.Hash, u.MustChange = h, false
	a.endSessions(u.ID, token)
	return a.save()
}

// TOTPStart begins setting up an authenticator app. It returns the key to
// type in and the otpauth:// address that a QR code would hold.
func (a *Auth) TOTPStart(userID string) (secret, uri string, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	u := a.find(userID)
	if u == nil {
		return "", "", ErrNoUser
	}
	secret = newTOTPSecret()
	u.TOTPPending = secrets.Seal(secret)
	return secret, totpURI(secret, u.Name), a.save()
}

// TOTPConfirm turns two-step login on once the app shows a right code.
func (a *Auth) TOTPConfirm(userID, code string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	u := a.find(userID)
	if u == nil {
		return ErrNoUser
	}
	if u.TOTPPending == "" {
		return errNoTOTPWait
	}
	secret, err := secrets.Open(u.TOTPPending)
	if err != nil {
		return err
	}
	step, ok := totpCheck(secret, code, a.now(), 0)
	if !ok {
		return ErrBadCode
	}
	u.TOTP, u.TOTPPending, u.LastStep = u.TOTPPending, "", step
	return a.save()
}

// TOTPOff turns your own two-step login off, after checking your password.
// It is refused while an admin requires two-step login.
func (a *Auth) TOTPOff(userID, pw string) error {
	a.mu.Lock()
	u := a.find(userID)
	if u == nil {
		a.mu.Unlock()
		return ErrNoUser
	}
	if a.f.Require2FA {
		a.mu.Unlock()
		return errors.New("An admin requires two-step login, so it can't be turned off.")
	}
	hash, dir, name, fromDir := u.Hash, a.f.LDAP, u.Name, u.Source == FromDir
	a.mu.Unlock()
	var good bool
	if fromDir {
		_, err := a.directory(dir, name, pw)
		good = err == nil
	} else {
		a.hash(func() { good = checkPassword(pw, hash) })
	}
	if !good {
		return ErrWrongOld
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if u = a.find(userID); u == nil {
		return ErrNoUser
	}
	u.TOTP, u.TOTPPending, u.LastStep = "", "", 0
	return a.save()
}
