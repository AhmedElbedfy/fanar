//go:build !windows

package https

import (
	"net"
	"os"
	"strings"
)

// fullName is the computer's full DNS name, like srv01.corp.example, or ""
// when it has none: the canonical name its own name resolves to.
func fullName() string {
	host, err := os.Hostname()
	if err != nil || host == "" {
		return ""
	}
	if strings.Contains(host, ".") {
		return host
	}
	cname, err := net.LookupCNAME(host)
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(cname, ".")
}
