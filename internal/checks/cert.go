package checks

import (
	"bytes"
	"crypto/tls"
	"errors"
	"net"
	"strconv"
	"time"
)

// Cert is what Fanar reads from a TLS certificate: who it is for, who
// signed it, and when it runs out.
type Cert struct {
	Subject    string `json:"subject"`
	Issuer     string `json:"issuer"`
	NotAfter   int64  `json:"notAfter"` // unix seconds
	SelfSigned bool   `json:"selfSigned,omitempty"`
}

// TLSCert opens a TLS connection to host:port, reads the certificate it
// shows and closes the connection. It sends nothing else. It does not judge
// whether the certificate is trusted: devices often use their own, and the
// question here is only when it expires. sni is the name to ask for; empty
// uses host when it is a name.
func TLSCert(host string, port int, sni string, timeout time.Duration) (Cert, error) {
	if sni == "" && net.ParseIP(host) == nil {
		sni = host
	}
	d := &tls.Dialer{NetDialer: &net.Dialer{Timeout: timeout}, Config: &tls.Config{
		InsecureSkipVerify: true, // only reading the expiry date, see above
		ServerName:         sni,
		MinVersion:         tls.VersionTLS10,
		CipherSuites:       allCiphers,
	}}
	c, err := d.Dial("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return Cert{}, errors.New(netErr(err))
	}
	defer c.Close()
	certs := c.(*tls.Conn).ConnectionState().PeerCertificates
	if len(certs) == 0 {
		return Cert{}, errors.New("no certificate")
	}
	x := certs[0]
	name := x.Subject.CommonName
	if name == "" && len(x.DNSNames) > 0 {
		name = x.DNSNames[0]
	}
	return Cert{Subject: name, Issuer: x.Issuer.CommonName, NotAfter: x.NotAfter.Unix(),
		SelfSigned: bytes.Equal(x.RawIssuer, x.RawSubject)}, nil
}
