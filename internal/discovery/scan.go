package discovery

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"fanar/internal/checks"
)

// Finding devices on a subnet by ping.

type Found struct {
	IP   string  `json:"ip"`
	Name string  `json:"name"`
	Ms   float64 `json:"ms"`
}

type Scan struct {
	mu    sync.Mutex
	Net   string  `json:"net"`
	Total int     `json:"total"`
	Done  int     `json:"done"`
	Busy  bool    `json:"busy"`
	Found []Found `json:"found"`
}

func (s *Scan) View() any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return map[string]any{"net": s.Net, "total": s.Total, "done": s.Done, "busy": s.Busy, "found": append([]Found{}, s.Found...)}
}

func hosts(text string) (netip.Prefix, []netip.Addr, error) {
	text = strings.TrimSpace(text)
	if !strings.Contains(text, "/") {
		text += "/24"
	}
	p, err := netip.ParsePrefix(text)
	if err != nil || !p.Addr().Is4() {
		return p, nil, fmt.Errorf("Write the subnet like 10.20.30.0/24")
	}
	p = p.Masked()
	if p.Bits() < 20 {
		return p, nil, fmt.Errorf("That is too large. The limit is /20, which is 4096 addresses")
	}
	var out []netip.Addr
	for a := p.Addr(); p.Contains(a); a = a.Next() {
		out = append(out, a)
	}
	if p.Bits() < 31 { // skip the network and broadcast addresses
		out = out[1 : len(out)-1]
	}
	return p, out, nil
}

// A scan pings with this many workers, and sends at most this many pings a
// second in all, so a wide pattern doesn't flood the network.
const (
	workers        = 32
	pingsPerSecond = 200
)

// ErrScanBusy means a scan is already running.
var ErrScanBusy = errors.New("A scan is already running. Wait for it to finish.")

// Start pings every address that text covers (subnets and patterns, see
// pattern.go), 32 at a time and at most 200 a second, and looks up the name
// of each one that answers. View shows the progress.
func (sc *Scan) Start(text string) error {
	list, err := Targets(text)
	if err != nil {
		return fmt.Errorf("%w.", err)
	}
	sc.mu.Lock()
	defer sc.mu.Unlock()
	if sc.Busy {
		return ErrScanBusy
	}
	label := strings.Join(strings.Fields(strings.ReplaceAll(text, ";", " ")), " ")
	if p, _, e := hosts(label); e == nil && !strings.ContainsAny(label, " ") && strings.Contains(label, "/") {
		label = p.String()
	} else if len(label) > 120 {
		label = label[:120] + "…"
	}
	sc.Net, sc.Total, sc.Done, sc.Busy, sc.Found = label, len(list), 0, true, nil
	go func() {
		jobs := make(chan netip.Addr)
		var wg sync.WaitGroup
		for range workers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for a := range jobs {
					ip := a.As4()
					ms, err := checks.Ping4(net.IP(ip[:]), 900*time.Millisecond)
					f := Found{IP: a.String(), Ms: ms}
					if err == nil {
						ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
						if names, e := net.DefaultResolver.LookupAddr(ctx, f.IP); e == nil && len(names) > 0 {
							f.Name = strings.TrimSuffix(names[0], ".")
						}
						cancel()
					}
					sc.mu.Lock()
					sc.Done++
					if err == nil {
						sc.Found = append(sc.Found, f)
					}
					sc.mu.Unlock()
				}
			}()
		}
		pace := time.NewTicker(time.Second / pingsPerSecond)
		for _, a := range list {
			<-pace.C
			jobs <- a
		}
		pace.Stop()
		close(jobs)
		wg.Wait()
		sc.mu.Lock()
		slices.SortFunc(sc.Found, func(a, b Found) int {
			return netip.MustParseAddr(a.IP).Compare(netip.MustParseAddr(b.IP))
		})
		sc.Busy = false
		sc.mu.Unlock()
	}()
	return nil
}

// localNets suggests subnets to scan: the ones this PC is connected to.
func LocalNets() []string {
	out := []string{}
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		as, _ := i.Addrs()
		for _, a := range as {
			n, ok := a.(*net.IPNet)
			if !ok || n.IP.To4() == nil || n.IP.IsLinkLocalUnicast() {
				continue
			}
			bits, _ := n.Mask.Size()
			ip, _ := netip.AddrFromSlice(n.IP.To4())
			p := netip.PrefixFrom(ip, min(max(bits, 24), 30)).Masked().String()
			if !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
	}
	return out
}
