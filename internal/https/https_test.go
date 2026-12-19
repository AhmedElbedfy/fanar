package https

import (
	"crypto/tls"
	"crypto/x509"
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
