//go:build linux

package checks

import (
	"net"
	"os"
	"syscall"
	"testing"
	"time"
)

// Pings 127.0.0.1 with whichever socket this process may open. Skipped
// where neither may be opened (no root and ping_group_range closed).
func TestPingLoopback(t *testing.T) {
	c, _, err := pingConn(net.IPv4(127, 0, 0, 1))
	if err != nil {
		t.Skip("no ICMP socket here:", err)
	}
	c.Close()
	ms, err := Ping4(net.IPv4(127, 0, 0, 1), 2*time.Second)
	if err != nil || ms < 0 {
		t.Fatalf("ping 127.0.0.1: %v %v", ms, err)
	}
	if _, err := Ping4(net.IPv4(192, 0, 2, 55), 300*time.Millisecond); err == nil {
		t.Error("192.0.2.55 (documentation, never answers) answered")
	}
}

// The unprivileged socket on its own, as in a container without
// CAP_NET_RAW.
func TestPingUnprivilegedSocket(t *testing.T) {
	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_DGRAM|syscall.SOCK_CLOEXEC, syscall.IPPROTO_ICMP)
	if err != nil {
		t.Skip("ping_group_range doesn't include this process's group:", err)
	}
	f := os.NewFile(uintptr(fd), "icmp")
	pc, err := net.FilePacketConn(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	if !unprivileged(pc) {
		t.Fatalf("got %T, want the datagram socket", pc)
	}
	b := []byte{8, 0, 0, 0, 0, 0, 0, 1}
	if _, err := pc.WriteTo(b, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)}); err != nil {
		t.Fatal(err)
	}
	pc.SetDeadline(time.Now().Add(2 * time.Second))
	r := make([]byte, 1500)
	n, from, err := pc.ReadFrom(r)
	if err != nil || n < 8 || r[0] != 0 || r[7] != 1 || !addrIP(from).Equal(net.IPv4(127, 0, 0, 1)) {
		t.Fatalf("reply %v %v %v % x", n, from, err, r[:n])
	}
}
