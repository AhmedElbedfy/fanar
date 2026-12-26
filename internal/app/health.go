package app

import (
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"fanar/internal/service"
)

// healthCmd handles "fanar health": exit code 0 when the server mode
// running on this machine answers over HTTPS on its port, 1 when it
// doesn't. The Docker image's HEALTHCHECK runs it (the image has no shell
// or curl). It reads the port and the certificate's fingerprint from
// server-info.json and checks the certificate it gets against that
// fingerprint, so it never trusts whatever answers on the port.
func healthCmd(args []string) int {
	fs := flag.NewFlagSet("health", flag.ContinueOnError)
	data := fs.String("data", "", "data folder (default: the service's)")
	quiet := fs.Bool("q", false, "print nothing when it is healthy")
	if fs.Parse(args) != nil {
		fmt.Println("Use: fanar health [-q] [-data DIR]")
		return 2
	}
	dir := *data
	if dir == "" {
		dir = service.DefaultData()
	}
	if err := health(dir, 5*time.Second); err != nil {
		fmt.Fprintln(os.Stderr, "Fanar is not healthy:", err)
		return 1
	}
	if !*quiet {
		fmt.Println("Fanar answers.")
	}
	return 0
}

func health(dir string, timeout time.Duration) error {
	b, err := os.ReadFile(filepath.Join(dir, infoFile))
	if err != nil {
		return errors.New("server mode hasn't started (no " + infoFile + ")")
	}
	var info serverInfo
	if json.Unmarshal(b, &info) != nil || info.Port == "" || info.Fingerprint == "" {
		return errors.New(infoFile + " could not be read")
	}
	want := strings.ReplaceAll(strings.ToUpper(info.Fingerprint), ":", "")
	tc := &tls.Config{
		MinVersion: tls.VersionTLS12,
		// The name isn't checked, because the certificate is Fanar's own;
		// its fingerprint is, below, which is stricter.
		InsecureSkipVerify: true,
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return errors.New("no certificate")
			}
			if got := fmt.Sprintf("%X", sha256.Sum256(cs.PeerCertificates[0].Raw)); got != want {
				return errors.New("the certificate on the port is not the one Fanar started with")
			}
			return nil
		},
	}
	c := &http.Client{
		Timeout:   timeout,
		Transport: &http.Transport{TLSClientConfig: tc, Proxy: nil, DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	r, err := c.Get("https://" + net.JoinHostPort("127.0.0.1", info.Port) + "/api/ping")
	if err != nil {
		return err
	}
	r.Body.Close()
	if r.StatusCode >= 500 {
		return fmt.Errorf("it answered %s", r.Status)
	}
	return nil
}
