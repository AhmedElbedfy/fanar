package server

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fanar/internal/alerts"
	"fanar/internal/audit"
	"fanar/internal/auth"
	"fanar/internal/backup"
	"fanar/internal/core"
	"fanar/internal/expiry"
	"fanar/internal/forward"
	"fanar/internal/https"
	"fanar/internal/incident"
	"fanar/internal/isp"
	"fanar/internal/monitor"
	"fanar/internal/report"
	"fanar/internal/snmp"
)

const (
	officeIP   = "10.20.30.40:50000"
	serverHost = "fanar.corp.example:8443"
	adminPW    = "correct horse battery"
	userPW     = "another long password"
)

// office is Fanar in server mode with no accounts yet.
type office struct {
	t     *testing.T
	h     http.Handler
	a     *auth.Auth
	log   *audit.Log
	dir   string
	alert *alerts.Notifier
}

func newOffice(t *testing.T) *office {
	t.Helper()
	dir := t.TempDir()
	st, err := core.OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := auth.Open(filepath.Join(dir, "users.json"))
	a.SetSetupCode("SETUP-CODE-1234")
	l, _ := audit.Open(filepath.Join(dir, "audit.jsonl"), "")
	t.Cleanup(l.Close)
	n := alerts.NewNotifier(filepath.Join(dir, "alerts.json"))
	p := snmp.NewPoller(filepath.Join(dir, "snmp.json"), filepath.Join(dir, "snmp-history.bin"))
	e := monitor.NewEngine(st)
	e.SetConfig(core.DefaultConfig(), time.Now())
	wan := isp.New("", nil)
	src := report.Source{Config: e.Config, Totals: e.Totals, Events: e.Events, ISP: wan.Uptime}
	bak, err := backup.New(filepath.Join(dir, "backup.json"), filepath.Join(dir, "backups"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := core.DefaultConfig()
	cfg.Devices = []core.Device{{ID: "fw", Name: "Branch FortiGate", Type: "firewall", Addr: "192.0.2.1", Ping: true, TCP: []int{}, Pos: map[string][2]float64{"main": {0, 0}}}}
	bak.Sync(cfg)
	s := NewServer(Options{Engine: e, Dir: dir, Alerts: n, SNMP: p, ISP: wan, Expiry: expiry.New(filepath.Join(dir, "expiry.json")),
		Forward: forward.New(filepath.Join(dir, "forward.json")), Report: src, Weekly: report.NewWeekly(filepath.Join(dir, "report.json"), src, n.Report),
		Backup: bak, Incidents: incident.Open(filepath.Join(dir, "incidents.json")), Server: true, Auth: a, Audit: l, Net: https.Default()})
	return &office{t: t, h: s.Handler(), a: a, log: l, dir: dir, alert: n}
}

// browser is one signed-in (or not) browser.
type browser struct {
	o      *office
	cookie string
	csrf   string
	ip     string
}

func (o *office) browser() *browser { return &browser{o: o, ip: officeIP} }

func (b *browser) do(method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "https://"+serverHost+path, strings.NewReader(body))
	r.Host = serverHost
	r.RemoteAddr = b.ip
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	if b.cookie != "" {
		r.AddCookie(&http.Cookie{Name: cookieName, Value: b.cookie})
	}
	if b.csrf != "" && method != "GET" {
		r.Header.Set("X-CSRF-Token", b.csrf)
	}
	w := httptest.NewRecorder()
	b.o.h.ServeHTTP(w, r)
	for _, c := range w.Result().Cookies() {
		if c.Name == cookieName {
			b.cookie = c.Value
		}
	}
	var v struct {
		Me struct{ CSRF string } `json:"me"`
	}
	if json.Unmarshal(w.Body.Bytes(), &v) == nil && v.Me.CSRF != "" {
		b.csrf = v.Me.CSRF
	}
	return w
}

func (b *browser) want(code int, method, path, body string) *httptest.ResponseRecorder {
	b.o.t.Helper()
	w := b.do(method, path, body)
	if w.Code != code {
		b.o.t.Fatalf("%s %s: %d %s, want %d", method, path, w.Code, w.Body, code)
	}
	return w
}

// admin creates the first admin with the setup code.
func (o *office) admin() *browser {
	b := o.browser()
	w := b.want(200, "POST", "/api/setup", `{"code":"SETUP-CODE-1234","name":"ahmed","password":"`+adminPW+`"}`)
	set := w.Header().Get("Set-Cookie")
	for _, part := range []string{"__Host-fanar=", "Path=/", "HttpOnly", "Secure", "SameSite=Strict"} {
		if !strings.Contains(set, part) {
			o.t.Errorf("cookie %q lacks %s", set, part)
		}
	}
	return b
}

func TestServerModeKeepsStrangersOut(t *testing.T) {
	o := newOffice(t)
	b := o.browser()
	b.ip = "192.0.2.10:4000" // not an office network
	b.want(403, "GET", "/", "")
	b.ip = officeIP
	b.want(200, "GET", "/", "")
	b.want(200, "GET", "/api/ping", "")
	if w := b.do("GET", "/api/ping", ""); strings.Contains(w.Body.String(), core.Version) {
		t.Error("ping tells strangers the version")
	}
	for _, p := range []string{"/api/state", "/api/events", "/api/stream", "/api/users", "/api/audit", "/api/alerts"} {
		b.want(401, "GET", p, "")
	}
	b.want(401, "PUT", "/api/config", `{}`)
	w := b.want(200, "GET", "/api/session", "")
	if !strings.Contains(w.Body.String(), `"needsSetup":true`) || !strings.Contains(w.Body.String(), `"mode":"server"`) {
		t.Errorf("session %s", w.Body)
	}
	b.want(400, "POST", "/api/setup", `{"code":"WRONG","name":"mallory","password":"`+adminPW+`"}`)
	if w := b.do("GET", "/", ""); w.Header().Get("Strict-Transport-Security") == "" || !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Errorf("headers %v", w.Header())
	}
}

func TestServerModeSignInAndRoles(t *testing.T) {
	o := newOffice(t)
	ad := o.admin()
	ad.want(200, "GET", "/api/state", "")
	// A change needs the CSRF token.
	csrf := ad.csrf
	ad.csrf = ""
	ad.want(403, "POST", "/api/check", `{}`)
	ad.csrf = csrf
	ad.want(200, "POST", "/api/check", `{}`)
	// Another site's page can't post, even with the cookie.
	r := httptest.NewRequest("POST", "https://"+serverHost+"/api/check", strings.NewReader(`{}`))
	r.Host, r.RemoteAddr = serverHost, officeIP
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "https://evil.example")
	r.AddCookie(&http.Cookie{Name: cookieName, Value: ad.cookie})
	rec := httptest.NewRecorder()
	o.h.ServeHTTP(rec, r)
	if rec.Code != 403 {
		t.Errorf("cross-site post: %d", rec.Code)
	}

	ad.want(200, "POST", "/api/users", `{"name":"junior","role":"viewer","password":"`+userPW+`"}`)
	ad.want(400, "POST", "/api/users", `{"name":"junior2","role":"viewer","password":"short"}`)
	ad.want(200, "PUT", "/api/alerts", `{"telegram":{"on":true,"token":"123456789:TEST-not-a-real-token-xxxxxxxxxxxxx","chat":"5"}}`)

	ju := o.browser()
	ju.want(401, "POST", "/api/login", `{"name":"junior","password":"wrong password here"}`)
	ju.want(200, "POST", "/api/login", `{"name":"junior","password":"`+userPW+`"}`)
	w := ju.want(200, "GET", "/api/state", "")
	var st struct {
		Alerts any    `json:"alerts"`
		Dir    string `json:"dir"`
		Mode   string `json:"mode"`
	}
	json.Unmarshal(w.Body.Bytes(), &st)
	if st.Alerts != nil || st.Dir != "" || st.Mode != "server" {
		t.Errorf("a user sees %+v", st)
	}
	ju.want(200, "POST", "/api/check", `{}`)
	ju.want(403, "PUT", "/api/alerts", `{"telegram":{"forget":true}}`)
	ju.want(403, "PUT", "/api/config", `{}`)
	ju.want(403, "GET", "/api/users", "")
	ju.want(403, "GET", "/api/audit", "")
	ju.want(403, "POST", "/api/scan", `{"net":"10.0.0.0/30"}`)
	ju.want(403, "POST", "/api/quit", `{}`)
	ad.want(403, "POST", "/api/quit", `{}`) // not even an admin stops the service from the window
	ju.want(200, "POST", "/api/logout", `{}`)
	ju.want(401, "GET", "/api/state", "")

	b, _ := os.ReadFile(filepath.Join(o.dir, "audit.jsonl"))
	log := string(b)
	for _, want := range []string{`"action":"setup"`, `"action":"login-failed"`, `"action":"user-add"`, `"action":"denied"`, `"action":"logout"`, `PUT /api/alerts`} {
		if !strings.Contains(log, want) {
			t.Errorf("audit log lacks %s", want)
		}
	}
	for _, secret := range []string{adminPW, userPW, "TEST-not-a-real-token"} {
		if strings.Contains(log, secret) {
			t.Errorf("audit log holds %q", secret)
		}
	}
}

func TestServerModeFirstStepsAndTwoStep(t *testing.T) {
	o := newOffice(t)
	ad := o.admin()
	ad.want(200, "POST", "/api/users", `{"name":"junior","role":"viewer","password":"`+userPW+`"}`)
	var id string
	for _, v := range o.a.List() {
		if v.Name == "junior" {
			id = v.ID
		}
	}
	// A reset password must be changed before anything else.
	ad.want(200, "PUT", "/api/users/"+id, `{"password":"temporary password 1"}`)
	ju := o.browser()
	ju.want(200, "POST", "/api/login", `{"name":"junior","password":"temporary password 1"}`)
	ju.want(403, "GET", "/api/state", "")
	ju.want(200, "POST", "/api/me/password", `{"old":"temporary password 1","new":"`+userPW+`"}`)
	ju.want(200, "GET", "/api/state", "")

	// An admin requires two-step login, after setting up their own.
	ad.want(400, "PUT", "/api/security", `{"require2FA":true}`)
	secret := startTOTP(t, ad)
	ad.want(400, "POST", "/api/me/totp/confirm", `{"code":"12345"}`)
	ad.want(200, "POST", "/api/me/totp/confirm", `{"code":"`+code(secret, 0)+`"}`)
	ad.want(200, "PUT", "/api/security", `{"require2FA":true}`)

	// The user must now set it up before anything else.
	ju.want(403, "GET", "/api/state", "")
	js := startTOTP(t, ju)
	ju.want(200, "POST", "/api/me/totp/confirm", `{"code":"`+code(js, 0)+`"}`)
	ju.want(200, "GET", "/api/state", "")

	// Signing in again needs a code, and says so.
	nb := o.browser()
	w := nb.want(401, "POST", "/api/login", `{"name":"junior","password":"`+userPW+`"}`)
	if !strings.Contains(w.Body.String(), `"needCode":true`) {
		t.Errorf("no needCode: %s", w.Body)
	}
	nb.want(200, "POST", "/api/login", `{"name":"junior","password":"`+userPW+`","code":"`+code(js, 1)+`"}`)

	// A lost phone: the admin removes the user's two-step login.
	ad.want(200, "PUT", "/api/users/"+id, `{"resetTotp":true}`)
	if v := userView(o, "junior"); v.TwoStep {
		t.Error("two-step login still on after the reset")
	}
}

func startTOTP(t *testing.T, b *browser) string {
	t.Helper()
	w := b.want(200, "POST", "/api/me/totp/start", `{}`)
	var v struct{ Secret, URI string }
	json.Unmarshal(w.Body.Bytes(), &v)
	if v.Secret == "" || !strings.HasPrefix(v.URI, "otpauth://totp/Fanar:") {
		t.Fatalf("start %s", w.Body)
	}
	return v.Secret
}

// code is what an authenticator app shows, steps*30 seconds from now.
func code(secret string, steps int64) string {
	key, _ := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(time.Now().Unix()/30+steps))
	m := hmac.New(sha1.New, key)
	m.Write(msg[:])
	sum := m.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(sum[off:off+4])&0x7fffffff)%1_000_000)
}

func userView(o *office, name string) auth.View {
	for _, v := range o.a.List() {
		if v.Name == name {
			return v
		}
	}
	return auth.View{}
}

func TestPCModeAnswersThisPCOnly(t *testing.T) {
	s := NewServer(Options{Host: testHost, Engine: monitor.NewEngine(nil), Alerts: alerts.NewNotifier(filepath.Join(t.TempDir(), "a.json"))})
	h := s.Handler()
	for _, c := range []struct {
		remote string
		code   int
	}{{"127.0.0.1:4000", 200}, {"10.0.0.5:4000", 403}, {"192.0.2.9:4000", 403}} {
		r := httptest.NewRequest("GET", "/api/ping", nil)
		r.Host, r.RemoteAddr = testHost, c.remote
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.code {
			t.Errorf("from %s: %d, want %d", c.remote, w.Code, c.code)
		}
	}
	r := httptest.NewRequest("GET", "/api/session", nil)
	r.Host, r.RemoteAddr = testHost, "127.0.0.1:4000"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if !strings.Contains(w.Body.String(), `"mode":"pc"`) {
		t.Errorf("session %s", w.Body)
	}
}

// An operator edits the map and maintenance; settings and keys stay with
// admins, and a viewer changes nothing.
func TestOperatorAndViewer(t *testing.T) {
	o := newOffice(t)
	ad := o.admin()
	ad.want(200, "POST", "/api/users", `{"name":"junior","role":"viewer","password":"`+userPW+`"}`)
	ju := o.browser()
	ju.want(200, "POST", "/api/login", `{"name":"junior","password":"`+userPW+`"}`)

	cfg := func(b *browser) map[string]any {
		w := b.want(200, "GET", "/api/state", "")
		var v struct{ Config map[string]any }
		json.Unmarshal(w.Body.Bytes(), &v)
		return v.Config
	}
	put := func(b *browser, c map[string]any) *httptest.ResponseRecorder {
		body, _ := json.Marshal(c)
		return b.do("PUT", "/api/config", string(body))
	}
	withDevice := func(c map[string]any) map[string]any {
		c["devices"] = []any{map[string]any{"id": "fw", "name": "Firewall", "addr": "192.0.2.1", "ping": true, "tcp": []int{}, "pos": map[string]any{"main": []float64{0, 0}}}}
		return c
	}
	if w := put(ju, withDevice(cfg(ju))); w.Code != 403 || !strings.Contains(w.Body.String(), "operator") {
		t.Errorf("viewer edited the map: %d %s", w.Code, w.Body)
	}

	// The admin makes the junior an operator. Their session carries on.
	ad.want(200, "PUT", "/api/users/"+userView(o, "junior").ID, `{"role":"operator"}`)
	if w := put(ju, withDevice(cfg(ju))); w.Code != 200 {
		t.Fatalf("operator could not edit the map: %d %s", w.Code, w.Body)
	}
	c := cfg(ju)
	c["maps"] = []any{map[string]any{"id": "main", "name": "Network", "maint": map[string]any{"on": true, "until": 0}}}
	if w := put(ju, c); w.Code != 200 {
		t.Errorf("operator could not start maintenance: %d %s", w.Code, w.Body)
	}
	c = cfg(ju)
	c["settings"].(map[string]any)["interval"] = 10
	if w := put(ju, c); w.Code != 403 || !strings.Contains(w.Body.String(), "check settings") {
		t.Errorf("operator changed the settings: %d %s", w.Code, w.Body)
	}
	ju.want(403, "PUT", "/api/alerts", `{"telegram":{"forget":true}}`)
	ju.want(403, "PUT", "/api/snmp", `{"name":"x","version":"2c","community":"abcdefgh"}`)
	ju.want(403, "GET", "/api/users", "")
	ju.want(200, "POST", "/api/check", `{}`)
	ad.want(200, "PUT", "/api/config", func() string {
		c := cfg(ad)
		c["settings"].(map[string]any)["interval"] = 10
		b, _ := json.Marshal(c)
		return string(b)
	}())

	b, _ := os.ReadFile(filepath.Join(o.dir, "audit.jsonl"))
	log := string(b)
	for _, want := range []string{"junior: role viewer to operator", "PUT /api/config as operator", "PUT /api/config as viewer", "PUT /api/alerts as operator"} {
		if !strings.Contains(log, want) {
			t.Errorf("audit log lacks %q", want)
		}
	}
}
