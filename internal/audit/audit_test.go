package audit

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLogKeepsAndReloads(t *testing.T) {
	p := filepath.Join(t.TempDir(), "audit.jsonl")
	l, err := Open(p, "")
	if err != nil {
		t.Fatal(err)
	}
	l.Add(Entry{User: "ahmed", IP: "192.0.2.5", Action: "login", OK: true})
	l.Add(Entry{User: "bad\nname", Action: "login-failed"})
	l.Close()
	fi, _ := os.Stat(p)
	if fi.Mode().Perm()&0o077 != 0 && os.PathSeparator == '/' {
		t.Errorf("audit file is %v, want 0600", fi.Mode().Perm())
	}
	l, _ = Open(p, "")
	defer l.Close()
	r := l.Recent()
	if len(r) != 2 || r[0].User != "ahmed" || strings.Contains(r[1].User, "\n") {
		t.Errorf("got %+v", r)
	}
}

func TestNilLogIsQuiet(t *testing.T) {
	var l *Log
	l.Add(Entry{Action: "x"})
	if len(l.Recent()) != 0 {
		t.Error("nil log returned entries")
	}
}

func TestSyslog(t *testing.T) {
	c, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	defer c.Close()
	l, err := Open(filepath.Join(t.TempDir(), "a.jsonl"), c.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	l.Add(Entry{User: "ahmed", IP: "192.0.2.5", Action: "login-failed"})
	c.SetDeadline(time.Now().Add(2 * time.Second))
	b := make([]byte, 1024)
	n, _, err := c.ReadFrom(b)
	if err != nil {
		t.Fatal(err)
	}
	got := string(b[:n])
	if !strings.HasPrefix(got, "<36>1 ") || !strings.Contains(got, "login-failed user=ahmed ip=192.0.2.5 ok=false") {
		t.Errorf("syslog line %q", got)
	}
}
