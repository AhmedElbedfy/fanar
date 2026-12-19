// Package ldaptest is a small fake LDAP directory for Fanar's tests. It
// speaks LDAPS or StartTLS with a certificate made at start, knows a few
// people and groups, and counts binds so tests can see what was sent. It is
// for tests only and listens on 127.0.0.1.
package ldaptest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"strings"
	"sync"
	"time"

	"fanar/internal/ldap"
)

// Person is one account in the fake directory.
type Person struct {
	DN       string
	Name     string // sAMAccountName
	Password string
	Groups   []string // DNs of the groups they are directly in
}

// Server is the fake directory.
type Server struct {
	Host, CA string // 127.0.0.1, and the PEM of the authority to trust
	Port     int

	mu       sync.Mutex
	people   []Person
	nested   map[string][]string // group DN -> groups it is inside
	BindDN   string
	BindPW   string
	binds    []string // DNs that tried to bind
	ln       net.Listener
	startTLS bool
}

// Start runs a fake directory. With startTLS, it listens for plain LDAP and
// expects StartTLS before anything else; otherwise it speaks LDAPS.
func Start(startTLS bool, bindDN, bindPW string) (*Server, error) {
	cert, caPEM, err := makeCert()
	if err != nil {
		return nil, err
	}
	tc := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
	var ln net.Listener
	if startTLS {
		ln, err = net.Listen("tcp", "127.0.0.1:0")
	} else {
		ln, err = tls.Listen("tcp", "127.0.0.1:0", tc)
	}
	if err != nil {
		return nil, err
	}
	s := &Server{Host: "127.0.0.1", CA: caPEM, Port: ln.Addr().(*net.TCPAddr).Port, BindDN: bindDN, BindPW: bindPW, ln: ln, startTLS: startTLS, nested: map[string][]string{}}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go s.serve(c, tc)
		}
	}()
	return s, nil
}

// Close stops the server.
func (s *Server) Close() { s.ln.Close() }

// Add puts a person in the directory.
func (s *Server) Add(p Person) {
	s.mu.Lock()
	s.people = append(s.people, p)
	s.mu.Unlock()
}

// Nest puts group inside parent.
func (s *Server) Nest(group, parent string) {
	s.mu.Lock()
	s.nested[norm(group)] = append(s.nested[norm(group)], norm(parent))
	s.mu.Unlock()
}

// Binds returns the DNs that tried to bind so far.
func (s *Server) Binds() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.binds...)
}

func makeCert() (tls.Certificate, string, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	tpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "fake directory"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1")},
		DNSNames:              []string{"localhost"},
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})), nil
}

func (s *Server) serve(c net.Conn, tc *tls.Config) {
	defer c.Close()
	c.SetDeadline(time.Now().Add(30 * time.Second))
	secure := !s.startTLS
	bound := ""
	for {
		m, err := ldap.Read(c)
		if err != nil {
			return
		}
		id, op := m.Kid(0).IntValue(), m.Kid(1)
		reply := func(p *ldap.Packet) { c.Write(ldap.Seq(ldap.Int(id), p).Bytes()) }
		result := func(tag, code int) { reply(ldap.App(tag, ldap.Enum(code), ldap.Octets(""), ldap.Octets(""))) }
		if op == nil {
			return
		}
		switch op.Tag {
		case 23: // StartTLS
			if secure || op.Kid(0).Text() != "1.3.6.1.4.1.1466.20037" {
				result(24, 2)
				continue
			}
			result(24, 0)
			t := tls.Server(c, tc)
			if t.Handshake() != nil {
				return
			}
			c, secure = t, true
		case 0: // bind
			if !secure {
				result(1, 13) // confidentialityRequired
				continue
			}
			dn, pw := op.Kid(1).Text(), op.Kid(2).Text()
			s.mu.Lock()
			s.binds = append(s.binds, dn)
			ok := pw != "" && (norm(dn) == norm(s.BindDN) && pw == s.BindPW)
			for _, p := range s.people {
				if norm(dn) == norm(p.DN) && pw == p.Password && pw != "" {
					ok = true
				}
			}
			s.mu.Unlock()
			if ok {
				bound = dn
				result(1, 0)
			} else {
				bound = ""
				result(1, 49)
			}
		case 3: // search
			if bound == "" {
				result(5, 50) // insufficientAccessRights
				continue
			}
			base, scope, filter := op.Kid(0).Text(), op.Kid(1).IntValue(), op.Kid(6)
			s.mu.Lock()
			var hits []Person
			for _, p := range s.people {
				in := norm(p.DN) == norm(base) || (scope == 2 && strings.HasSuffix(norm(p.DN), ","+norm(base)))
				if in && s.match(p, filter) {
					hits = append(hits, p)
				}
			}
			s.mu.Unlock()
			limit := op.Kid(3).IntValue()
			over := limit > 0 && len(hits) > limit
			if over {
				hits = hits[:limit]
			}
			for _, p := range hits {
				groups := ldap.Set()
				for _, g := range p.Groups {
					groups.Kids = append(groups.Kids, ldap.Octets(g))
				}
				reply(ldap.App(4, ldap.Octets(p.DN), ldap.Seq(
					ldap.Seq(ldap.Octets("sAMAccountName"), ldap.Set(ldap.Octets(p.Name))),
					ldap.Seq(ldap.Octets("memberOf"), groups))))
			}
			if over {
				result(5, 4)
			} else {
				result(5, 0)
			}
		case 2: // unbind
			return
		default:
			result(op.Tag+1, 53)
		}
	}
}

// match evaluates the few filters Fanar sends: and, equality, and Active
// Directory's member-of-through-nested-groups rule.
func (s *Server) match(p Person, f *ldap.Packet) bool {
	switch f.Tag {
	case 0:
		for _, k := range f.Kids {
			if !s.match(p, k) {
				return false
			}
		}
		return true
	case 3:
		attr, v := strings.ToLower(f.Kid(0).Text()), f.Kid(1).Text()
		switch attr {
		case "objectclass":
			return strings.EqualFold(v, "user")
		case "samaccountname":
			return strings.EqualFold(v, p.Name)
		}
		return false
	case 9:
		if f.Kid(0).Text() != "1.2.840.113556.1.4.1941" || !strings.EqualFold(f.Kid(1).Text(), "memberOf") {
			return false
		}
		want := norm(f.Kid(2).Text())
		seen := map[string]bool{}
		var walk func(g string) bool
		walk = func(g string) bool {
			if g == want {
				return true
			}
			if seen[g] {
				return false
			}
			seen[g] = true
			for _, up := range s.nested[g] {
				if walk(up) {
					return true
				}
			}
			return false
		}
		for _, g := range p.Groups {
			if walk(norm(g)) {
				return true
			}
		}
	}
	return false
}

func norm(dn string) string { return strings.ToLower(strings.ReplaceAll(dn, " ", "")) }
