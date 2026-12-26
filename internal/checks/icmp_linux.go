//go:build linux

package checks

import (
	"net"
	"os"
	"syscall"
)

// pingConn opens a raw ICMP socket, or, without CAP_NET_RAW, an unprivileged
// ICMP socket (SOCK_DGRAM, IPPROTO_ICMP). The kernel lets a process open the
// second when its group is in net.ipv4.ping_group_range: Docker sets
// "0 2147483647" in each container, and many distributions do on the host.
// The kernel then writes its own identifier in each echo request and passes
// back only this socket's replies.
func pingConn(ip net.IP) (net.PacketConn, net.Addr, error) {
	c, to, err := rawConn(ip)
	if err == nil {
		return c, to, nil
	}
	fd, e := syscall.Socket(syscall.AF_INET, syscall.SOCK_DGRAM|syscall.SOCK_CLOEXEC, syscall.IPPROTO_ICMP)
	if e != nil {
		return nil, nil, err
	}
	f := os.NewFile(uintptr(fd), "icmp")
	pc, e := net.FilePacketConn(f) // dups fd, so f is closed either way
	f.Close()
	if e != nil {
		return nil, nil, err
	}
	return pc, &net.UDPAddr{IP: ip}, nil
}
