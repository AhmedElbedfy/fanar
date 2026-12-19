package app

import (
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

// listen must bind to this PC only, and must spot a Fanar already running.
func TestListenIsLocalOnly(t *testing.T) {
	ln, host, running := listen(18470)
	if ln == nil || running {
		t.Skip("no free port here")
	}
	defer ln.Close()
	if !strings.HasPrefix(host, "127.0.0.1:") || !strings.HasPrefix(ln.Addr().String(), "127.0.0.1:") {
		t.Errorf("listens on %s (%s), want 127.0.0.1 only", ln.Addr(), host)
	}
}

func TestListenFindsRunningFanar(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	defer ln.Close()
	go http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"app":"fanar","version":"0"}`))
	}))
	port := ln.Addr().(*net.TCPAddr).Port
	got, host, running := listen(port)
	if got != nil {
		got.Close()
	}
	if !running || host != ln.Addr().String() {
		t.Errorf("running=%v host=%s, want the Fanar on %s", running, host, ln.Addr())
	}
}

func TestOpenDataUsesTheFolderGiven(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	s, got, err := openData(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if got != dir || s.Path("fanar.json") != filepath.Join(dir, "fanar.json") {
		t.Errorf("got %s", got)
	}
}

func TestSetupCodeShape(t *testing.T) {
	a, b := setupCode(), setupCode()
	if len(a) != 14 || a[4] != '-' || a[9] != '-' || a == b || strings.ToUpper(a) != a {
		t.Errorf("codes %q %q", a, b)
	}
}
