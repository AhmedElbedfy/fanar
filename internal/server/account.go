package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"fanar/internal/audit"
	"fanar/internal/auth"
	"fanar/internal/core"
	"fanar/internal/ldap"
)

// Routes for signing in and managing accounts. In PC mode only
// /api/session answers, and says there is nothing to sign in to.
func (s *Server) accountRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/session", s.session)
	if s.mode != Remote {
		return
	}
	read := func(w http.ResponseWriter, r *http.Request, v any) bool {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(v); err != nil {
			fail(w, 400, "Fanar could not read that.")
			return false
		}
		return true
	}
	log := func(r *http.Request, user, action string, ok bool, detail string) {
		e := audit.Entry{User: user, IP: clientIP(r).String(), Action: action, OK: ok, Detail: detail}
		if me, signed := meOf(r); signed {
			e.UID = me.ID
		}
		s.audit.Add(e)
	}

	mux.HandleFunc("POST /api/setup", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Code, Name, Password string }
		if !read(w, r, &q) {
			return
		}
		if err := s.auth.Setup(q.Code, q.Name, q.Password, clientIP(r).String()); err != nil {
			log(r, core.Cut(q.Name, 60), "setup", false, "")
			fail(w, 400, err.Error())
			return
		}
		log(r, q.Name, "setup", true, "first admin created: "+q.Name)
		s.login(w, r, q.Name, q.Password, "")
	})
	mux.HandleFunc("POST /api/login", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Name, Password, Code string }
		if !read(w, r, &q) {
			return
		}
		s.login(w, r, q.Name, q.Password, q.Code)
	})
	mux.HandleFunc("POST /api/logout", func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(cookieName); err == nil {
			s.auth.Logout(c.Value)
		}
		me, _ := meOf(r)
		log(r, me.Name, "logout", true, "")
		http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
		send(w, "ok")
	})

	mux.HandleFunc("POST /api/me/password", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Old, New string }
		if !read(w, r, &q) {
			return
		}
		me, _ := meOf(r)
		c, _ := r.Cookie(cookieName)
		if err := s.auth.ChangePassword(c.Value, q.Old, q.New); err != nil {
			log(r, me.Name, "password-change", false, "")
			fail(w, 400, err.Error())
			return
		}
		log(r, me.Name, "password-change", true, "other sessions signed out")
		s.session(w, r)
	})
	mux.HandleFunc("POST /api/me/totp/start", func(w http.ResponseWriter, r *http.Request) {
		me, _ := meOf(r)
		secret, uri, err := s.auth.TOTPStart(me.ID)
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		send(w, map[string]string{"secret": secret, "uri": uri})
	})
	mux.HandleFunc("POST /api/me/totp/confirm", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Code string }
		if !read(w, r, &q) {
			return
		}
		me, _ := meOf(r)
		if err := s.auth.TOTPConfirm(me.ID, q.Code); err != nil {
			log(r, me.Name, "two-step-on", false, "")
			fail(w, 400, err.Error())
			return
		}
		log(r, me.Name, "two-step-on", true, "")
		s.session(w, r)
	})
	mux.HandleFunc("POST /api/me/totp/off", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Password string }
		if !read(w, r, &q) {
			return
		}
		me, _ := meOf(r)
		if err := s.auth.TOTPOff(me.ID, q.Password); err != nil {
			log(r, me.Name, "two-step-off", false, "")
			fail(w, 400, err.Error())
			return
		}
		log(r, me.Name, "two-step-off", true, "")
		s.session(w, r)
	})

	// Admins only, by the default rule in access.go.
	users := func(w http.ResponseWriter) {
		req, _ := s.auth.Require2FA(nil)
		lock, _ := s.auth.LockPolicy(nil)
		send(w, map[string]any{"users": s.auth.List(), "require2FA": req, "lock": lock, "blocks": s.auth.Blocks(), "ldap": s.auth.Directory()})
	}
	mux.HandleFunc("GET /api/users", func(w http.ResponseWriter, r *http.Request) { users(w) })
	mux.HandleFunc("POST /api/users", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Name, Role, Password string }
		if !read(w, r, &q) {
			return
		}
		me, _ := meOf(r)
		if err := s.auth.Add(q.Name, q.Role, q.Password); err != nil {
			fail(w, 400, err.Error())
			return
		}
		log(r, me.Name, "user-add", true, q.Name+" as "+q.Role)
		users(w)
	})
	mux.HandleFunc("PUT /api/users/{id}", func(w http.ResponseWriter, r *http.Request) {
		var ch auth.Change
		if !read(w, r, &ch) {
			return
		}
		me, _ := meOf(r)
		if ch.Disabled != nil && *ch.Disabled && r.PathValue("id") == me.ID {
			fail(w, 400, "You can't turn off your own account.")
			return
		}
		did, err := s.auth.Update(r.PathValue("id"), ch)
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		if did != "" {
			log(r, me.Name, "user-change", true, did)
		}
		users(w)
	})
	mux.HandleFunc("DELETE /api/users/{id}", func(w http.ResponseWriter, r *http.Request) {
		me, _ := meOf(r)
		name, err := s.auth.Delete(r.PathValue("id"))
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		log(r, me.Name, "user-delete", true, name)
		users(w)
	})
	mux.HandleFunc("PUT /api/security", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Require2FA *bool        `json:"require2FA"`
			Lock       *auth.Policy `json:"lock"`
		}
		if !read(w, r, &q) {
			return
		}
		me, _ := meOf(r)
		if q.Require2FA != nil && *q.Require2FA && !me.TwoStep {
			fail(w, 400, "Turn on two-step login for your own account first, so you aren't locked out.")
			return
		}
		on, err := s.auth.Require2FA(q.Require2FA)
		if err != nil {
			fail(w, 500, "Could not save that.")
			return
		}
		if q.Require2FA != nil {
			log(r, me.Name, "require-two-step", true, map[bool]string{true: "on", false: "off"}[on])
		}
		if q.Lock != nil {
			p, err := s.auth.LockPolicy(q.Lock)
			if err != nil {
				fail(w, 500, "Could not save that.")
				return
			}
			log(r, me.Name, "lock-policy", true, fmt.Sprintf("%d wrong tries lock an account, %d from one address block it, for %d minutes", p.MaxFails, p.IPMaxFails, p.LockMinutes))
		}
		users(w)
	})
	mux.HandleFunc("POST /api/security/unblock", func(w http.ResponseWriter, r *http.Request) {
		me, _ := meOf(r)
		n := s.auth.Unblock()
		log(r, me.Name, "unblock", true, fmt.Sprintf("%d addresses and names unblocked", n))
		users(w)
	})
	mux.HandleFunc("PUT /api/ldap", func(w http.ResponseWriter, r *http.Request) {
		var c ldap.Config
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 80<<10)).Decode(&c) != nil {
			fail(w, 400, "Fanar could not read that.")
			return
		}
		me, _ := meOf(r)
		pwChanged := c.BindPassword != ""
		if err := s.auth.SetDirectory(c); err != nil {
			fail(w, 400, err.Error())
			return
		}
		d := s.auth.Directory()
		detail := map[bool]string{true: "on", false: "off"}[d.On] + ", " + d.Mode + " to " + d.Host
		if pwChanged {
			detail += ", read-only account's password changed"
		}
		log(r, me.Name, "directory-change", true, detail)
		users(w)
	})
	mux.HandleFunc("POST /api/ldap/test", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Name string }
		if !read(w, r, &q) {
			return
		}
		me, _ := meOf(r)
		res, err := s.auth.TryDirectory(strings.TrimSpace(q.Name))
		var down *ldap.DownError
		switch {
		case errors.As(err, &down):
			log(r, me.Name, "directory-test", false, down.Err.Error())
			send(w, map[string]any{"ok": false, "message": "Fanar could not use the directory: " + down.Err.Error() + "."})
		case err != nil:
			log(r, me.Name, "directory-test", true, core.Cut(q.Name, 60)+": "+err.Error())
			send(w, map[string]any{"ok": true, "message": "The read-only account works. " + core.Cut(q.Name, 60) + ": " + err.Error() + "."})
		case q.Name == "":
			log(r, me.Name, "directory-test", true, "read-only account signs in")
			send(w, map[string]any{"ok": true, "message": "The read-only account signs in over a checked TLS connection."})
		default:
			log(r, me.Name, "directory-test", true, res.Name+" would be "+res.Role)
			send(w, map[string]any{"ok": true, "message": res.Name + " is found and would sign in as " + res.Role + ".", "name": res.Name, "role": res.Role})
		}
	})
	mux.HandleFunc("GET /api/audit", func(w http.ResponseWriter, r *http.Request) { send(w, s.audit.Recent()) })
}

// login checks the name and password, sets the session cookie, and logs it.
func (s *Server) login(w http.ResponseWriter, r *http.Request, name, pw, code string) {
	ip := clientIP(r).String()
	name = core.Cut(strings.TrimSpace(name), 60)
	token, _, err := s.auth.Login(name, pw, code, ip)
	var le *auth.LoginError
	errors.As(err, &le)
	switch {
	case errors.Is(err, auth.ErrNeedCode):
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(401)
		json.NewEncoder(w).Encode(map[string]any{"error": err.Error(), "needCode": true})
		return
	case errors.Is(err, auth.ErrSlowDown):
		s.audit.Add(audit.Entry{User: name, IP: ip, Action: "login-slowed"})
		fail(w, 429, err.Error())
		return
	case errors.Is(err, auth.ErrBlocked):
		s.audit.Add(audit.Entry{User: name, IP: ip, Action: "login-blocked", Detail: "this address is blocked after too many wrong tries"})
		fail(w, 429, err.Error())
		return
	case errors.Is(err, auth.ErrDirDown):
		s.audit.Add(audit.Entry{User: name, IP: ip, Action: "login-failed", Detail: le.Reason})
		fail(w, 503, err.Error())
		return
	case err != nil:
		reason := ""
		if le != nil {
			reason = le.Reason
		}
		s.audit.Add(audit.Entry{User: name, IP: ip, Action: "login-failed", Detail: reason})
		p, _ := s.auth.LockPolicy(nil)
		if le != nil && le.Locked {
			s.audit.Add(audit.Entry{User: name, IP: ip, Action: "locked", Detail: fmt.Sprintf("locked for %d minutes after %d wrong tries", p.LockMinutes, p.MaxFails)})
		}
		if le != nil && le.Blocked {
			s.audit.Add(audit.Entry{User: name, IP: ip, Action: "ip-blocked", Detail: fmt.Sprintf("address blocked for %d minutes after %d wrong tries", p.LockMinutes, p.IPMaxFails)})
		}
		fail(w, 401, err.Error())
		return
	}
	me, _ := s.auth.Check(token)
	detail := ""
	if me.Source == auth.FromDir {
		detail = "with the directory, as " + me.Role
	}
	s.audit.Add(audit.Entry{User: me.Name, UID: me.ID, IP: ip, Action: "login", OK: true, Detail: detail})
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode, MaxAge: int(auth.MaxSession / time.Second)})
	send(w, map[string]any{"mode": s.mode, "version": core.Version, "me": me})
}

// session says which mode Fanar is in and who is signed in. The window asks
// it first.
func (s *Server) session(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"mode": s.mode, "me": nil}
	if s.mode != Remote {
		send(w, out)
		return
	}
	out["needsSetup"] = s.auth.NeedsSetup()
	if c, err := r.Cookie(cookieName); err == nil {
		if me, ok := s.auth.Check(c.Value); ok {
			out["me"], out["version"] = me, core.Version
		}
	}
	send(w, out)
}
