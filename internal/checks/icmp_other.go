//go:build !windows

package checks

import (
	"encoding/binary"
	"errors"
	"net"
	"sync/atomic"
	"time"
)

// Ping for Linux and macOS builds. It uses a raw ICMP socket, which needs
// root or CAP_NET_RAW (the systemd unit gives Fanar that). On Linux, without
// it, it uses an unprivileged ICMP socket instead (pingConn in
// icmp_linux.go), which the kernel allows to the groups in
// net.ipv4.ping_group_range: Docker sets that range for every group in a
// container, so the image needs no capability at all for ping.

var pingSeq atomic.Uint32

func Ping4(ip net.IP, timeout time.Duration) (float64, error) {
	c, to, err := pingConn(ip)
	if err != nil {
		return 0, errors.New("ping needs root on this system")
	}
	defer c.Close()
	n := pingSeq.Add(1)
	id, seq := uint16(n>>16)^0x4641, uint16(n)
	b := make([]byte, 32)
	b[0] = 8
	binary.BigEndian.PutUint16(b[4:], id)
	binary.BigEndian.PutUint16(b[6:], seq)
	var s uint32
	for i := 0; i < len(b); i += 2 {
		s += uint32(binary.BigEndian.Uint16(b[i:]))
	}
	s = s>>16 + s&0xffff
	s += s >> 16
	binary.BigEndian.PutUint16(b[2:], ^uint16(s))
	t := time.Now()
	c.SetDeadline(t.Add(timeout))
	if _, err := c.WriteTo(b, to); err != nil {
		return 0, errors.New("no route to it")
	}
	r := make([]byte, 1500)
	for {
		m, from, err := c.ReadFrom(r)
		if err != nil {
			return 0, errors.New("no answer")
		}
		// An unprivileged socket gets only its own replies, with the kernel's
		// identifier in place of ours, so only the sequence number is ours
		// to match there.
		if m >= 8 && r[0] == 0 && addrIP(from).Equal(ip) &&
			(unprivileged(c) || binary.BigEndian.Uint16(r[4:]) == id) && binary.BigEndian.Uint16(r[6:]) == seq {
			return elapsedMs(t), nil
		}
	}
}

// rawConn is the raw ICMP socket, the first choice everywhere.
func rawConn(ip net.IP) (net.PacketConn, net.Addr, error) {
	c, err := net.ListenPacket("ip4:icmp", "0.0.0.0")
	if err != nil {
		return nil, nil, err
	}
	return c, &net.IPAddr{IP: ip}, nil
}

func addrIP(a net.Addr) net.IP {
	switch a := a.(type) {
	case *net.IPAddr:
		return a.IP
	case *net.UDPAddr:
		return a.IP
	}
	return nil
}

// unprivileged reports whether c is the kernel's ICMP datagram socket, which
// Go shows as a UDP socket.
func unprivileged(c net.PacketConn) bool {
	_, ok := c.(*net.UDPConn)
	return ok
}
