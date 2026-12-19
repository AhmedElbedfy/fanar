package discovery

import (
	"errors"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
)

// Address patterns for a scan. One scan can take several targets, apart by
// spaces, new lines or semicolons:
//
//	10.20.30.0/24          a subnet, at most a /20 (10.20.30.0 alone is its /24)
//	10.20.30.7             one address
//	192.168.x.200-210      .200 to .210 in every 192.168.0-255 subnet
//	10.1-40.0.254          the .254 of 10.1.0.0 to 10.40.0.0
//	10.20.1,5,9-12.1       a list: commas, and ranges inside it
//
// x or * means any value: 0-255, or 1-254 in the last part, which skips the
// network and broadcast addresses of a /24.

// Limits on what one scan may cover.
const (
	MaxScan     = 16384 // addresses in one scan, the same as four /20s
	ConfirmOver = 1024  // above this the window asks before it starts
	maxTargets  = 64
)

// ErrTooMany is a pattern that covers more than MaxScan addresses.
var ErrTooMany = fmt.Errorf("That covers more than %d addresses. Narrow it, for example 192.168.1-50.200-210 instead of 192.168.x.200-210", MaxScan)

// Targets reads the scan text and returns every address in it, without
// repeats, in the order given.
func Targets(text string) ([]netip.Addr, error) {
	terms := strings.FieldsFunc(text, func(r rune) bool { return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == ';' })
	if len(terms) == 0 {
		return nil, errors.New("Write a subnet like 10.20.30.0/24, or a pattern like 192.168.x.200-210")
	}
	if len(terms) > maxTargets {
		return nil, fmt.Errorf("Use at most %d subnets or patterns at once", maxTargets)
	}
	var out []netip.Addr
	seen := map[netip.Addr]bool{}
	add := func(a netip.Addr) error {
		if seen[a] {
			return nil
		}
		if len(out) >= MaxScan {
			return ErrTooMany
		}
		seen[a] = true
		out = append(out, a)
		return nil
	}
	for _, t := range terms {
		if strings.Contains(t, "/") {
			_, list, err := hosts(t)
			if err != nil {
				return nil, err
			}
			for _, a := range list {
				if err := add(a); err != nil {
					return nil, err
				}
			}
			continue
		}
		if a, err := netip.ParseAddr(t); err == nil && a.Is4() && a.As4()[3] == 0 {
			t += "/24" // 10.20.30.0 means the subnet, as it always has
			_, list, err := hosts(t)
			if err != nil {
				return nil, err
			}
			for _, a := range list {
				if err := add(a); err != nil {
					return nil, err
				}
			}
			continue
		}
		parts := strings.Split(t, ".")
		if len(parts) != 4 {
			return nil, fmt.Errorf("%q is not an address or a pattern. Write four parts, like 192.168.x.200-210", cut(t))
		}
		var oct [4][]int
		n := 1
		for i, p := range parts {
			v, err := octet(p, i == 3)
			if err != nil {
				return nil, fmt.Errorf("%q: %v", cut(t), err)
			}
			oct[i] = v
			n *= len(v)
			if n > MaxScan {
				return nil, ErrTooMany
			}
		}
		for _, a := range oct[0] {
			for _, b := range oct[1] {
				for _, c := range oct[2] {
					for _, d := range oct[3] {
						if err := add(netip.AddrFrom4([4]byte{byte(a), byte(b), byte(c), byte(d)})); err != nil {
							return nil, err
						}
					}
				}
			}
		}
	}
	return out, nil
}

// octet reads one part: a number, a-b, a list with commas, or x or *.
func octet(p string, last bool) ([]int, error) {
	if p == "x" || p == "X" || p == "*" {
		lo, hi := 0, 255
		if last {
			lo, hi = 1, 254
		}
		return span(lo, hi), nil
	}
	if p == "" {
		return nil, errors.New("a part is empty")
	}
	var out []int
	seen := map[int]bool{}
	for _, item := range strings.Split(p, ",") {
		a, b, isRange := strings.Cut(item, "-")
		lo, err1 := num(a)
		hi := lo
		var err2 error
		if isRange {
			hi, err2 = num(b)
		}
		if err1 != nil || err2 != nil {
			return nil, fmt.Errorf("%q is not 0 to 255, a range like 200-210, a list like 1,5,9 or x", p)
		}
		if hi < lo {
			return nil, fmt.Errorf("the range %s goes backwards", item)
		}
		for _, v := range span(lo, hi) {
			if !seen[v] {
				seen[v] = true
				out = append(out, v)
			}
		}
	}
	return out, nil
}

func num(s string) (int, error) {
	if s == "" || len(s) > 3 {
		return 0, errors.New("bad")
	}
	v, err := strconv.Atoi(s)
	if err != nil || v < 0 || v > 255 {
		return 0, errors.New("bad")
	}
	return v, nil
}

func span(lo, hi int) []int {
	out := make([]int, 0, hi-lo+1)
	for v := lo; v <= hi; v++ {
		out = append(out, v)
	}
	return out
}

func cut(s string) string {
	if len(s) > 40 {
		return s[:40] + "…"
	}
	return s
}

// Preview says what a scan text covers, without sending anything.
type Preview struct {
	Count   int    `json:"count"`
	First   string `json:"first"`
	Last    string `json:"last"`
	Subnets int    `json:"subnets"` // how many /24s it touches
	Confirm bool   `json:"confirm"` // over ConfirmOver: the window asks first
	Seconds int    `json:"seconds"` // about how long it takes
}

// Plan reads the scan text and describes it.
func Plan(text string) (Preview, error) {
	list, err := Targets(text)
	if err != nil {
		return Preview{}, fmt.Errorf("%w.", err)
	}
	nets := map[[3]byte]bool{}
	for _, a := range list {
		b := a.As4()
		nets[[3]byte{b[0], b[1], b[2]}] = true
	}
	return Preview{Count: len(list), First: list[0].String(), Last: list[len(list)-1].String(), Subnets: len(nets), Confirm: len(list) > ConfirmOver, Seconds: estimate(len(list))}, nil
}

// estimate is the worst case, when nothing answers: workers wait out the
// ping timeout, and the pace keeps it at or under pingsPerSecond.
func estimate(n int) int {
	slow := n * 9 / (workers * 10) // 0.9 s per silent address, 32 at a time
	paced := n / pingsPerSecond
	return max(1, slow, paced)
}
