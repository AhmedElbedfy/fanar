package https

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultIsOfficeOnly(t *testing.T) {
	c := Default()
	for _, ip := range []string{"10.1.2.3", "192.168.1.9", "172.20.0.1", "127.0.0.1", "::1", "::ffff:10.0.0.1"} {
		if !c.Allowed(netip.MustParseAddr(ip)) {
			t.Errorf("%s refused", ip)
		}
	}
	for _, ip := range []string{"192.0.2.10", "198.51.100.1", "8.8.8.8", "2001:db8::1"} {
		if c.Allowed(netip.MustParseAddr(ip)) {
			t.Errorf("%s allowed", ip)
		}
	}
}

func TestLoadWritesDefaultAndChecks(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "server.json")
	c, err := Load(p)
	if err != nil || c.Addr != ":8443" {
		t.Fatalf("%+v %v", c, err)
	}
	if _, err := os.Stat(p); err != nil {
		t.Error("server.json was not written")
	}
	for _, bad := range []string{`{"allow":["0.0.0.0/0"]}`, `{"allow":[]}`, `{"addr":"8443"}`, `{"cert":"a.pem"}`, `{"allow":["nope"]}`} {
		os.WriteFile(p, []byte(bad), 0o600)
		if _, err := Load(p); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	os.WriteFile(p, []byte(`{"addr":"192.0.2.10:9443","allow":["192.0.2.0/24"]}`), 0o600)
	if c, err := Load(p); err != nil || !c.Allowed(netip.MustParseAddr("192.0.2.77")) || c.Allowed(netip.MustParseAddr("10.0.0.1")) {
		t.Errorf("custom: %+v %v", c, err)
	}
}

func TestSelfSignedIsKeptAndTLS12(t *testing.T) {
	dir := t.TempDir()
	cfg, fp, err := Default().TLS(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MinVersion != tls.VersionTLS12 || len(strings.Split(fp, ":")) != 32 {
		t.Errorf("min %x, fingerprint %s", cfg.MinVersion, fp)
	}
	x, _ := x509.ParseCertificate(cfg.Certificates[0].Certificate[0])
	if len(x.IPAddresses) == 0 || x.NotAfter.Sub(x.NotBefore).Hours() > 826*24 {
		t.Errorf("cert %v %v", x.IPAddresses, x.NotAfter)
	}
	_, fp2, _ := Default().TLS(dir)
	if fp2 != fp {
		t.Error("a new certificate was made on the second start")
	}
	if fi, _ := os.Stat(filepath.Join(dir, "tls", "fanar.key")); os.PathSeparator == '/' && fi.Mode().Perm()&0o077 != 0 {
		t.Errorf("key file is %v", fi.Mode().Perm())
	}
}

func TestListsTakeTextToo(t *testing.T) {
	p := filepath.Join(t.TempDir(), "server.json")
	os.WriteFile(p, []byte(`{"allow":"192.0.2.0/24, 198.51.100.0/24","hosts":"fanar fanar.corp.example"}`), 0o600)
	c, err := Load(p)
	if err != nil || len(c.Allow) != 2 || !c.Allowed(netip.MustParseAddr("198.51.100.9")) || len(c.Hosts) != 2 || c.Hosts[1] != "fanar.corp.example" {
		t.Fatalf("%+v %v", c, err)
	}
	for _, bad := range []string{`{"allow":"0.0.0.0/0"}`, `{"allow":""}`, `{"allow":"192.0.2.15"}`, `{"hosts":5}`, `{"hosts":[1]}`} {
		os.WriteFile(p, []byte(bad), 0o600)
		if _, err := Load(p); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	os.WriteFile(p, []byte(`{"hosts":""}`), 0o600)
	if c, err := Load(p); err != nil || len(c.Hosts) != 0 || !c.HostAllowed("anything.example") {
		t.Errorf(`"hosts": "" should allow any name: %+v %v`, c, err)
	}
}

func TestDefaultIsNotShared(t *testing.T) {
	p := filepath.Join(t.TempDir(), "server.json")
	os.WriteFile(p, []byte(`{"allow":["192.0.2.0/24"]}`), 0o600)
	Load(p)
	Load(p)
	if c := Default(); len(c.Allow) != len(defaultAllow) || c.Allow[0] != "127.0.0.0/8" || defaultAllow[0] != "127.0.0.0/8" {
		t.Errorf("a server.json changed the built-in ranges: %v %v", c.Allow, defaultAllow)
	}
}

func TestNotesAndOwnCert(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "server.json")
	crt, key := filepath.Join(dir, "tls", "fanar.crt"), filepath.Join(dir, "tls", "fanar.key")
	b, _ := json.Marshal(map[string]any{"host": "x", "cert": crt, "key": key})
	os.WriteFile(p, b, 0o600)
	c, err := Load(p)
	if err != nil || c.Cert != "" || c.Key != "" {
		t.Fatalf("Fanar's own certificate should count as none: %+v %v", c, err)
	}
	all := strings.Join(c.Notes, "\n")
	if !strings.Contains(all, `"host"`) || !strings.Contains(all, "renewing") {
		t.Errorf("notes: %q", c.Notes)
	}
	b, _ = json.Marshal(map[string]any{"Hosts": []string{}, "cert": filepath.Join(dir, "mine.crt"), "key": key})
	os.WriteFile(p, b, 0o600)
	if c, err := Load(p); err != nil || c.Cert == "" || len(c.Notes) != 0 {
		t.Errorf("a certificate of your own is kept, and keys match in any case: %+v %v", c, err)
	}
	os.Remove(p)
	Load(p)
	if b, _ := os.ReadFile(p); !strings.Contains(string(b), `"hosts": []`) {
		t.Errorf("the file Fanar writes should show hosts as a list:\n%s", b)
	}
}

func TestHostAllowed(t *testing.T) {
	c := Default()
	if !c.HostAllowed("anything.example:8443") {
		t.Error("no hosts list should allow any name")
	}
	c.Hosts = List{"fanar.corp.example"}
	host, _ := os.Hostname()
	for _, h := range []string{"fanar.corp.example", "FANAR.corp.example:8443", "fanar.corp.example.", "localhost", "localhost:8443", "127.0.0.1:8443", "[::1]:8443", host, host + ":8443"} {
		if !c.HostAllowed(h) {
			t.Errorf("%q refused", h)
		}
	}
	for _, h := range []string{"evil.example", "fanar.corp.example.evil.example", "fanar", "192.0.2.200:8443"} {
		if c.HostAllowed(h) {
			t.Errorf("%q allowed", h)
		}
	}
	for _, n := range OwnNames() {
		if !c.HostAllowed(n) {
			t.Errorf("own name %q refused", n)
		}
	}
}
