package checks

import (
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"fanar/internal/core"
)

// These run the real TCP and web checks against servers on this machine.
// Ping is left out: it needs root on Linux and macOS.

const quick = 1500 * time.Millisecond

func openPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

// closedPort returns a port that nothing listens on.
func closedPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	return p
}

func site(t *testing.T, code int, tls bool) string {
	t.Helper()
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ua := r.Header.Get("User-Agent"); !strings.HasPrefix(ua, "Fanar/") {
			t.Errorf("user agent %q", ua)
		}
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("a check must never send credentials")
		}
		w.WriteHeader(code)
	})
	var s *httptest.Server
	if tls {
		s = httptest.NewTLSServer(h) // self-signed, like most device pages
	} else {
		s = httptest.NewServer(h)
	}
	t.Cleanup(s.Close)
	return s.URL
}

func TestTCPCheck(t *testing.T) {
	if p := tcpPart("127.0.0.1", openPort(t), quick); !p.OK || p.Name == "" || p.Ms < 0 {
		t.Errorf("open port: %+v", p)
	}
	p := tcpPart("127.0.0.1", closedPort(t), quick)
	if p.OK || p.Note != "refused" {
		t.Errorf("closed port: %+v", p)
	}
}

func TestWebCheck(t *testing.T) {
	cases := []struct {
		code int
		tls  bool
		ok   bool
	}{
		{200, false, true},
		{302, false, true}, // a redirect to a login page still answers
		{401, false, true}, // so does a page that asks for a password
		{404, false, true},
		{500, false, false},
		{503, false, false},
		{200, true, true}, // self-signed certificate
		{502, true, false},
	}
	for _, c := range cases {
		p := httpPart(site(t, c.code, c.tls), quick)
		if p.OK != c.ok || !strings.HasPrefix(p.Note, "HTTP "+strconv.Itoa(c.code)) {
			t.Errorf("HTTP %d tls=%v: %+v", c.code, c.tls, p)
		}
	}
	if p := httpPart("http://127.0.0.1:"+strconv.Itoa(closedPort(t))+"/", quick); p.OK || p.Note != "refused" {
		t.Errorf("nothing listening: %+v", p)
	}
}

func TestWebCheckTimesOut(t *testing.T) {
	block := make(chan struct{})
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-block:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(func() { close(block); s.Close() })
	began := time.Now()
	p := httpPart(s.URL, 200*time.Millisecond) // waits at least 5 s for a web page
	if p.OK || p.Note != "no answer" {
		t.Errorf("hung page: %+v", p)
	}
	if d := time.Since(began); d > 8*time.Second {
		t.Errorf("took %v", d)
	}
}

func TestProbeRunsEveryCheck(t *testing.T) {
	up, down := openPort(t), closedPort(t)
	d := core.Device{Addr: "127.0.0.1", TCP: []int{up, down}, HTTP: site(t, 200, false)}
	parts := Probe(d, quick)
	if len(parts) != 3 {
		t.Fatalf("want 3 parts, got %+v", parts)
	}
	want := []struct {
		name string
		ok   bool
	}{{"TCP " + strconv.Itoa(up), true}, {"TCP " + strconv.Itoa(down), false}, {"Web page", true}}
	for i, w := range want {
		if parts[i].Name != w.name || parts[i].OK != w.ok {
			t.Errorf("part %d: %+v, want %v", i, parts[i], w)
		}
	}
	if Probe(core.Device{}, quick) != nil {
		t.Error("a device with nothing to check should return nothing")
	}
}

func TestNetErrWords(t *testing.T) {
	for in, want := range map[string]string{
		"dial tcp: connect: connection refused":               "refused",
		"dial tcp: connect: no route to host":                 "no route to it",
		"read: connection reset by peer":                      "connection reset",
		"remote error: tls: handshake failure":                "TLS handshake failed",
		"unexpected EOF":                                      "closed without an answer",
		"something nobody has seen before":                    "failed",
		"wsarecv: An existing connection was forcibly closed": "connection reset",
	} {
		if got := netErr(errString(in)); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

type errString string

func (e errString) Error() string { return string(e) }

func TestTLSCert(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	host, port, _ := net.SplitHostPort(u.Host)
	p, _ := strconv.Atoi(port)
	c, err := TLSCert(host, p, "", 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if c.NotAfter < time.Now().Unix() || c.Subject == "" && c.Issuer == "" {
		t.Errorf("%+v", c)
	}
	if _, err := TLSCert(host, closedPort(t), "", time.Second); err == nil {
		t.Error("a closed port gave a certificate")
	}
}
