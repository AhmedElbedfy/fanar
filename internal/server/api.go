package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"fanar/internal/alerts"
	"fanar/internal/audit"
	"fanar/internal/auth"
	"fanar/internal/backup"
	"fanar/internal/core"
	"fanar/internal/discovery"
	"fanar/internal/expiry"
	"fanar/internal/forward"
	"fanar/internal/https"
	"fanar/internal/incident"
	"fanar/internal/isp"
	"fanar/internal/monitor"
	"fanar/internal/report"
	"fanar/internal/snmp"
	"fanar/ui"
)

type Server struct {
	e       *monitor.Engine
	host    string // 127.0.0.1:port in PC mode
	dir     string
	quit    func()
	scan    discovery.Scan
	n       *alerts.Notifier
	p       *snmp.Poller
	disc    discovery.Discovery
	mode    string
	auth    *auth.Auth
	audit   *audit.Log
	net     https.Config
	wan     *isp.Checker
	exp     *expiry.Watch
	fwd     *forward.Forwarder
	rep     report.Source
	week    *report.Weekly
	bak     *backup.Manager
	bakErr  string
	inc     *incident.Store
	saveAll func() // writes the history in memory to disk
	restart func() // stops Fanar so Windows starts it again; nil when it can't
}

// The two modes. PC mode is one person on this PC with no sign-in. Server
// mode is HTTPS on the office network, with accounts.
const (
	PC     = "pc"
	Remote = "server"
)

// Options are what the server needs from the rest of the app.
type Options struct {
	Engine    *monitor.Engine
	Host      string // 127.0.0.1:port, the only host name the window may use
	Dir       string // data folder, shown in settings
	Quit      func() // stops the app
	Alerts    *alerts.Notifier
	SNMP      *snmp.Poller
	ISP       *isp.Checker       // ISP link checks
	Expiry    *expiry.Watch      // certificates, licenses and renewal dates
	Backup    *backup.Manager    // configuration backups; nil when off
	BackupErr string             // why Backup is nil
	Incidents *incident.Store    // notes on outages
	SaveAll   func()             // writes the history in memory to disk, before a backup
	Restart   func()             // as a Windows service: stop, so Windows starts Fanar again
	Forward   *forward.Forwarder // the Wazuh link
	Report    report.Source      // what the uptime report reads
	Weekly    *report.Weekly     // sends the report

	// Server mode only.
	Server bool         // true for server mode
	Auth   *auth.Auth   // accounts and sessions
	Audit  *audit.Log   // who did what
	Net    https.Config // allowed networks and host names
}

func NewServer(o Options) *Server {
	s := &Server{e: o.Engine, host: o.Host, dir: o.Dir, quit: o.Quit, n: o.Alerts, p: o.SNMP, wan: o.ISP, exp: o.Expiry, fwd: o.Forward, rep: o.Report, week: o.Weekly, bak: o.Backup, bakErr: o.BackupErr, inc: o.Incidents, saveAll: o.SaveAll, restart: o.Restart, mode: PC}
	if o.Server {
		s.mode, s.auth, s.audit, s.net = Remote, o.Auth, o.Audit, o.Net
	}
	return s
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	files := http.FileServerFS(ui.Files)
	mux.Handle("GET /", files)
	mux.HandleFunc("GET /api/ping", func(w http.ResponseWriter, r *http.Request) {
		if s.mode == Remote { // no version for strangers on the network
			send(w, map[string]string{"app": "fanar"})
			return
		}
		send(w, map[string]string{"app": "fanar", "version": core.Version})
	})
	s.accountRoutes(mux)
	mux.HandleFunc("GET /api/state", s.state)
	mux.HandleFunc("GET /api/stream", s.stream)
	mux.HandleFunc("GET /api/stats", s.stats)
	mux.HandleFunc("GET /api/history", s.history)
	mux.HandleFunc("GET /api/events", func(w http.ResponseWriter, r *http.Request) {
		send(w, s.e.Events())
	})
	mux.HandleFunc("PUT /api/config", s.putConfig)
	mux.HandleFunc("POST /api/check", s.check)
	mux.HandleFunc("GET /api/scan", func(w http.ResponseWriter, r *http.Request) { send(w, s.scan.View()) })
	mux.HandleFunc("POST /api/scan", s.startScan)
	mux.HandleFunc("POST /api/scan/preview", s.scanPreview)
	mux.HandleFunc("GET /api/alerts", func(w http.ResponseWriter, r *http.Request) { send(w, s.n.View()) })
	mux.HandleFunc("PUT /api/alerts", func(w http.ResponseWriter, r *http.Request) {
		var ch alerts.AlertChange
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
	s.monitorRoutes(mux)
	s.alertRoutes(mux)
	s.backdropRoutes(mux)
	s.backupRoutes(mux)
	s.incidentRoutes(mux)
	s.statusRoutes(mux)
	s.snapshotRoutes(mux)
	mux.HandleFunc("POST /api/quit", func(w http.ResponseWriter, r *http.Request) {
		if s.mode == Remote { // the service is stopped from Windows, not the window
			fail(w, 403, "Fanar runs as a Windows service here. Stop it from Services on the server.")
			return
		}
		send(w, "ok")
		go func() { time.Sleep(200 * time.Millisecond); s.quit() }()
	})
	if s.mode == Remote {
		return s.guard(s.authz(mux))
	}
	return s.guard(mux)
}

// guard keeps strangers out before anything else runs. In PC mode only this
// PC's own window gets in: the listener is bound to 127.0.0.1, and the checks
// here stop other web pages in the same browser. In server mode only the
// office networks in server.json get in, over HTTPS.
func (s *Server) guard(next http.Handler) http.Handler {
	_, port, _ := net.SplitHostPort(s.host)
	scheme := "http://"
	if s.mode == Remote {
		scheme = "https://"
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := clientIP(r)
		if s.mode == PC {
			if !ip.IsLoopback() {
				http.Error(w, "Fanar in PC mode answers this PC only", http.StatusForbidden)
				return
			}
			if r.Host != s.host && r.Host != "localhost:"+port {
				http.Error(w, "wrong host", http.StatusForbidden)
				return
			}
		} else {
			if !ip.IsValid() || !s.net.Allowed(ip) {
				http.Error(w, "Fanar answers the office network only", http.StatusForbidden)
				return
			}
			if !s.net.HostAllowed(r.Host) {
				http.Error(w, wrongHost(r.Host), http.StatusForbidden)
				return
			}
		}
		if o := r.Header.Get("Origin"); o != "" && o != scheme+r.Host {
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
		if s.mode == Remote {
			h.Set("Strict-Transport-Security", "max-age=31536000")
			h.Set("X-Frame-Options", "DENY")
		}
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
	extra := map[string]any{"version": core.Version, "build": core.Build(), "dir": s.dir, "now": time.Now().Unix(), "nets": discovery.LocalNets(), "alerts": s.n.View(), "snmp": s.p.View(), "mode": s.mode}
	if me, ok := meOf(r); ok && me.Role != auth.Admin { // users see no key endings and no paths
		extra["alerts"], extra["snmp"], extra["dir"] = nil, s.p.View().Public(), ""
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(s.e.MarshalState(extra))
}

func (s *Server) stream(w http.ResponseWriter, r *http.Request) {
	ch, stop := s.e.Subscribe()
	defer stop()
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
	send(w, s.e.AllStats())
}

// history sends [time, avg ms, max ms, share lost, share down] points.
func (s *Server) history(w http.ResponseWriter, r *http.Request) {
	out, ok := s.e.History(r.URL.Query().Get("id"), r.URL.Query().Get("range"))
	if !ok {
		fail(w, 404, "That device is not on any map.")
		return
	}
	send(w, out)
}

func (s *Server) putConfig(w http.ResponseWriter, r *http.Request) {
	var c core.Config
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<20)).Decode(&c); err != nil {
		fail(w, 400, "That file could not be read as a Fanar map.")
		return
	}
	if err := c.Clean(); err != nil {
		fail(w, 400, err.Error())
		return
	}
	if me, ok := meOf(r); ok && me.Role != auth.Admin && c.Settings != s.e.Settings() {
		fail(w, 403, "Only an admin can change the check settings. Your map changes were not saved; reload and try again.")
		return
	}
	rev, err := s.e.ApplyConfig(&c)
	if errors.Is(err, monitor.ErrChanged) {
		fail(w, 409, "The map was changed in another window.")
		return
	}
	if err != nil {
		fail(w, 500, "Could not write to "+s.dir+". Check that the disk is not full and the folder is not read-only.")
		return
	}
	s.p.Sync(&c)
	if s.wan != nil {
		s.wan.Sync(&c)
	}
	if s.bak != nil {
		s.bak.Sync(&c)
	}
	if s.exp != nil {
		s.exp.Sync(&c)
	}
	send(w, map[string]int{"rev": rev})
}

func (s *Server) check(w http.ResponseWriter, r *http.Request) {
	var q struct {
		IDs []string `json:"ids"`
	}
	json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&q)
	s.e.CheckNow(q.IDs)
	send(w, "ok")
}

// scanPreview says how many addresses a subnet or pattern covers, without
// sending anything. Admins only, like the scan itself.
func (s *Server) scanPreview(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Net string `json:"net"`
	}
	json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q)
	p, err := discovery.Plan(q.Net)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	send(w, p)
}

// startScan pings what the admin typed. Over ConfirmOver addresses the
// window must send confirm, after showing the count.
func (s *Server) startScan(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Net     string `json:"net"`
		Confirm bool   `json:"confirm"`
	}
	json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q)
	p, err := discovery.Plan(q.Net)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	if p.Confirm && !q.Confirm {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(409)
		json.NewEncoder(w).Encode(map[string]any{"error": fmt.Sprintf("That is %d addresses. Confirm to scan them all.", p.Count), "needConfirm": true, "plan": p})
		return
	}
	if me, ok := meOf(r); ok {
		s.audit.Add(audit.Entry{User: me.Name, UID: me.ID, IP: clientIP(r).String(), Action: "scan", OK: true, Detail: fmt.Sprintf("%s: %d addresses", core.Cut(strings.Join(strings.Fields(q.Net), " "), 120), p.Count)})
	}
	if err := s.scan.Start(q.Net); errors.Is(err, discovery.ErrScanBusy) {
		fail(w, 409, err.Error())
		return
	} else if err != nil {
		fail(w, 400, err.Error())
		return
	}
	send(w, "ok")
}
