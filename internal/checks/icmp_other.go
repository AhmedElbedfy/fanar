//go:build !windows

package checks

import (
	"encoding/binary"
	"errors"
	"net"
	"sync/atomic"
	"time"
)

// Ping for Linux and macOS builds. Needs root or CAP_NET_RAW.

var pingSeq atomic.Uint32

func Ping4(ip net.IP, timeout time.Duration) (float64, error) {
	c, err := net.ListenPacket("ip4:icmp", "0.0.0.0")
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
	if _, err := c.WriteTo(b, &net.IPAddr{IP: ip}); err != nil {
		return 0, errors.New("no route to it")
	}
	r := make([]byte, 1500)
	for {
		m, from, err := c.ReadFrom(r)
		if err != nil {
			return 0, errors.New("no answer")
		}
		if m >= 8 && r[0] == 0 && from.String() == ip.String() &&
			binary.BigEndian.Uint16(r[4:]) == id && binary.BigEndian.Uint16(r[6:]) == seq {
			return elapsedMs(t), nil
		}
	}
}
