//go:build !windows && !linux

package checks

import "net"

// pingConn on macOS and other systems: the raw socket only.
func pingConn(ip net.IP) (net.PacketConn, net.Addr, error) { return rawConn(ip) }
