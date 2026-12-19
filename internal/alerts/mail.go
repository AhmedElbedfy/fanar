package alerts

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"net/smtp"
	"net/textproto"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"fanar/internal/core"
)

// Email through an SMTP server, such as Office 365 (smtp.office365.com, port
// 587, STARTTLS) or the office relay.
//
// Three ways to sign in:
//   - none: a relay that knows this server by its address (an Office 365
//     connector, or the office mail server). No password is kept.
//   - password: SMTP AUTH with a user and password. Office 365 turns this off
//     by default at the end of December 2026; an admin can turn it back on
//     for one mailbox, but Microsoft will remove it later.
//   - oauth: an app registered in Entra ID signs in with its own secret
//     (client credentials) and gets a token for SMTP (XOAUTH2).
//
// The password and the app secret are keys: they live in alerts.json with the
// other keys, sealed with DPAPI on Windows, and the window only sees whether
// they are saved.

type MailConf struct {
	On       bool     `json:"on"`
	Host     string   `json:"host"`
	Port     int      `json:"port"`
	Security string   `json:"security"` // starttls, tls, none
	Auth     string   `json:"auth"`     // none, password, oauth
	User     string   `json:"user"`
	Password string   `json:"password"` // key
	Tenant   string   `json:"tenant"`   // Entra ID tenant id or domain
	ClientID string   `json:"clientId"`
	Secret   string   `json:"secret"` // key: the app's client secret
	From     string   `json:"from"`
	To       []string `json:"to"`       // every alert
	Escalate []string `json:"escalate"` // also gets escalations
	Reports  []string `json:"reports"`  // the weekly report; empty = To
}

var (
	hostRe   = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)
	mailRe   = regexp.MustCompile(`^[A-Za-z0-9.!#$%&'*+/=?^_{|}~-]{1,64}@[A-Za-z0-9]([A-Za-z0-9-]{0,62}[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]{0,62}[A-Za-z0-9])?)+$`)
	tenantRe = regexp.MustCompile(`^[A-Za-z0-9.-]{3,100}$`)
	guidRe   = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

// Tests point these at local servers.
var (
	tokenURL = func(tenant string) string {
		return "https://login.microsoftonline.com/" + url.PathEscape(tenant) + "/oauth2/v2.0/token"
	}
	mailRoots *x509.CertPool // nil: the system's trusted roots
)

const mailScope = "https://outlook.office365.com/.default"

// cleanMail checks a mail change and fills in defaults.
func cleanMail(m MailConf) (MailConf, error) {
	m.Host, m.User, m.From = strings.TrimSpace(m.Host), strings.TrimSpace(m.User), strings.TrimSpace(m.From)
	m.Tenant, m.ClientID = strings.TrimSpace(m.Tenant), strings.TrimSpace(m.ClientID)
	if m.Host != "" && !hostRe.MatchString(m.Host) {
		return m, errors.New("The mail server is a host name or an IP address, like smtp.office365.com.")
	}
	switch m.Security {
	case "starttls", "tls", "none":
	default:
		m.Security = "starttls"
	}
	if m.Port == 0 {
		m.Port = map[string]int{"starttls": 587, "tls": 465, "none": 25}[m.Security]
	}
	if m.Port < 1 || m.Port > 65535 {
		return m, errors.New("The port is a number from 1 to 65535, usually 587.")
	}
	switch m.Auth {
	case "none", "password", "oauth":
	default:
		m.Auth = "none"
	}
	if m.Auth != "none" && m.Security == "none" {
		return m, errors.New("Fanar sends a password or a token only over TLS. Pick STARTTLS or TLS.")
	}
	if m.From != "" && !mailRe.MatchString(m.From) {
		return m, errors.New("The sender is one email address, like fanar@example.com.")
	}
	if m.Auth == "password" && m.User != "" && strings.ContainsAny(m.User, "\r\n\x00") {
		return m, errors.New("The user name has a character that can't be sent.")
	}
	if m.Auth == "oauth" {
		if m.Tenant != "" && !tenantRe.MatchString(m.Tenant) {
			return m, errors.New("The tenant is its id or its domain, like yourcompany.onmicrosoft.com.")
		}
		if m.ClientID != "" && !guidRe.MatchString(m.ClientID) {
			return m, errors.New("The application (client) id looks like 00000000-0000-0000-0000-000000000000.")
		}
	}
	for _, list := range []*[]string{&m.To, &m.Escalate, &m.Reports} {
		out := []string{}
		for _, a := range *list {
			if a = strings.TrimSpace(a); a == "" || slices.Contains(out, a) {
				continue
			}
			if !mailRe.MatchString(a) {
				return m, fmt.Errorf("%q is not an email address.", core.CutRunes(a, 60))
			}
			out = append(out, a)
		}
		if len(out) > 10 {
			return m, errors.New("Fanar sends to up to 10 addresses in each list.")
		}
		*list = out
	}
	if m.On {
		switch {
		case m.Host == "" || m.From == "" || len(m.To) == 0:
			return m, errors.New("Email needs a mail server, a sender and at least one address to send to.")
		case m.Auth == "password" && (m.User == "" || m.Password == ""):
			return m, errors.New("Signing in with a password needs the user and the password.")
		case m.Auth == "oauth" && (m.Tenant == "" || m.ClientID == "" || m.Secret == ""):
			return m, errors.New("Signing in with an app needs the tenant, the application id and the client secret.")
		}
	}
	return m, nil
}

// ---------- The message ----------

type attachment struct {
	name, ctype string
	data        []byte
}

// header values never hold a line break, so nothing can add a header.
func oneLine(s string) string {
	return strings.Join(strings.Fields(strings.NewReplacer("\r", " ", "\n", " ", "\x00", "").Replace(s)), " ")
}

func buildMail(from string, to []string, subject, body string, files []attachment) []byte {
	var b bytes.Buffer
	id := make([]byte, 12)
	rand.Read(id)
	h := func(k, v string) { b.WriteString(k + ": " + v + "\r\n") }
	h("From", mime.QEncoding.Encode("utf-8", "Fanar")+" <"+from+">")
	h("To", strings.Join(to, ", "))
	h("Subject", mime.QEncoding.Encode("utf-8", oneLine(subject)))
	h("Date", time.Now().Format(time.RFC1123Z))
	h("Message-ID", "<"+hex.EncodeToString(id)+"@fanar.local>")
	h("MIME-Version", "1.0")
	h("Auto-Submitted", "auto-generated")
	text := base64Lines([]byte(strings.ReplaceAll(body, "\n", "\r\n")))
	if len(files) == 0 {
		h("Content-Type", `text/plain; charset="utf-8"`)
		h("Content-Transfer-Encoding", "base64")
		b.WriteString("\r\n" + text)
		return b.Bytes()
	}
	mw := multipart.NewWriter(&b)
	h("Content-Type", `multipart/mixed; boundary="`+mw.Boundary()+`"`)
	b.WriteString("\r\n")
	p, _ := mw.CreatePart(textproto.MIMEHeader{"Content-Type": {`text/plain; charset="utf-8"`}, "Content-Transfer-Encoding": {"base64"}})
	p.Write([]byte(text))
	for _, f := range files {
		p, _ := mw.CreatePart(textproto.MIMEHeader{
			"Content-Type":              {f.ctype},
			"Content-Transfer-Encoding": {"base64"},
			"Content-Disposition":       {mime.FormatMediaType("attachment", map[string]string{"filename": f.name})},
		})
		p.Write([]byte(base64Lines(f.data)))
	}
	mw.Close()
	return b.Bytes()
}

func base64Lines(data []byte) string {
	s := base64.StdEncoding.EncodeToString(data)
	var b strings.Builder
	for len(s) > 76 {
		b.WriteString(s[:76] + "\r\n")
		s = s[76:]
	}
	b.WriteString(s + "\r\n")
	return b.String()
}

// ---------- Sending ----------

// tokens caches the app token until shortly before it ends.
type tokens struct {
	mu   sync.Mutex
	key  string
	tok  string
	ends time.Time
}

func (t *tokens) get(m MailConf, client *http.Client) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	key := m.Tenant + "|" + m.ClientID + "|" + m.Secret
	if t.key == key && time.Now().Before(t.ends) {
		return t.tok, nil
	}
	form := url.Values{"client_id": {m.ClientID}, "client_secret": {m.Secret}, "scope": {mailScope}, "grant_type": {"client_credentials"}}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "POST", tokenURL(m.Tenant), strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return "", errors.New("Microsoft sign-in could not be reached: " + core.Scrub(err.Error(), m.Secret))
	}
	defer res.Body.Close()
	var v struct {
		Token   string `json:"access_token"`
		Expires int    `json:"expires_in"`
		Error   string `json:"error"`
		Desc    string `json:"error_description"`
	}
	json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&v)
	if res.StatusCode != 200 || v.Token == "" {
		why := v.Error
		if why == "" {
			why = "HTTP " + strconv.Itoa(res.StatusCode)
		}
		if d, _, _ := strings.Cut(v.Desc, "\r"); d != "" {
			why += ": " + d
		}
		return "", errors.New("Microsoft refused the app sign-in: " + core.Scrub(core.CutRunes(why, 240), m.Secret))
	}
	t.key, t.tok, t.ends = key, v.Token, time.Now().Add(time.Duration(max(v.Expires-120, 60))*time.Second)
	return t.tok, nil
}

// sendMail sends one message. Every failure becomes a sentence without the
// password or the secret in it.
func (n *Notifier) sendMail(m MailConf, to []string, subject, body string, files []attachment) error {
	err := n.smtpSend(m, to, buildMail(m.From, to, subject, body, files))
	if err != nil {
		s := core.Scrub(core.Scrub(err.Error(), m.Password), m.Secret)
		return errors.New(core.CutRunes(s, 300))
	}
	return nil
}

func (n *Notifier) smtpSend(m MailConf, to []string, msg []byte) error {
	addr := net.JoinHostPort(m.Host, strconv.Itoa(m.Port))
	tc := &tls.Config{ServerName: m.Host, MinVersion: tls.VersionTLS12, RootCAs: mailRoots}
	d := &net.Dialer{Timeout: 20 * time.Second}
	var conn net.Conn
	var err error
	if m.Security == "tls" {
		conn, err = tls.DialWithDialer(d, "tcp", addr, tc)
	} else {
		conn, err = d.Dial("tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("The mail server %s could not be reached: %s", addr, plainNetErr(err))
	}
	conn.SetDeadline(time.Now().Add(90 * time.Second))
	c, err := smtp.NewClient(conn, m.Host)
	if err != nil {
		conn.Close()
		return fmt.Errorf("The mail server did not greet Fanar: %s", err)
	}
	defer c.Close()
	if err := c.Hello(helloName()); err != nil {
		return fmt.Errorf("The mail server refused the greeting: %s", err)
	}
	if m.Security == "starttls" {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return errors.New("The mail server does not offer STARTTLS. Pick TLS, or a server that offers it.")
		}
		if err := c.StartTLS(tc); err != nil {
			return fmt.Errorf("TLS with the mail server failed: %s", err)
		}
	}
	switch m.Auth {
	case "password":
		ok, mechs := c.Extension("AUTH")
		if !ok {
			return errors.New("The mail server does not ask for a sign-in. Pick \"No sign-in\".")
		}
		var a smtp.Auth = &loginAuth{m.User, m.Password}
		if !strings.Contains(" "+strings.ToUpper(mechs)+" ", " LOGIN ") {
			a = smtp.PlainAuth("", m.User, m.Password, m.Host)
		}
		if err := c.Auth(a); err != nil {
			return fmt.Errorf("The mail server refused the user or password: %s", err)
		}
	case "oauth":
		tok, err := n.tok.get(m, n.client)
		if err != nil {
			return err
		}
		if err := c.Auth(&xoauth2{m.From, tok}); err != nil {
			return fmt.Errorf("The mail server refused the app's token: %s. Check that the app has SMTP.SendAsApp and the mailbox allows it", err)
		}
	}
	if err := c.Mail(m.From); err != nil {
		return fmt.Errorf("The mail server refused the sender %s: %s", m.From, err)
	}
	for _, a := range to {
		if err := c.Rcpt(a); err != nil {
			return fmt.Errorf("The mail server refused %s: %s", a, err)
		}
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("The mail server refused the message: %s", err)
	}
	if _, err := w.Write(msg); err != nil {
		return fmt.Errorf("Sending the message failed: %s", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("The mail server refused the message: %s", err)
	}
	c.Quit()
	return nil
}

func plainNetErr(err error) string {
	s := err.Error()
	switch {
	case strings.Contains(s, "refused"):
		return "connection refused"
	case strings.Contains(s, "timeout") || strings.Contains(s, "deadline"):
		return "no answer"
	case strings.Contains(s, "no such host"):
		return "name not found in DNS"
	case strings.Contains(s, "certificate"):
		return "its certificate is not trusted: " + s
	}
	return s
}

func helloName() string {
	h, _ := os.Hostname()
	if h = strings.Map(func(r rune) rune {
		if r < 128 && (r == '-' || r == '.' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') {
			return r
		}
		return -1
	}, h); h == "" {
		h = "fanar"
	}
	return h
}

// loginAuth is AUTH LOGIN, which Office 365 asks for. It runs only over TLS.
type loginAuth struct{ user, pass string }

func (a *loginAuth) Start(s *smtp.ServerInfo) (string, []byte, error) {
	if !s.TLS {
		return "", nil, errors.New("not over TLS")
	}
	return "LOGIN", nil, nil
}

func (a *loginAuth) Next(from []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	switch q := strings.ToLower(strings.TrimSpace(string(from))); {
	case strings.HasPrefix(q, "user"):
		return []byte(a.user), nil
	case strings.HasPrefix(q, "pass"):
		return []byte(a.pass), nil
	}
	return nil, errors.New("unexpected question from the server")
}

// xoauth2 sends the app's token (Office 365 OAuth for SMTP).
type xoauth2 struct{ user, token string }

func (a *xoauth2) Start(s *smtp.ServerInfo) (string, []byte, error) {
	if !s.TLS {
		return "", nil, errors.New("not over TLS")
	}
	return "XOAUTH2", []byte("user=" + a.user + "\x01auth=Bearer " + a.token + "\x01\x01"), nil
}

func (a *xoauth2) Next(from []byte, more bool) ([]byte, error) {
	if more { // the server says why in a JSON challenge; an empty answer ends it
		return []byte{}, nil
	}
	return nil, nil
}
