package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"fanar/internal/audit"
	"fanar/internal/auth"
	"fanar/internal/core"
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
		s.audit.Add(audit.Entry{User: user, IP: clientIP(r).String(), Action: action, OK: ok, Detail: detail})
	}

	mux.HandleFunc("POST /api/setup", func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Code, Name, Password string }
		if !read(w, r, &q) {
			return
		}
		if err := s.auth.Setup(q.Code, q.Name, q.Password, clientIP(r).String()); err != nil {
			log(r, q.Name, "setup", false, "")
			fail(w, 400, err.Error())
			return
		}
		log(r, q.Name, "setup", true, "first admin created")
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
		send(w, map[string]any{"users": s.auth.List(), "require2FA": req, "ldap": map[string]any{"available": false, "note": "Active Directory and LDAP sign-in are coming in a later version."}})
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
			Require2FA *bool `json:"require2FA"`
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
		users(w)
	})
	mux.HandleFunc("GET /api/audit", func(w http.ResponseWriter, r *http.Request) { send(w, s.audit.Recent()) })
}

// login checks the name and password, sets the session cookie, and logs it.
func (s *Server) login(w http.ResponseWriter, r *http.Request, name, pw, code string) {
	ip := clientIP(r).String()
	token, sess, err := s.auth.Login(name, pw, code, ip)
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
	case err != nil:
		s.audit.Add(audit.Entry{User: name, IP: ip, Action: "login-failed"})
		if s.auth.Locked(name) {
			s.audit.Add(audit.Entry{User: name, IP: ip, Action: "locked", Detail: "locked for " + auth.LockFor.String()})
		}
		fail(w, 401, err.Error())
		return
	}
	s.audit.Add(audit.Entry{User: name, IP: ip, Action: "login", OK: true})
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode, MaxAge: int(auth.MaxSession / time.Second)})
	me, _ := s.auth.Check(token)
	_ = sess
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
