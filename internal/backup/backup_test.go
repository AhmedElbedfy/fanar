package backup

import (
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"fanar/internal/core"
)

// fakeDevice is an SSH server that answers like a FortiGate or a Cisco
// switch, with a pager, on 127.0.0.1. Only show commands work.
type fakeDevice struct {
	kind   string
	config func() string
	addr   string
	mu     sync.Mutex
	typed  []string
	ln     net.Listener
}

func newFake(t *testing.T, kind, user, pw string, pub ssh.PublicKey, config func() string) *fakeDevice {
	t.Helper()
	_, hk, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(hk)
	cfg := &ssh.ServerConfig{
		PasswordCallback: func(c ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
			if c.User() == user && pw != "" && string(p) == pw {
				return nil, nil
			}
			return nil, fmt.Errorf("no")
		},
		PublicKeyCallback: func(c ssh.ConnMetadata, k ssh.PublicKey) (*ssh.Permissions, error) {
			if c.User() == user && pub != nil && string(k.Marshal()) == string(pub.Marshal()) {
				return nil, nil
			}
			return nil, fmt.Errorf("no")
		},
	}
	cfg.AddHostKey(signer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeDevice{kind: kind, config: config, addr: ln.Addr().String(), ln: ln}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go f.serve(c, cfg)
		}
	}()
	return f
}

func (f *fakeDevice) port() int {
	_, p, _ := net.SplitHostPort(f.addr)
	var n int
	fmt.Sscan(p, &n)
	return n
}

func (f *fakeDevice) serve(c net.Conn, cfg *ssh.ServerConfig) {
	_, chans, reqs, err := ssh.NewServerConn(c, cfg)
	if err != nil {
		return
	}
	go ssh.DiscardRequests(reqs)
	for nc := range chans {
		ch, rq, _ := nc.Accept()
		go func() {
			for r := range rq {
				r.Reply(r.Type == "pty-req" || r.Type == "shell", nil)
			}
		}()
		go f.shell(ch)
	}
}

func (f *fakeDevice) shell(ch ssh.Channel) {
	defer ch.Close()
	prompt := "FGT-TEST # "
	if f.kind == Cisco {
		prompt = "SW-TEST#"
	}
	pager := true
	fmt.Fprint(ch, "Welcome\r\n"+prompt)
	buf := make([]byte, 1)
	var line []byte
	read := func() (byte, bool) { n, err := ch.Read(buf); return buf[0], err == nil && n == 1 }
	for {
		b, ok := read()
		if !ok {
			return
		}
		if b != '\n' {
			line = append(line, b)
			continue
		}
		cmd := strings.TrimSpace(string(line))
		line = nil
		f.mu.Lock()
		f.typed = append(f.typed, cmd)
		f.mu.Unlock()
		switch {
		case cmd == "exit":
			return
		case cmd == "terminal length 0":
			pager = false
		case cmd == "show" && f.kind == Forti, cmd == "show running-config" && f.kind == Cisco:
			out := f.config()
			if f.kind == Cisco {
				out = "Building configuration...\n\nCurrent configuration : 999 bytes\n" + out
			}
			for i, l := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
				if pager && i > 0 && i%7 == 0 {
					fmt.Fprint(ch, " --More-- ")
					if b, ok := read(); !ok || b != ' ' {
						return
					}
					fmt.Fprint(ch, "\r          \r")
				}
				fmt.Fprint(ch, l+"\r\n")
			}
		case cmd != "":
			fmt.Fprint(ch, "Command fail. Return code -61\r\n")
		}
		fmt.Fprint(ch, prompt)
	}
}

const fortiConf = `#config-version=FGT60F-7.2.8-FW-build1639-240313:opmode=0:vdom=0:user=fanar
#conf_file_ver=%d
#buildno=1639
config system global
    set hostname "FGT-TEST"
    set admintimeout 30
end
config system admin
    edit "admin"
        set accprofile "super_admin"
        set password ENC SH2%s
    next
end
config vpn ipsec phase1-interface
    edit "to-hq"
        set psksecret ENC %s
        set keylife 28800
    next
end
config system snmp community
    edit 1
        set name "dev-community-123"
    next
end
config firewall address
    edit "branch-lan"
        set subnet 192.0.2.0 255.255.255.0
    next
end
`

func setup(t *testing.T) (*Manager, string) {
	dir := t.TempDir()
	m, err := New(filepath.Join(dir, "backup.json"), filepath.Join(dir, "backups"))
	if err != nil {
		t.Fatal(err)
	}
	return m, dir
}

func TestFortiGateBackup(t *testing.T) {
	n, subnet := 0, "192.0.2.0 255.255.255.0"
	m, dir := setup(t)
	if err := m.SetLogin(LoginChange{Name: "Backup", User: "fanar", NewKey: true}); err != nil {
		t.Fatal(err)
	}
	v := m.View()
	pub, _, _, _, err := ssh.ParseAuthorizedKey([]byte(v.Logins[0].Public))
	if err != nil {
		t.Fatalf("public key %q: %v", v.Logins[0].Public, err)
	}
	dev := newFake(t, Forti, "fanar", "", pub, func() string {
		n++ // the ENC values and the file version change every time, as on a real FortiGate
		return strings.Replace(fmt.Sprintf(fortiConf, n, strings.Repeat("x", n), strings.Repeat("y", n)), "192.0.2.0 255.255.255.0", subnet, 1)
	})
	c := core.DefaultConfig()
	c.Devices = []core.Device{{ID: "fw1", Name: "Branch FortiGate", Addr: "127.0.0.1"}}
	m.Sync(c)
	var evs []core.Event
	var alerts int
	m.Report = func(ev core.Event, alert bool) {
		evs = append(evs, ev)
		if alert {
			alerts++
		}
	}
	if err := m.SetDevice("fw1", DevConf{On: true, Login: v.Logins[0].ID, Kind: Forti, Port: dev.port()}); err != nil {
		t.Fatal(err)
	}

	// The night never saves a new device's SSH key; an admin's press does.
	if r := m.Run("fw1", false); r.OK || !strings.Contains(r.Error, "Back up now") {
		t.Fatalf("first run by the night: %+v", r)
	}
	r := m.Run("fw1", true)
	if !r.OK || !r.Changed {
		t.Fatalf("first backup: %+v", r)
	}
	if hk := m.View().Devices[0].HostKey; !strings.HasPrefix(hk, "SHA256:") {
		t.Errorf("host key not saved: %q", hk)
	}
	for _, typed := range dev.typed {
		if typed != "show" && typed != "exit" {
			t.Errorf("Fanar typed %q", typed)
		}
	}

	// On disk it is encrypted.
	files, _ := filepath.Glob(filepath.Join(dir, "backups", "fw1", "*.cfg"))
	if len(files) != 1 {
		t.Fatalf("files: %v", files)
	}
	raw, _ := os.ReadFile(files[0])
	if strings.Contains(string(raw), "hostname") || strings.Contains(string(raw), "config system") {
		t.Error("a version is stored as plain text")
	}

	// The same configuration with new ENC values is not a change.
	if r := m.Run("fw1", false); !r.OK || r.Changed {
		t.Fatalf("second backup: %+v", r)
	}
	// A real change is.
	subnet = "198.51.100.0 255.255.255.0"
	r = m.Run("fw1", false)
	if !r.OK || !r.Changed || r.Added != 1 || r.Removed != 1 {
		t.Fatalf("changed backup: %+v", r)
	}
	vs, _ := m.Versions("fw1")
	if len(vs) != 2 || vs[0].Added != 1 {
		t.Fatalf("versions: %+v", vs)
	}
	d, _ := m.Compare("fw1", vs[1].T, vs[0].T)
	add, del := Count(d)
	if add != 1 || del != 1 {
		t.Errorf("compare: %+v", d)
	}
	txt, _ := m.Text("fw1", vs[0].T, false)
	if strings.Contains(txt, "ENC x") || strings.Contains(txt, "ENC y") || strings.Contains(txt, "dev-community-123") || !strings.Contains(txt, "set keylife 28800") || !strings.Contains(txt, "set hostname \"FGT-TEST\"") {
		t.Errorf("masked text:\n%s", txt)
	}
	if raw, _ := m.Text("fw1", vs[0].T, true); !strings.Contains(raw, "ENC SH2") {
		t.Error("the raw text lost its values")
	}
	if len(evs) != 3 || evs[0].To != "failed" || evs[2].To != "changed" || alerts != 1 {
		t.Errorf("events: %+v alerts %d", evs, alerts)
	}

	// Another server at the same address: refused, and one alert.
	dev2 := newFake(t, Forti, "fanar", "", pub, func() string { return fmt.Sprintf(fortiConf, 1, "a", "b") })
	m.SetDevice("fw1", DevConf{On: true, Login: v.Logins[0].ID, Kind: Forti, Port: dev2.port()})
	for range 2 {
		if r := m.Run("fw1", false); r.OK || !strings.Contains(r.Error, "SSH key changed") {
			t.Fatalf("other host key: %+v", r)
		}
	}
	if alerts != 2 {
		t.Errorf("alerts after two failures: %d", alerts)
	}
	if len(dev2.typed) != 0 {
		t.Error("Fanar typed something to a device whose key changed")
	}
	// An admin trusts the new key.
	m.Trust("fw1")
	if r := m.Run("fw1", true); !r.OK {
		t.Errorf("after trust: %+v", r)
	}

	// After a restart the key for the files still opens them.
	m2, err := New(filepath.Join(dir, "backup.json"), filepath.Join(dir, "backups"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m2.Text("fw1", vs[0].T, false); err != nil {
		t.Errorf("after a restart: %v", err)
	}
}

func TestCiscoPassword(t *testing.T) {
	m, _ := setup(t)
	conf := "!\nversion 15.2\nhostname SW-TEST\nenable secret 9 $9$abcdefg\nusername admin privilege 15 secret 9 $9$hijklmn\nsnmp-server community dev-community-123 RO\ninterface Gi1/0/1\n description uplink\n!\nend\n"
	dev := newFake(t, Cisco, "fanar", "Backup-Pass-123", nil, func() string { return conf })
	m.SetLogin(LoginChange{Name: "Switches", User: "fanar", Password: "wrong-pass"})
	id := m.View().Logins[0].ID
	c := core.DefaultConfig()
	c.Devices = []core.Device{{ID: "sw1", Name: "Core switch", Addr: "127.0.0.1"}}
	m.Sync(c)
	m.SetDevice("sw1", DevConf{On: true, Login: id, Kind: Cisco, Port: dev.port()})
	if r := m.Run("sw1", true); r.OK || !strings.Contains(r.Error, "refused") || strings.Contains(r.Error, "wrong-pass") {
		t.Fatalf("wrong password: %+v", r)
	}
	m.SetLogin(LoginChange{ID: id, Name: "Switches", User: "fanar", Password: "Backup-Pass-123"})
	r := m.Run("sw1", true)
	if !r.OK {
		t.Fatalf("cisco: %+v", r)
	}
	vs, _ := m.Versions("sw1")
	txt, _ := m.Text("sw1", vs[0].T, false)
	for _, bad := range []string{"$9$abcdefg", "$9$hijklmn", "dev-community-123"} {
		if strings.Contains(txt, bad) {
			t.Errorf("%s not masked:\n%s", bad, txt)
		}
	}
	if !strings.Contains(txt, "hostname SW-TEST") || !strings.HasSuffix(strings.TrimSpace(txt), "end") {
		t.Errorf("cisco text:\n%s", txt)
	}
	if strings.Join(dev.typed, "|") != "terminal length 0|terminal width 0|show running-config|exit" {
		t.Errorf("typed: %q", dev.typed)
	}
}

func TestNightOnce(t *testing.T) {
	m, _ := setup(t)
	var runs atomic.Int32 // the night's backups run side by side
	m.Fetch = func(string, int, string, Login, string, time.Duration) (string, string, error) {
		runs.Add(1)
		return "", "", fmt.Errorf("unreachable")
	}
	m.SetLogin(LoginChange{Name: "x", User: "fanar", Password: "Backup-Pass-123"})
	c := core.DefaultConfig()
	c.Devices = []core.Device{{ID: "a", Name: "A", Addr: "192.0.2.1"}, {ID: "b", Name: "B", Addr: "192.0.2.2"}}
	m.Sync(c)
	for _, id := range []string{"a", "b"} {
		m.SetDevice(id, DevConf{On: true, Login: m.View().Logins[0].ID, Kind: Forti})
		m.mu.Lock()
		d := m.conf.Devices[id]
		d.HostKey = "SHA256:test"
		m.conf.Devices[id] = d
		m.mu.Unlock()
	}
	at := time.Date(2026, 12, 20, 2, 0, 0, 0, time.Local)
	m.Night(at.Add(-time.Hour))
	m.Night(at)
	m.Night(at.Add(10 * time.Minute))
	if n := runs.Load(); n != 2 {
		t.Errorf("runs: %d", n)
	}
}

func TestMask(t *testing.T) {
	in := "set password ENC abc\nset psksecret ENC def\nset keylife 28800\nset comments \"password policy\"\nusername bob privilege 15 secret 5 $1$xyz\nsnmp-server community public RO\n key 7 0822455D0A16\ncrypto isakmp key MySecret address 192.0.2.9\ninterface Vlan1\n"
	out := Mask(in)
	for _, bad := range []string{"abc", "def", "$1$xyz", "public RO", "0822455D0A16", "MySecret"} {
		if strings.Contains(out, bad) {
			t.Errorf("%q still there:\n%s", bad, out)
		}
	}
	for _, good := range []string{"set keylife 28800", "set comments \"password policy\"", "interface Vlan1"} {
		if !strings.Contains(out, good) {
			t.Errorf("%q lost:\n%s", good, out)
		}
	}
}

func TestDiff(t *testing.T) {
	a := "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"
	b := "1\n2\n3\n4\nfive\n6\n7\n8\n9\n10\n11\n"
	d := Diff(a, b)
	add, del := Count(d)
	if add != 2 || del != 1 {
		t.Errorf("diff: %+v", d)
	}
	if d[0].Text != "2" || d[0].A != 2 {
		t.Errorf("context should start 3 lines before: %+v", d[0])
	}
}
