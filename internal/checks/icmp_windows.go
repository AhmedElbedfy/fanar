package checks

import (
	"encoding/binary"
	"errors"
	"net"
	"syscall"
	"time"
	"unsafe"
)

// Ping through the Windows ICMP API. It needs no administrator rights.

var (
	iphlpapi       = syscall.NewLazyDLL("iphlpapi.dll")
	procIcmpCreate = iphlpapi.NewProc("IcmpCreateFile")
	procIcmpClose  = iphlpapi.NewProc("IcmpCloseHandle")
	procIcmpSend   = iphlpapi.NewProc("IcmpSendEcho")
	pingPayload    = []byte("fanar-check-0123456789abcdef")
	errNoReply     = errors.New("no answer")
	errUnreachable = errors.New("no route to it")
	invalidHandle  = ^uintptr(0)
	pingSlots      = make(chan struct{}, 48)
)

type icmpEchoReply struct {
	Address       uint32
	Status        uint32
	RoundTripTime uint32
	DataSize      uint16
	Reserved      uint16
	Data          uintptr
	TTL           uint8
	Tos           uint8
	Flags         uint8
	OptionsSize   uint8
	OptionsData   uintptr
}

func Ping4(ip net.IP, timeout time.Duration) (float64, error) {
	pingSlots <- struct{}{}
	defer func() { <-pingSlots }()

	h, _, _ := procIcmpCreate.Call()
	if h == 0 || h == invalidHandle {
		return 0, errors.New("Windows could not open ping")
	}
	defer procIcmpClose.Call(h)

	buf := make([]byte, int(unsafe.Sizeof(icmpEchoReply{}))+len(pingPayload)+64)
	dst := binary.LittleEndian.Uint32(ip.To4())
	t := time.Now()
	n, _, _ := procIcmpSend.Call(h, uintptr(dst),
		uintptr(unsafe.Pointer(&pingPayload[0])), uintptr(len(pingPayload)), 0,
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(timeout.Milliseconds()))
	el := elapsedMs(t)
	if n == 0 {
		return 0, errNoReply
	}
	r := (*icmpEchoReply)(unsafe.Pointer(&buf[0]))
	switch {
	case r.Status == 0:
		// Windows rounds to whole milliseconds, so use our own clock below that.
		return min(el, float64(r.RoundTripTime)+1), nil
	case r.Status >= 11002 && r.Status <= 11005:
		return 0, errUnreachable
	}
	return 0, errNoReply
}
