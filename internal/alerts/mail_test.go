package alerts

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// Made-up credentials. They work nowhere.
const (
	fakeMailPW     = "TEST-not-a-real-password-1234"
	fakeAppSecret  = "TEST~not~a~real~client~secret~5678"
	fakeClientID   = "00000000-1111-2222-3333-444444444444"
	fakeAccessCode = "TEST-access-token-abcdef"
)

// mockSMTP is a small SMTP server for tests: STARTTLS or TLS, AUTH LOGIN,
// PLAIN and XOAUTH2, and it keeps every message it gets. It sends nothing on.
type mockSMTP struct {
	ln       net.Listener
	tls      *tls.Config
	implicit bool
	user, pw string
	token    string
	mu       sync.Mutex
	got      []mockMsg
	authed   []string
}

type mockMsg struct {
	from string
	to   []string
	data string
}

func startSMTP(t *testing.T, implicit bool) *mockSMTP {
	t.Helper()
	srv := httptest.NewUnstartedServer(nil) // only for its test certificate
	srv.StartTLS()
	cert := srv.TLS.Certificates[0]
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	srv.Close()
	old := mailRoots
	mailRoots = pool
	t.Cleanup(func() { mailRoots = old })
	m := &mockSMTP{tls: &tls.Config{Certificates: []tls.Certificate{cert}}, implicit: implicit, user: "fanar@example.com", pw: fakeMailPW, token: fakeAccessCode}
	var err error
	if implicit {
		m.ln, err = tls.Listen("tcp", "127.0.0.1:0", m.tls)
	} else {
		m.ln, err = net.Listen("tcp", "127.0.0.1:0")
	}
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { m.ln.Close() })
	go func() {
		for {
			c, err := m.ln.Accept()
			if err != nil {
				return
			}
			go m.serve(c)
		}
	}()
	return m
}

func (m *mockSMTP) port() int { return m.ln.Addr().(*net.TCPAddr).Port }

func (m *mockSMTP) serve(c net.Conn) {
	defer c.Close()
	secure := m.implicit
	r, w := bufio.NewReader(c), bufio.NewWriter(c)
	say := func(s string) { w.WriteString(s + "\r\n"); w.Flush() }
	say("220 mock ESMTP")
	var msg mockMsg
	authed := false
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		cmd := strings.TrimRight(line, "\r\n")
		up := strings.ToUpper(cmd)
		switch {
		case strings.HasPrefix(up, "EHLO"):
			w.WriteString("250-mock\r\n")
			if !secure {
				w.WriteString("250-STARTTLS\r\n")
			} else {
				w.WriteString("250-AUTH LOGIN PLAIN XOAUTH2\r\n")
			}
			say("250 SIZE 1000000")
		case up == "STARTTLS":
			say("220 go ahead")
			tc := tls.Server(c, m.tls)
			if tc.Handshake() != nil {
				return
			}
			c, secure = tc, true
			r, w = bufio.NewReader(c), bufio.NewWriter(c)
		case up == "AUTH LOGIN":
			say("334 " + base64.StdEncoding.EncodeToString([]byte("Username:")))
			u, _ := r.ReadString('\n')
			say("334 " + base64.StdEncoding.EncodeToString([]byte("Password:")))
			p, _ := r.ReadString('\n')
			ub, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(u))
			pb, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(p))
			if string(ub) == m.user && string(pb) == m.pw {
				authed = true
				m.note("login")
				say("235 ok")
			} else {
				say("535 5.7.3 Authentication unsuccessful")
			}
		case strings.HasPrefix(up, "AUTH XOAUTH2 "):
			b, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(cmd[13:]))
			if string(b) == "user="+m.user+"\x01auth=Bearer "+m.token+"\x01\x01" {
				authed = true
				m.note("xoauth2")
				say("235 ok")
			} else {
				say("535 5.7.3 Authentication unsuccessful")
			}
		case strings.HasPrefix(up, "MAIL FROM:"):
			msg = mockMsg{from: strings.Trim(cmd[10:], "<> ")}
			if m.pw != "" && !authed && m.user != "" && m.token != "" && os.Getenv("MOCK_RELAY") == "" && !strings.HasPrefix(msg.from, "relay@") {
				say("530 5.7.57 Client not authenticated")
				continue
			}
			say("250 ok")
		case strings.HasPrefix(up, "RCPT TO:"):
			msg.to = append(msg.to, strings.Trim(cmd[8:], "<> "))
			say("250 ok")
		case up == "DATA":
			say("354 go")
			var b strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if l == ".\r\n" {
					break
				}
				b.WriteString(strings.TrimPrefix(l, "."))
			}
			m.mu.Lock()
			msg.data = b.String()
			m.got = append(m.got, msg)
			m.mu.Unlock()
			say("250 queued")
		case up == "QUIT":
			say("221 bye")
			return
		default:
			say("250 ok")
		}
	}
}

func (m *mockSMTP) note(s string) { m.mu.Lock(); m.authed = append(m.authed, s); m.mu.Unlock() }

func (m *mockSMTP) msgs() []mockMsg {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]mockMsg(nil), m.got...)
}

type mailChange = struct {
	MailConf
	Forget bool `json:"forget"`
}

func TestEmailWithPasswordOverSTARTTLS(t *testing.T) {
	s := startSMTP(t, false)
	n := newTestNotifier(t)
	err := n.Change(AlertChange{Email: &mailChange{MailConf: MailConf{On: true, Host: "127.0.0.1", Port: s.port(), Security: "starttls", Auth: "password",
		User: "fanar@example.com", Password: fakeMailPW, From: "fanar@example.com", To: []string{"noc@example.com", " noc@example.com "}, Escalate: []string{"manager@example.com"}}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := n.Test("email"); err != nil {
		t.Fatal(err)
	}
	got := s.msgs()
	if len(got) != 1 || got[0].from != "fanar@example.com" || len(got[0].to) != 1 {
		t.Fatalf("got %+v", got)
	}
	msg, err := mail.ReadMessage(strings.NewReader(got[0].data))
	if err != nil {
		t.Fatal(err)
	}
	subj, _ := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	body, _ := io.ReadAll(base64.NewDecoder(base64.StdEncoding, msg.Body))
	if subj != "[Fanar] OK: Test alert from Fanar" || !strings.Contains(string(body), "Fanar alerts reach you here") {
		t.Errorf("subject %q body %q", subj, body)
	}
	if v := n.View(); !v.Email.PasswordSet || v.Email.Last == nil || !v.Email.Last.OK {
		t.Errorf("view: %+v", v.Email)
	}
	b, _ := json.Marshal(n.View())
	if strings.Contains(string(b), fakeMailPW) {
		t.Error("the window got the password")
	}

	// An escalation also goes to the escalation address; a subject can't add a header.
	n.deliver(note{title: "Still down\r\nBcc: evil@example.com", text: "x", bad: true, at: time.Now(), kind: "escalate"}, false)
	got = s.msgs()
	if len(got) != 2 || strings.Join(got[1].to, ",") != "manager@example.com,noc@example.com" {
		t.Fatalf("escalation went to %+v", got[1].to)
	}
	msg, _ = mail.ReadMessage(strings.NewReader(got[1].data))
	if msg.Header.Get("Bcc") != "" {
		t.Error("a line break in the subject added a header")
	}

	// A wrong password says so, without the password.
	s.pw = "another"
	err = n.Test("email")
	if err == nil || !strings.Contains(err.Error(), "refused the user or password") || strings.Contains(err.Error(), fakeMailPW) {
		t.Errorf("wrong password: %v", err)
	}
}

func TestEmailWithAppTokenOverTLS(t *testing.T) {
	s := startSMTP(t, true)
	asked := 0
	idp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		asked++
		if r.Form.Get("client_secret") != fakeAppSecret || r.Form.Get("scope") != mailScope || r.Form.Get("grant_type") != "client_credentials" {
			w.WriteHeader(401)
			fmt.Fprint(w, `{"error":"invalid_client","error_description":"AADSTS7000215: Invalid client secret provided.\r\nTrace"}`)
			return
		}
		fmt.Fprintf(w, `{"access_token":%q,"expires_in":3599}`, fakeAccessCode)
	}))
	defer idp.Close()
	old := tokenURL
	tokenURL = func(string) string { return idp.URL }
	defer func() { tokenURL = old }()

	n := newTestNotifier(t)
	err := n.Change(AlertChange{Email: &mailChange{MailConf: MailConf{On: true, Host: "127.0.0.1", Port: s.port(), Security: "tls", Auth: "oauth",
		Tenant: "example.onmicrosoft.com", ClientID: fakeClientID, Secret: fakeAppSecret, From: "fanar@example.com", To: []string{"noc@example.com"}, Reports: []string{"boss@example.com"}}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := n.Test("email"); err != nil {
		t.Fatal(err)
	}
	n.deliver(note{title: "Weekly report", text: "All good", at: time.Now(), kind: "report", files: []attachment{{name: "report.pdf", ctype: "application/pdf", data: []byte("%PDF-1.4 test")}}}, false)
	got := s.msgs()
	if len(got) != 2 || asked != 1 || got[1].to[0] != "boss@example.com" {
		t.Fatalf("got %+v, asked %d", got, asked)
	}
	msg, _ := mail.ReadMessage(strings.NewReader(got[1].data))
	_, params, _ := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	mr := multipart.NewReader(msg.Body, params["boundary"])
	mr.NextPart()
	p, err := mr.NextPart()
	if err != nil || p.FileName() != "report.pdf" {
		t.Fatalf("attachment: %v %v", err, p)
	}
	data, _ := io.ReadAll(base64.NewDecoder(base64.StdEncoding, p))
	if string(data) != "%PDF-1.4 test" {
		t.Errorf("attachment holds %q", data)
	}

	// A wrong secret: Microsoft's reason, not the secret.
	n.Change(AlertChange{Email: &mailChange{MailConf: MailConf{On: true, Host: "127.0.0.1", Port: s.port(), Security: "tls", Auth: "oauth",
		Tenant: "example.onmicrosoft.com", ClientID: fakeClientID, Secret: "TEST-not-a-real-wrong-secret", From: "fanar@example.com", To: []string{"noc@example.com"}}}})
	err = n.Test("email")
	if err == nil || !strings.Contains(err.Error(), "AADSTS7000215") || strings.Contains(err.Error(), "wrong-secret") || strings.Contains(err.Error(), "Trace") {
		t.Errorf("wrong secret: %v", err)
	}
}

func TestEmailChecksInput(t *testing.T) {
	n := newTestNotifier(t)
	for _, m := range []MailConf{
		{On: true, Host: "smtp.example.com", From: "x@example.com"},                                                     // nobody to send to
		{Host: "bad host", From: "x@example.com"},                                                                       // host
		{Host: "smtp.example.com", From: "x@example.com", To: []string{"a@b.c\r\nBcc: z@y.x"}},                          // injection
		{Host: "smtp.example.com", Security: "none", Auth: "password", User: "u", Password: "p", From: "x@example.com"}, // password in clear
		{Host: "smtp.example.com", Auth: "oauth", ClientID: "not-a-guid", From: "x@example.com"},
		{On: true, Host: "smtp.example.com", Auth: "oauth", Tenant: "example.com", ClientID: fakeClientID, From: "x@example.com", To: []string{"a@example.com"}}, // no secret
	} {
		if err := n.Change(AlertChange{Email: &mailChange{MailConf: m}}); err == nil {
			t.Errorf("accepted %+v", m)
		}
	}
	// No sign-in, through a relay, with the port filled in.
	if err := n.Change(AlertChange{Email: &mailChange{MailConf: MailConf{Host: "relay.example.com", Security: "starttls", From: "relay@example.com", To: []string{"a@example.com"}}}}); err != nil {
		t.Fatal(err)
	}
	if v := n.View().Email; v.Port != 587 || v.Auth != "none" {
		t.Errorf("defaults: %+v", v)
	}
	// An empty password keeps the saved one; switching to no sign-in drops it.
	n.Change(AlertChange{Email: &mailChange{MailConf: MailConf{Host: "smtp.example.com", Auth: "password", User: "u@example.com", Password: fakeMailPW, From: "u@example.com", To: []string{"a@example.com"}}}})
	n.Change(AlertChange{Email: &mailChange{MailConf: MailConf{On: true, Host: "smtp.example.com", Auth: "password", User: "u@example.com", From: "u@example.com", To: []string{"a@example.com"}}}})
	if n.conf.Email.Password != fakeMailPW || !n.conf.Email.On {
		t.Error("an empty password box dropped the saved password")
	}
	n.Change(AlertChange{Email: &mailChange{MailConf: MailConf{Host: "smtp.example.com", Auth: "none", From: "u@example.com", To: []string{"a@example.com"}}}})
	if n.conf.Email.Password != "" {
		t.Error("the password stayed after switching to no sign-in")
	}
	b, _ := os.ReadFile(n.path)
	if strings.Contains(string(b), fakeMailPW) {
		t.Error("the file still holds the password")
	}
}
