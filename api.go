package main

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"
)

//go:embed web
var webFS embed.FS

type Server struct {
	e    *Engine
	host string // 127.0.0.1:port
	dir  string
	quit func()
	scan Scan
	n    *Notifier
	p    *Poller
	disc Discovery
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	sub, _ := fs.Sub(webFS, "web")
	files := http.FileServerFS(sub)
	mux.Handle("GET /", files)
	mux.HandleFunc("GET /api/ping", func(w http.ResponseWriter, r *http.Request) {
		send(w, map[string]string{"app": "fanar", "version": version})
	})
	mux.HandleFunc("GET /api/state", s.state)
	mux.HandleFunc("GET /api/stream", s.stream)
	mux.HandleFunc("GET /api/stats", s.stats)
	mux.HandleFunc("GET /api/history", s.history)
	mux.HandleFunc("GET /api/events", func(w http.ResponseWriter, r *http.Request) {
		s.e.mu.Lock()
		ev := slices.Clone(s.e.events)
		s.e.mu.Unlock()
		send(w, ev)
	})
	mux.HandleFunc("PUT /api/config", s.putConfig)
	mux.HandleFunc("POST /api/check", s.check)
	mux.HandleFunc("GET /api/scan", func(w http.ResponseWriter, r *http.Request) { send(w, s.scan.view()) })
	mux.HandleFunc("POST /api/scan", s.startScan)
	mux.HandleFunc("GET /api/alerts", func(w http.ResponseWriter, r *http.Request) { send(w, s.n.View()) })
	mux.HandleFunc("PUT /api/alerts", func(w http.ResponseWriter, r *http.Request) {
		var ch AlertChange
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&ch); err != nil {
			fail(w, 400, "Fanar could not read that.")
			return
		}
		if err := s.n.Change(ch); err != nil {
			fail(w, 400, err.Error())
			return
		}
		send(w, s.n.View())
	})
	mux.HandleFunc("POST /api/alerts/test", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			To string `json:"to"`
		}
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&q)
		if err := s.n.Test(q.To); err != nil {
			fail(w, 502, err.Error())
			return
		}
		send(w, s.n.View())
	})
	s.snmpRoutes(mux)
	mux.HandleFunc("POST /api/quit", func(w http.ResponseWriter, r *http.Request) {
		send(w, "ok")
		go func() { time.Sleep(200 * time.Millisecond); s.quit() }()
	})
	return s.guard(mux)
}

// guard keeps the app to this PC's own window. The listener is already bound
// to 127.0.0.1; this stops web pages in the same browser from reaching it.
func (s *Server) guard(next http.Handler) http.Handler {
	_, port, _ := net.SplitHostPort(s.host)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != s.host && r.Host != "localhost:"+port {
			http.Error(w, "wrong host", http.StatusForbidden)
			return
		}
		if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host {
			http.Error(w, "wrong origin", http.StatusForbidden)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			if f := r.Header.Get("Sec-Fetch-Site"); f != "" && f != "same-origin" && f != "none" {
				http.Error(w, "wrong origin", http.StatusForbidden)
				return
			}
			if r.Method != "GET" && !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
				http.Error(w, "send JSON", http.StatusUnsupportedMediaType)
				return
			}
		}
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func send(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func (s *Server) state(w http.ResponseWriter, r *http.Request) {
	e := s.e
	e.mu.Lock()
	live := make([]Live, 0, len(e.devs))
	for _, d := range e.devs {
		live = append(live, d.live())
	}
	ev := slices.Clone(e.events[max(0, len(e.events)-1500):])
	out := map[string]any{"version": version, "dir": s.dir, "now": time.Now().Unix(), "config": e.cfg, "live": live, "events": ev, "blind": e.blindAt(), "nets": localNets(), "alerts": s.n.View(), "snmp": s.p.View()}
	b, _ := json.Marshal(out)
	e.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	w.Write(b)
}

func (s *Server) stream(w http.ResponseWriter, r *http.Request) {
	ch := make(chan []byte, 32)
	s.e.mu.Lock()
	s.e.subs[ch] = true
	s.e.mu.Unlock()
	defer func() {
		s.e.mu.Lock()
		delete(s.e.subs, ch)
		s.e.mu.Unlock()
	}()
	w.Header().Set("Content-Type", "text/event-stream")
	rc := http.NewResponseController(w)
	fmt.Fprint(w, "retry: 2000\n\n")
	rc.Flush()
	beat := time.NewTicker(15 * time.Second)
	defer beat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case b, ok := <-ch:
			if !ok {
				return
			}
			fmt.Fprintf(w, "data: %s\n\n", b)
		case <-beat.C:
			fmt.Fprint(w, "event: beat\ndata: 1\n\n")
		}
		if rc.Flush() != nil {
			return
		}
	}
}

func (s *Server) stats(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	s.e.mu.Lock()
	out := make(map[string]Stats, len(s.e.devs))
	for id, d := range s.e.devs {
		out[id] = d.stats(now)
	}
	s.e.mu.Unlock()
	send(w, out)
}

// history sends [time, avg ms, max ms, share lost, share down] points.
func (s *Server) history(w http.ResponseWriter, r *http.Request) {
	s.e.mu.Lock()
	defer s.e.mu.Unlock()
	d := s.e.devs[r.URL.Query().Get("id")]
	if d == nil {
		fail(w, 404, "That device is not on any map.")
		return
	}
	now := time.Now()
	pts := [][5]float64{}
	var step int64
	switch r.URL.Query().Get("range") {
	case "2h":
		step = int64(s.e.interval(d).Seconds())
		from := uint32(now.Unix() - rawKeep)
		for _, v := range d.raw {
			if v.T < from {
				continue
			}
			if v.Ms == msFail {
				pts = append(pts, [5]float64{float64(v.T), -1, -1, 1, 1})
			} else {
				ms := float64(v.Ms) / 10
				pts = append(pts, [5]float64{float64(v.T), ms, ms, 0, 0})
			}
		}
	default:
		length := int64(86400)
		step = bucketSec
		if r.URL.Query().Get("range") == "7d" {
			length, step = 7*86400, 1800
		}
		var cur Bucket
		var n, lost, down, sum float64
		put := func() {
			if n == 0 {
				return
			}
			p := [5]float64{float64(cur.T), -1, -1, lost / n, down / n}
			if n > lost {
				p[1], p[2] = sum/(n-lost)/10, float64(cur.Max)/10
			}
			pts = append(pts, p)
			n, lost, down, sum, cur.Max = 0, 0, 0, 0, 0
		}
		for _, b := range d.buckets {
			if int64(b.T) < now.Unix()-length {
				continue
			}
			if t := b.T - b.T%uint32(step); t != cur.T {
				put()
				cur.T = t
			}
			n += float64(b.N)
			lost += float64(b.Lost)
			down += float64(b.Down)
			sum += float64(b.Avg) * float64(b.N-b.Lost)
			cur.Max = max(cur.Max, b.Max)
		}
		put()
	}
	send(w, map[string]any{"step": step, "now": now.Unix(), "points": pts, "stats": d.stats(now)})
}

func (s *Server) putConfig(w http.ResponseWriter, r *http.Request) {
	var c Config
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<20)).Decode(&c); err != nil {
		fail(w, 400, "That file could not be read as a Fanar map.")
		return
	}
	if err := c.clean(); err != nil {
		fail(w, 400, err.Error())
		return
	}
	s.e.mu.Lock()
	defer s.e.mu.Unlock()
	if c.Rev != s.e.cfg.Rev {
		fail(w, 409, "The map was changed in another window.")
		return
	}
	c.Rev++
	if err := s.e.store.SaveConfig(&c); err != nil {
		fail(w, 500, "Could not write to "+s.dir+". Check that the disk is not full and the folder is not read-only.")
		return
	}
	s.e.SetConfig(&c, time.Now())
	s.p.Sync(&c)
	send(w, map[string]int{"rev": c.Rev})
}

func (s *Server) check(w http.ResponseWriter, r *http.Request) {
	var q struct {
		IDs []string `json:"ids"`
	}
	json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&q)
	s.e.CheckNow(q.IDs)
	send(w, "ok")
}

func (e *Engine) CheckNow(ids []string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(ids) == 0 {
		for id := range e.devs {
			ids = append(ids, id)
		}
	}
	e.hurry(ids, time.Now(), len(ids))
}

// ---------- Finding devices on a subnet ----------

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

func (s *Scan) view() any {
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

func (s *Server) startScan(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Net string `json:"net"`
	}
	json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q)
	p, list, err := hosts(q.Net)
	if err != nil {
		fail(w, 400, err.Error()+".")
		return
	}
	sc := &s.scan
	sc.mu.Lock()
	defer sc.mu.Unlock()
	if sc.Busy {
		fail(w, 409, "A scan is already running. Wait for it to finish.")
		return
	}
	sc.Net, sc.Total, sc.Done, sc.Busy, sc.Found = p.String(), len(list), 0, true, nil
	go func() {
		jobs := make(chan netip.Addr)
		var wg sync.WaitGroup
		for range 32 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for a := range jobs {
					ip := a.As4()
					ms, err := ping4(net.IP(ip[:]), 900*time.Millisecond)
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
		for _, a := range list {
			jobs <- a
		}
		close(jobs)
		wg.Wait()
		sc.mu.Lock()
		slices.SortFunc(sc.Found, func(a, b Found) int {
			return netip.MustParseAddr(a.IP).Compare(netip.MustParseAddr(b.IP))
		})
		sc.Busy = false
		sc.mu.Unlock()
	}()
	send(w, "ok")
}

// localNets suggests subnets to scan: the ones this PC is connected to.
func localNets() []string {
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
