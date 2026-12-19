package forward

import (
	"bufio"
	"encoding/json"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fanar/internal/audit"
	"fanar/internal/core"
)

func TestUDPEventsAndAudit(t *testing.T) {
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	defer pc.Close()
	port := pc.LocalAddr().(*net.UDPAddr).Port
	f := New(filepath.Join(t.TempDir(), "forward.json"))
	stop := make(chan struct{})
	defer close(stop)
	go f.Run(stop)

	f.Event(core.Event{T: 1, Kind: "dev", Dev: "br7", Name: "Branch 7", From: "up", To: "down"}) // off: dropped
	if err := f.Change(Conf{On: true, Host: "127.0.0.1", Port: port, Events: true}); err != nil {
		t.Fatal(err)
	}
	f.Event(core.Event{T: time.Now().Unix(), Kind: "dev", Dev: "br7", Name: "Branch 7\nfake line", From: "up", To: "down", Reason: "no answer"})
	f.Audit(audit.Entry{T: time.Now().Unix(), Action: "login-failed", User: "x"}) // audit not chosen: dropped
	buf := make([]byte, 4096)
	pc.SetReadDeadline(time.Now().Add(3 * time.Second))
	n, _, err := pc.ReadFrom(buf)
	if err != nil {
		t.Fatal(err)
	}
	got := string(buf[:n])
	head, js, ok := strings.Cut(got, " fanar: ")
	if !ok || !strings.HasPrefix(head, "<132>") || strings.Count(got, "\n") != 0 {
		t.Fatalf("line: %q", got)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(js), &m); err != nil || m["device"] != "Branch 7\nfake line" || m["to"] != "down" || m["level"] != "alert" || m["fanar"] != "event" {
		t.Errorf("json: %v %v", err, m)
	}
	if f.View().Last.N != 1 {
		t.Errorf("view: %+v", f.View().Last)
	}
	if err := f.Test(); err != nil {
		t.Fatal(err)
	}
}

func TestTCPAuditLines(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	defer ln.Close()
	lines := make(chan string, 4)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		sc := bufio.NewScanner(c)
		for sc.Scan() {
			lines <- sc.Text()
		}
	}()
	f := New(filepath.Join(t.TempDir(), "forward.json"))
	stop := make(chan struct{})
	defer close(stop)
	go f.Run(stop)
	if err := f.Change(Conf{On: true, Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, Proto: "tcp", Audit: true}); err != nil {
		t.Fatal(err)
	}
	f.Audit(audit.Entry{T: time.Now().Unix(), Action: "login-failed", User: "junior", IP: "10.0.0.5", Detail: "wrong password"})
	f.Event(core.Event{T: time.Now().Unix(), Kind: "dev", To: "down"}) // events not chosen
	select {
	case l := <-lines:
		_, js, _ := strings.Cut(l, " fanar: ")
		var m map[string]any
		json.Unmarshal([]byte(js), &m)
		if m["action"] != "login-failed" || m["srcip"] != "10.0.0.5" || m["ok"] != false || !strings.HasPrefix(l, "<132>") {
			t.Errorf("line: %s", l)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("nothing arrived")
	}
	select {
	case l := <-lines:
		t.Errorf("an event went out: %s", l)
	case <-time.After(300 * time.Millisecond):
	}
}

func TestChangeChecks(t *testing.T) {
	f := New(filepath.Join(t.TempDir(), "forward.json"))
	for _, c := range []Conf{{On: true}, {Host: "bad host"}, {Host: "x.example", Port: 70000}, {On: true, Host: "x.example"}} {
		if f.Change(c) == nil {
			t.Errorf("accepted %+v", c)
		}
	}
	if err := f.Change(Conf{Host: "wazuh.example", Events: true}); err != nil || f.View().Port != 514 || f.View().Proto != "udp" {
		t.Errorf("defaults: %v %+v", err, f.View())
	}
	g := New(f.path)
	if g.View().Host != "wazuh.example" {
		t.Error("not saved")
	}
	if level(core.Event{Kind: "dev", To: "down", Maint: true}) != "info" || level(core.Event{Kind: "wan", To: "poor"}) != "warning" || level(core.Event{Kind: "escalate"}) != "alert" {
		t.Error("levels")
	}
}
