package auth

import (
	"errors"
	"net"
	"sort"
	"strings"
	"time"
)

// Policy says when wrong tries lock an account or block an address. An
// admin can change it in Settings; zero values mean the defaults.
type Policy struct {
	MaxFails    int `json:"maxFails"`    // wrong passwords or codes in a row before an account locks
	LockMinutes int `json:"lockMinutes"` // how long a lock or a block lasts
	IPMaxFails  int `json:"ipMaxFails"`  // wrong tries from one address, any names, before it is blocked
}

// Clean fills defaults and keeps each number inside safe bounds.
func (p Policy) Clean() Policy {
	fix := func(v, def, lo, hi int) int {
		if v == 0 {
			return def
		}
		return max(lo, min(hi, v))
	}
	p.MaxFails = fix(p.MaxFails, MaxFails, 3, 10)
	p.LockMinutes = fix(p.LockMinutes, int(LockFor/time.Minute), 5, 240)
	p.IPMaxFails = fix(p.IPMaxFails, IPMaxFails, 10, 200)
	return p
}

func (p Policy) lockFor() time.Duration { return time.Duration(p.LockMinutes) * time.Minute }

func (a *Auth) policy() Policy { return a.f.Lock.Clean() }

// LoginError is a failed sign-in. Error() is what the person sees; Reason,
// Locked and Blocked are for the audit log only.
type LoginError struct {
	Reason  string // what really went wrong, such as "wrong two-step code"
	Locked  bool   // this try locked the account (or the name)
	Blocked bool   // this try blocked the address
	base    error
}

func (e *LoginError) Error() string { return e.base.Error() }
func (e *LoginError) Unwrap() error { return e.base }

// tries counts wrong tries for something that has no account record: a name
// that is not in Fanar, an address, or an admin's restore passphrase. They
// live in memory, so a restart forgets them.
type tries struct {
	fails int
	first time.Time
	until time.Time
}

func (a *Auth) tooMany(key string, now time.Time) bool {
	t := a.tries[key]
	return t != nil && now.Before(t.until)
}

// count adds a wrong try to key and reports whether it now locks. Tries
// older than the lock time are forgotten.
func (a *Auth) count(key string, limit int, now time.Time) bool {
	p := a.policy()
	if len(a.tries) > 20000 {
		for k, t := range a.tries {
			if now.After(t.until) && now.Sub(t.first) > p.lockFor() {
				delete(a.tries, k)
			}
		}
		if len(a.tries) > 20000 {
			a.tries = map[string]*tries{}
		}
	}
	t := a.tries[key]
	if t == nil || now.Sub(t.first) > p.lockFor() {
		t = &tries{first: now}
		a.tries[key] = t
	}
	t.fails++
	if t.fails >= limit {
		t.until, t.fails, t.first = now.Add(p.lockFor()), 0, now
		return true
	}
	return false
}

// loopback addresses are the server's own console. They are never blocked,
// so someone guessing from the network can't shut out the person at the
// server. Each account still locks.
func loopback(ip string) bool {
	x := net.ParseIP(ip)
	return x != nil && x.IsLoopback()
}

func (a *Auth) blocked(ip string, now time.Time) bool {
	return !loopback(ip) && a.tooMany("ip:"+ip, now)
}

// failIP counts a wrong try against the address. Call with the lock held.
func (a *Auth) failIP(ip string, now time.Time, e *LoginError) *LoginError {
	if !loopback(ip) && a.count("ip:"+ip, a.policy().IPMaxFails, now) {
		e.Blocked = true
	}
	return e
}

// failAccount counts a wrong password or code against an account.
func (a *Auth) failAccount(u *Account, ip string, now time.Time, reason string) *LoginError {
	p := a.policy()
	e := &LoginError{Reason: reason, base: ErrBadLogin}
	u.Fails++
	if u.Fails >= p.MaxFails {
		u.LockedUntil, u.Fails, e.Locked = now.Add(p.lockFor()).Unix(), 0, true
	}
	a.save()
	return a.failIP(ip, now, e)
}

// failName counts a wrong try for a name with no account in Fanar, so a
// name only in the directory locks the same way, and a locked name gives
// nothing away about whether it exists.
func (a *Auth) failName(key, ip string, now time.Time, reason string) *LoginError {
	e := &LoginError{Reason: reason, base: ErrBadLogin}
	if a.tooMany(key, now) {
		e.Reason = "locked"
		return a.failIP(ip, now, e)
	}
	if a.count(key, a.policy().MaxFails, now) {
		e.Locked = true
	}
	return a.failIP(ip, now, e)
}

// Locked reports whether the named account is locked now.
func (a *Auth) Locked(name string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	if u := a.byName(name); u != nil {
		return u.LockedUntil > now.Unix()
	}
	return a.tooMany("name:"+strings.ToLower(name), now)
}

// LockPolicy returns, or with p != nil sets, the lock rules.
func (a *Auth) LockPolicy(p *Policy) (Policy, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refresh()
	if p != nil {
		a.f.Lock = p.Clean()
		return a.f.Lock, a.save()
	}
	return a.policy(), nil
}

// Block is an address that is blocked now, for the admin's Security card.
type Block struct {
	IP    string `json:"ip"`
	Until int64  `json:"until"`
}

// Blocks lists the blocked addresses.
func (a *Auth) Blocks() []Block {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	out := []Block{}
	for k, t := range a.tries {
		if ip, ok := strings.CutPrefix(k, "ip:"); ok && now.Before(t.until) {
			out = append(out, Block{IP: ip, Until: t.until.Unix()})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].IP < out[j].IP })
	return out
}

// Unblock ends every address block and every lock on a name that has no
// account. It returns how many it ended.
func (a *Auth) Unblock() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.ips = map[string]*bucket{} // and the per-address rate limit starts fresh
	n := 0
	for k, t := range a.tries {
		if strings.HasPrefix(k, "ip:") || strings.HasPrefix(k, "name:") {
			if a.now().Before(t.until) {
				n++
			}
			delete(a.tries, k)
		}
	}
	return n
}

// ErrGuarded is a restore refused after too many wrong passphrases.
var ErrGuarded = errors.New("Too many wrong passphrases. Wait a while before trying again, or ask another admin.")

// Guard counts wrong tries of something other than a sign-in, such as a
// backup's passphrase, with the same rules as an account. Check before the
// try; Fail after a wrong one (true when it now locks); OK after a right one.
func (a *Auth) Guard(key string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.tooMany("guard:"+key, a.now()) {
		return ErrGuarded
	}
	return nil
}

// GuardFail counts a wrong try and reports whether it now locks.
func (a *Auth) GuardFail(key string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.count("guard:"+key, a.policy().MaxFails, a.now())
}

// GuardOK forgets the wrong tries for key.
func (a *Auth) GuardOK(key string) {
	a.mu.Lock()
	delete(a.tries, "guard:"+key)
	a.mu.Unlock()
}
