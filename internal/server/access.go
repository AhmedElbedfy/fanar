package server

import (
	"context"
	"crypto/subtle"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"

	"fanar/internal/audit"
	"fanar/internal/auth"
)

// cookieName starts with __Host-, so browsers only accept it over HTTPS,
// for this exact host, on every path.
const cookieName = "__Host-fanar"

// Who may call each route in server mode. A route not listed here is for
// admins only, so a new route is closed until someone opens it on purpose.
const (
	public   = "public"      // anyone on the allowed networks
	anyone   = auth.Viewer   // any signed-in account
	operator = auth.Operator // operators and admins
)

var routes = map[string]string{
	"GET /api/ping":    public,
	"GET /api/session": public,
	"POST /api/login":  public,
	"POST /api/setup":  public,

	"POST /api/logout":           anyone,
	"POST /api/me/password":      anyone,
	"POST /api/me/totp/start":    anyone,
	"POST /api/me/totp/confirm":  anyone,
	"POST /api/me/totp/off":      anyone,
	"PUT /api/config":            operator, // the map and maintenance; settings stay with admins (see putConfig)
	"GET /api/state":             anyone,
	"GET /api/stream":            anyone,
	"GET /api/stats":             anyone,
	"GET /api/history":           anyone,
	"GET /api/events":            anyone,
	"GET /api/snmp/live":         anyone,
	"GET /api/snmp/dev":          anyone,
	"GET /api/snmp/hardware":     anyone,
	"GET /api/snmp/points":       anyone,
	"POST /api/check":            anyone,
	"GET /api/scan":              anyone,
	"GET /api/discover":          anyone,
	"GET /api/security/policy":   anyone,
	"GET /api/isp":               anyone,
	"GET /api/isp/points":        anyone,
	"POST /api/isp/check":        anyone, // like Check now: runs a round sooner
	"GET /api/expiry":            anyone,
	"POST /api/expiry/check":     anyone,   // reads the certificates again
	"POST /api/ack":              operator, // "I have seen this outage": stops its escalation
	"POST /api/backdrop":         operator, // a picture under a map, part of drawing it
	"GET /api/incidents":         anyone,
	"GET /api/status":            public,   // the helpdesk page; answers only when an admin turned it on
	"POST /api/incidents":        operator, // a note on an outage
	"POST /api/incidents/remove": operator, // only the writer or an admin (checked in the handler)
	"GET /api/backdrop":          anyone,
	"GET /api/report":            anyone,
	"GET /api/report.pdf":        anyone,
}

// These still work for an account that must first change its password or
// set up two-step login.
var firstSteps = []string{"GET /api/session", "POST /api/logout", "POST /api/me/password", "POST /api/me/totp/start", "POST /api/me/totp/confirm"}

func rule(r *http.Request) string {
	if !strings.HasPrefix(r.URL.Path, "/api/") {
		if r.Method == "GET" || r.Method == "HEAD" {
			return public // the window's files hold no data
		}
		return auth.Admin
	}
	if v, ok := routes[r.Method+" "+r.URL.Path]; ok {
		return v
	}
	return auth.Admin
}

type ctxKey struct{}

func meOf(r *http.Request) (auth.Me, bool) {
	me, ok := r.Context().Value(ctxKey{}).(auth.Me)
	return me, ok
}

func clientIP(r *http.Request) netip.Addr {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return netip.Addr{}
	}
	ip, _ := netip.ParseAddr(host)
	return ip.Unmap()
}

// wrongHost is the page for a name that isn't in hosts in server.json. It
// names what the browser sent (as text, cut short), so the admin knows what
// to add.
func wrongHost(host string) string {
	if len(host) > 100 {
		host = host[:100]
	}
	return fmt.Sprintf("wrong host: Fanar got the name %q, which is not in hosts in server.json. Add it there and restart the Fanar service, or use the server's own name or address.", host)
}

// authz checks the session, the CSRF token and the role on every request in
// server mode, and writes changes to the audit log.
func (s *Server) authz(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		need := rule(r)
		key := r.Method + " " + r.URL.Path
		var me auth.Me
		signed := false
		if c, err := r.Cookie(cookieName); err == nil {
			me, signed = s.auth.Check(c.Value)
		}
		if need != public {
			if !signed {
				fail(w, 401, "Sign in to Fanar.")
				return
			}
			if r.Method != "GET" && r.Method != "HEAD" && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(me.CSRF)) != 1 {
				fail(w, 403, "This page is out of date. Reload it and try again.")
				return
			}
			if (me.MustChange || me.MustEnroll) && !slices.Contains(firstSteps, key) {
				fail(w, 403, "Finish setting up your account first.")
				return
			}
			if auth.Rank(me.Role) < auth.Rank(need) {
				s.audit.Add(audit.Entry{User: me.Name, UID: me.ID, IP: clientIP(r).String(), Action: "denied", Detail: key + " as " + me.Role})
				msg := "Only an admin can change this."
				if need == operator {
					msg = "Only an operator or an admin can change the map."
				}
				if key == "POST /api/ack" {
					msg = "Only an operator or an admin can acknowledge an outage."
				}
				fail(w, 403, msg)
				return
			}
		}
		if signed {
			r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, me))
		}
		if r.Method == "GET" || r.Method == "HEAD" || need == public || key == "POST /api/check" || key == "POST /api/isp/check" || key == "POST /api/expiry/check" || strings.HasPrefix(key, "POST /api/me/") || key == "POST /api/logout" {
			next.ServeHTTP(w, r) // these log themselves, or change nothing
			return
		}
		rec := &status{ResponseWriter: w, code: 200}
		next.ServeHTTP(rec, r)
		s.audit.Add(audit.Entry{User: me.Name, UID: me.ID, IP: clientIP(r).String(), Action: "change", OK: rec.code < 400, Detail: key + " as " + me.Role})
	})
}

// status remembers the response code for the audit log.
type status struct {
	http.ResponseWriter
	code int
}

func (s *status) WriteHeader(c int)           { s.code = c; s.ResponseWriter.WriteHeader(c) }
func (s *status) Unwrap() http.ResponseWriter { return s.ResponseWriter }
