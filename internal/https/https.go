package https

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"fanar/internal/core"
)

// Config is server.json in the data folder. An admin edits it on the
// server; the window does not change it.
type Config struct {
	Addr   string `json:"addr"`   // where to listen, like ":8443" or "192.0.2.10:8443"
	Allow  List   `json:"allow"`  // networks that may connect; others are refused
	Hosts  List   `json:"hosts"`  // extra names the window may use, like "fanar.corp.example"; empty = any
	Cert   string `json:"cert"`   // your certificate (PEM), or empty for a self-signed one
	Key    string `json:"key"`    // its private key (PEM)
	Syslog string `json:"syslog"` // "host:port" to send the audit log to over UDP, or empty

	// Notes are things Load fixed or found odd in server.json, for the
	// log: a key it doesn't know, or cert and key that point at Fanar's
	// own certificate. They never stop Fanar.
	Notes []string `json:"-"`
}

// List is a list in server.json. It also takes one text value, with items
// split by commas, semicolons or spaces, because "hosts": "fanar" is an
// easy mistake to make by hand and stopping the service over it helps no
// one. Each item is still checked as before.
type List []string

func (l *List) UnmarshalJSON(b []byte) error {
	var one string
	if err := json.Unmarshal(b, &one); err == nil {
		*l = List(strings.FieldsFunc(one, func(r rune) bool { return r == ',' || r == ';' || r == ' ' || r == '\t' }))
		return nil
	}
	var many []string
	if err := json.Unmarshal(b, &many); err != nil {
		return errors.New("allow and hosts are lists in square brackets, like [\"10.0.0.0/8\", \"192.168.0.0/16\"]")
	}
	*l = many
	return nil
}

// The private ranges: the office network, never the internet.
var defaultAllow = []string{"127.0.0.0/8", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "100.64.0.0/10", "::1/128", "fc00::/7", "fe80::/10"}

// known are the keys of server.json, as Go's JSON matches them (any case).
var known = []string{"addr", "allow", "hosts", "cert", "key", "syslog"}

// Default is what server mode uses with no server.json. Allow is a copy:
// json.Unmarshal reuses a slice's array, so sharing defaultAllow would let
// one server.json overwrite the private ranges for the next Load.
func Default() Config {
	return Config{Addr: ":8443", Allow: List(slices.Clone(defaultAllow)), Hosts: List{}}
}

// Load reads server.json at path. A missing file gives Default and writes it,
// so the admin has a file to edit.
func Load(path string) (Config, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		c := Default()
		out, _ := json.MarshalIndent(c, "", " ")
		return c, core.WriteAtomic(path, out)
	}
	if err != nil {
		return Config{}, err
	}
	c := Default()
	if err := json.Unmarshal(b, &c); err != nil {
		return Config{}, fmt.Errorf("server.json could not be read: %w", err)
	}
	var keys map[string]json.RawMessage
	if json.Unmarshal(b, &keys) == nil {
		for k := range keys {
			if !slices.ContainsFunc(known, func(x string) bool { return strings.EqualFold(x, k) }) {
				c.Notes = append(c.Notes, fmt.Sprintf("server.json: Fanar doesn't know the key %q, so it is ignored. The keys are %s", k, strings.Join(known, ", ")))
			}
		}
		slices.Sort(c.Notes)
	}
	c.ownCert(filepath.Dir(path))
	return c, c.check()
}

// ownCert clears cert and key when they point at Fanar's own certificate in
// dir/tls, so Fanar keeps renewing it instead of treating it as one the
// admin brought.
func (c *Config) ownCert(dir string) {
	same := func(a, b string) bool { return a != "" && strings.EqualFold(filepath.Clean(a), filepath.Clean(b)) }
	tls := filepath.Join(dir, "tls")
	if same(c.Cert, filepath.Join(tls, "fanar.crt")) && same(c.Key, filepath.Join(tls, "fanar.key")) {
		c.Cert, c.Key = "", ""
		c.Notes = append(c.Notes, `server.json: cert and key point at Fanar's own certificate in the tls folder, so Fanar uses it as its own and keeps renewing it. You can set both to "".`)
	}
}

func (c *Config) check() error {
	if _, _, err := net.SplitHostPort(c.Addr); err != nil {
		return fmt.Errorf("server.json: addr %q should look like :8443", c.Addr)
	}
	if len(c.Allow) == 0 {
		return errors.New("server.json: allow is empty, so no one could connect. List your office networks, like 10.0.0.0/8")
	}
	for _, a := range c.Allow {
		p, err := netip.ParsePrefix(a)
		if err != nil {
			return fmt.Errorf("server.json: %q in allow is not a network like 10.20.0.0/16", a)
		}
		if p.Bits() == 0 {
			return fmt.Errorf("server.json: %q would let the whole internet in. Server mode is for the office network only", a)
		}
	}
	if (c.Cert == "") != (c.Key == "") {
		return errors.New("server.json: give both cert and key, or neither")
	}
	return nil
}

// HostAllowed reports whether the window may be opened under this name (the
// request's Host, with or without a port). An empty hosts list allows any
// name. Otherwise the listed names pass, and so do the server's own names
// and addresses: localhost, 127.0.0.1, ::1, its computer name, its full
// name and the addresses of its network cards. Those can't be a DNS
// rebinding name (what the hosts list guards against), because they are
// the server itself, so nobody has to list them by hand.
func (c Config) HostAllowed(host string) bool {
	if len(c.Hosts) == 0 {
		return true
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.TrimSuffix(strings.Trim(host, "[]"), ".")
	match := func(x string) bool { return strings.EqualFold(strings.TrimSuffix(x, "."), host) }
	return slices.ContainsFunc(c.Hosts, match) || slices.ContainsFunc(OwnNames(), match)
}

var own struct {
	sync.Mutex
	names   []string
	at      time.Time
	looking bool
}

// OwnNames are the names and addresses this computer answers to. The first
// call looks them up; after that they are looked up again in the
// background once a minute, so a new address from DHCP is picked up and a
// slow DNS server never holds up a request.
func OwnNames() []string {
	own.Lock()
	if own.names == nil {
		own.Unlock()
		n := lookupOwn()
		own.Lock()
		if own.names == nil {
			own.names, own.at = n, time.Now()
		}
	} else if time.Since(own.at) > time.Minute && !own.looking {
		own.looking = true
		go func() {
			n := lookupOwn()
			own.Lock()
			own.names, own.at, own.looking = n, time.Now(), false
			own.Unlock()
		}()
	}
	out := slices.Clone(own.names)
	own.Unlock()
	return out
}

func lookupOwn() []string {
	out := []string{"localhost"}
	add := func(n string) {
		n = strings.TrimSuffix(n, ".")
		if n != "" && !slices.ContainsFunc(out, func(x string) bool { return strings.EqualFold(x, n) }) {
			out = append(out, n)
		}
	}
	host, _ := os.Hostname()
	for _, n := range names(host) {
		add(n)
	}
	add(fullName())
	for _, ip := range localIPs() {
		add(ip.String())
	}
	return out
}

// Allowed reports whether a client address may connect.
func (c Config) Allowed(ip netip.Addr) bool {
	ip = ip.Unmap()
	for _, a := range c.Allow {
		if p, err := netip.ParsePrefix(a); err == nil && p.Contains(ip) {
			return true
		}
	}
	return false
}

// TLS returns the TLS settings: TLS 1.2 or newer with Go's safe cipher
// list. It loads the certificate from server.json, or makes and keeps a
// self-signed one in dir/tls. It also returns the certificate's SHA-256
// fingerprint, so people can check the browser's warning against it.
func (c Config) TLS(dir string) (*tls.Config, string, error) {
	var cert tls.Certificate
	var err error
	if c.Cert != "" {
		cert, err = tls.LoadX509KeyPair(c.Cert, c.Key)
		if err != nil {
			return nil, "", fmt.Errorf("the certificate in server.json could not be loaded: %w", err)
		}
	} else if cert, err = selfSigned(filepath.Join(dir, "tls")); err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(cert.Certificate[0])
	hexs := make([]string, len(sum))
	for i, b := range sum {
		hexs[i] = fmt.Sprintf("%02X", b)
	}
	return &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{cert}}, strings.Join(hexs, ":"), nil
}

// selfSigned loads dir/fanar.crt and fanar.key, or makes new ones when they
// are missing or end within 30 days.
func selfSigned(dir string) (tls.Certificate, error) {
	crt, key := filepath.Join(dir, "fanar.crt"), filepath.Join(dir, "fanar.key")
	if c, err := tls.LoadX509KeyPair(crt, key); err == nil {
		if x, err := x509.ParseCertificate(c.Certificate[0]); err == nil && time.Until(x.NotAfter) > 30*24*time.Hour {
			return c, nil
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return tls.Certificate{}, err
	}
	pk, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	serial, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	host, _ := os.Hostname()
	tpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "Fanar on " + host, Organization: []string{"Fanar"}},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(825 * 24 * time.Hour), // the longest browsers accept
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     names(host),
		IPAddresses:  localIPs(),
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &pk.PublicKey, pk)
	if err != nil {
		return tls.Certificate{}, err
	}
	kb, _ := x509.MarshalECPrivateKey(pk)
	if err := core.WriteAtomic(key, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb})); err != nil {
		return tls.Certificate{}, err
	}
	if err := core.WriteAtomic(crt, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})); err != nil {
		return tls.Certificate{}, err
	}
	return tls.LoadX509KeyPair(crt, key)
}

func names(host string) []string {
	out := []string{"localhost"}
	if host != "" {
		out = append(out, host)
		if cname, err := net.LookupCNAME(host); err == nil {
			if n := strings.TrimSuffix(cname, "."); n != "" && !strings.EqualFold(n, host) {
				out = append(out, n)
			}
		}
	}
	return out
}

func localIPs() []net.IP {
	out := []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback}
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 {
			continue
		}
		as, _ := i.Addrs()
		for _, a := range as {
			if n, ok := a.(*net.IPNet); ok && !n.IP.IsLoopback() && !n.IP.IsLinkLocalUnicast() {
				out = append(out, n.IP)
			}
		}
	}
	return out
}
