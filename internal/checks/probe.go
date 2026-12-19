package checks

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"fanar/internal/core"
)

// Part is the result of one check on a device.
type Part struct {
	Kind string  `json:"k"` // ping, tcp, http
	Name string  `json:"n"` // "Ping", "TCP 443", "Web page"
	OK   bool    `json:"ok"`
	Ms   float64 `json:"ms"`
	Note string  `json:"note,omitempty"`
}

var allCiphers = func() []uint16 {
	ids := []uint16{}
	for _, s := range tls.CipherSuites() {
		ids = append(ids, s.ID)
	}
	for _, s := range tls.InsecureCipherSuites() { // old switches and printers still need these
		ids = append(ids, s.ID)
	}
	return ids
}()

func Probe(d core.Device, timeout time.Duration) []Part {
	if d.Addr == "" && d.HTTP == "" {
		return nil
	}
	n := 0
	if d.Ping && d.Addr != "" {
		n++
	}
	if d.Addr != "" {
		n += len(d.TCP)
	}
	if d.HTTP != "" {
		n++
	}
	parts := make([]Part, n)
	done := make(chan struct{}, n)
	i := 0
	run := func(f func() Part) {
		slot := i
		i++
		go func() { parts[slot] = f(); done <- struct{}{} }()
	}
	if d.Ping && d.Addr != "" {
		run(func() Part { return pingPart(d.Addr, timeout) })
	}
	if d.Addr != "" {
		for _, p := range d.TCP {
			run(func() Part { return tcpPart(d.Addr, p, timeout) })
		}
	}
	if d.HTTP != "" {
		run(func() Part { return httpPart(d.HTTP, timeout) })
	}
	for range n {
		<-done
	}
	return parts
}

func resolve4(addr string, timeout time.Duration) (net.IP, error) {
	if ip := net.ParseIP(addr); ip != nil {
		if v4 := ip.To4(); v4 != nil {
			return v4, nil
		}
		return nil, errors.New("ping supports IPv4 only, use a TCP check")
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout+time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupIP(ctx, "ip4", addr)
	if err != nil || len(ips) == 0 {
		return nil, errors.New("name not found in DNS")
	}
	return ips[0].To4(), nil
}

// PingAddr pings an IPv4 address or a host name once and returns the time
// it took in ms. The ISP link checks use it.
func PingAddr(addr string, timeout time.Duration) (float64, error) {
	ip, err := resolve4(addr, timeout)
	if err != nil {
		return 0, err
	}
	return Ping4(ip, timeout)
}

func pingPart(addr string, timeout time.Duration) Part {
	p := Part{Kind: "ping", Name: "Ping"}
	ip, err := resolve4(addr, timeout)
	if err != nil {
		p.Note = err.Error()
		return p
	}
	ms, err := Ping4(ip, timeout)
	if err != nil {
		p.Note = err.Error()
		return p
	}
	p.OK, p.Ms = true, ms
	return p
}

func elapsedMs(t time.Time) float64 { return float64(time.Since(t).Microseconds()) / 1000 }

func netErr(err error) string {
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return "no answer"
	}
	var de *net.DNSError
	if errors.As(err, &de) {
		return "name not found in DNS"
	}
	s := strings.ToLower(err.Error())
	switch {
	case strings.Contains(s, "refused"):
		return "refused"
	case strings.Contains(s, "unreachable"), strings.Contains(s, "no route"):
		return "no route to it"
	case strings.Contains(s, "forcibly closed"), strings.Contains(s, "reset"):
		return "connection reset"
	case strings.Contains(s, "tls"), strings.Contains(s, "handshake"):
		return "TLS handshake failed"
	case strings.Contains(s, "eof"):
		return "closed without an answer"
	}
	return "failed"
}

func tcpPart(addr string, port int, timeout time.Duration) Part {
	p := Part{Kind: "tcp", Name: "TCP " + strconv.Itoa(port)}
	t := time.Now()
	c, err := net.DialTimeout("tcp", net.JoinHostPort(addr, strconv.Itoa(port)), timeout)
	if err != nil {
		p.Note = netErr(err)
		return p
	}
	p.OK, p.Ms = true, elapsedMs(t)
	c.Close()
	return p
}

func httpPart(url string, timeout time.Duration) Part {
	p := Part{Kind: "http", Name: "Web page"}
	limit := max(timeout*3, 5*time.Second) // a web page is slower than a ping
	tr := &http.Transport{
		DisableKeepAlives: true,
		// Device pages use self-signed certificates. This check asks "does it
		// answer", sends no credentials and reads nothing but the status.
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS10, CipherSuites: allCiphers},
	}
	defer tr.CloseIdleConnections()
	cl := &http.Client{Transport: tr, Timeout: limit, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	t := time.Now()
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		p.Note = "bad web address"
		return p
	}
	req.Header.Set("User-Agent", "Fanar/"+core.Version)
	res, err := cl.Do(req)
	if err != nil {
		p.Note = netErr(err)
		return p
	}
	res.Body.Close()
	p.Ms = elapsedMs(t)
	p.OK = res.StatusCode < 500
	p.Note = "HTTP " + strconv.Itoa(res.StatusCode)
	if res.TLS != nil && len(res.TLS.PeerCertificates) > 0 {
		days := int(time.Until(res.TLS.PeerCertificates[0].NotAfter).Hours() / 24)
		if days < 0 {
			p.Note += ", certificate expired"
		} else if days < 30 {
			p.Note += fmt.Sprintf(", certificate expires in %d days", days)
		}
	}
	return p
}
