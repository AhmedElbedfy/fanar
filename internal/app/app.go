package app

import (
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"runtime"
	"runtime/debug"
	"sync"
	"time"

	"fanar/internal/alerts"
	"fanar/internal/backup"
	"fanar/internal/checks"
	"fanar/internal/core"
	"fanar/internal/expiry"
	"fanar/internal/forward"
	"fanar/internal/incident"
	"fanar/internal/isp"
	"fanar/internal/monitor"
	"fanar/internal/report"
	"fanar/internal/server"
	"fanar/internal/service"
	"fanar/internal/snapshot"
	"fanar/internal/snmp"
	"fanar/internal/tray"
)

// Run starts Fanar and returns when it stops. Call it from the main
// goroutine, locked to the main thread, because the tray needs it.
//
//	fanar                          PC mode: this PC only, tray icon, no sign-in
//	fanar -server [-data DIR]      server mode in the foreground
//	fanar service install|uninstall|start|stop|status
//	fanar user list                list the accounts, and which are locked
//	fanar user unlock NAME         end a lock now
//	fanar user reset NAME [-totp]  new temporary password for an account
//	fanar setup-info [-window]     server mode: addresses, setup code, certificate
//	fanar health [-q]              server mode: exit code 0 when it answers (Docker's HEALTHCHECK)
func Run() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "service", "user", "setup-info", "health", "-server", "--server":
			console()
		}
		switch os.Args[1] {
		case "service":
			os.Exit(serviceCmd(os.Args[2:]))
		case "user":
			os.Exit(userCmd(os.Args[2:]))
		case "setup-info":
			os.Exit(setupInfoCmd(os.Args[2:]))
		case "health":
			os.Exit(healthCmd(os.Args[2:]))
		}
	}
	port := flag.Int("port", 8470, "port: PC mode's local port, or with -server the port to listen on instead of the one in server.json (the MSI passes SERVERPORT this way)")
	data := flag.String("data", "", "data folder")
	hidden := flag.Bool("hidden", false, "start in the tray without opening the window (PC mode)")
	remote := flag.Bool("server", false, "server mode: HTTPS on the office network, with accounts")
	flag.Parse()

	debug.SetGCPercent(50)
	debug.SetMemoryLimit(96 << 20)

	if *remote || service.IsService() {
		serverPort := 0 // 0: the port in server.json
		flag.Visit(func(f *flag.Flag) {
			if f.Name == "port" {
				serverPort = *port
			}
		})
		runServer(*data, serverPort)
		return
	}
	runPC(*port, *data, *hidden)
}

// parts are the features every mode runs.
type parts struct {
	store  *core.Store
	dir    string
	e      *monitor.Engine
	n      *alerts.Notifier
	p      *snmp.Poller
	wan    *isp.Checker
	exp    *expiry.Watch
	bak    *backup.Manager // nil when backup.json can't be opened; bakErr says why
	bakErr string
	inc    *incident.Store
	fwd    *forward.Forwarder
	rep    *report.Weekly
	src    report.Source
	stop   chan struct{}
	once   sync.Once
}

// start opens the data folder and starts checking. It returns a plain
// message for the person when it can't.
func start(st *core.Store, dir string) (*parts, string) {
	cfg, err := st.LoadConfig()
	if err != nil {
		return nil, "The saved map could not be read, so Fanar stopped without changing it.\n\nFile: " + st.Path("fanar.json") +
			"\nProblem: " + err.Error() + "\n\nTo go back to an earlier day, replace it with a copy from the backup folder."
	}
	f := &parts{store: st, dir: dir, stop: make(chan struct{})}
	f.n = alerts.NewNotifier(st.Path("alerts.json"))
	f.e = monitor.NewEngine(st)
	f.e.OnRemote(f.n.Alert)
	f.e.OnEscalate(f.n.Escalate)
	f.fwd = forward.New(st.Path("forward.json"))
	f.e.OnEvent(f.fwd.Event)
	f.e.Restore(st.LoadEvents(5000))
	f.e.SetConfig(cfg, time.Now())
	f.e.LoadHistory()
	f.e.Note("start")
	f.p = snmp.NewPoller(st.Path("snmp.json"), st.Path("snmp-history.bin"))
	f.p.Sync(cfg)
	f.wan = isp.New(st.Path("isp-history.bin"), checks.PingAddr)
	f.wan.Report, f.wan.Quiet = f.e.Report, f.e.Quiet
	f.wan.Sync(cfg)
	f.exp = expiry.New(st.Path("expiry.json"))
	f.exp.Report, f.exp.Licenses = f.e.Report, f.p.Licenses
	f.exp.Sync(cfg)
	if f.bak, err = backup.New(st.Path("backup.json"), st.Path("backups")); err != nil {
		f.bakErr = err.Error()
	} else {
		f.bak.Report, f.bak.Hour = f.e.Report, func() int { return f.e.Settings().BackupHour }
		f.bak.Sync(cfg)
		go f.bak.Loop(f.stop)
	}
	f.inc = incident.Open(st.Path("incidents.json"))
	f.src = report.Source{Config: f.e.Config, Totals: f.e.Totals, Events: f.e.Events, ISP: f.wan.Uptime, Notes: func(from int64) []incident.Outage { return f.inc.List("", from) }}
	f.rep = report.NewWeekly(st.Path("report.json"), f.src, f.n.Report)
	go f.e.Loop(f.stop)
	go f.n.Run(f.stop)
	go f.p.Loop(f.stop)
	go f.wan.Loop(f.stop)
	go f.exp.Loop(f.stop)
	go f.fwd.Run(f.stop)
	go f.rep.Loop(f.stop)
	return f, ""
}

// saveAll writes the history kept in memory to disk.
func (f *parts) saveAll() {
	f.e.SaveHistory()
	f.p.SaveHistory()
	f.wan.SaveHistory()
}

// shutdown stops the checks and saves history. It is safe to call twice.
func (f *parts) shutdown() {
	f.once.Do(func() {
		close(f.stop)
		f.e.Note("stop")
		f.e.SaveHistory()
		f.p.SaveHistory()
		f.wan.SaveHistory()
		f.store.Close()
	})
}

func runPC(port int, data string, hidden bool) {
	ln, host, running := listen(port)
	if running {
		tray.OpenWindow("http://" + host + "/")
		return
	}
	if ln == nil {
		tray.Fatal("Fanar could not open a local port near " + core.Itoa(port) + ". Start it with -port and another number.")
	}
	st, dir, err := openData(data)
	if err != nil {
		tray.Fatal("Fanar cannot write its data folder.\n\n" + err.Error())
	}
	f, msg := start(st, dir)
	if f == nil {
		tray.Fatal(msg)
	}
	url := "http://" + host + "/"
	s := server.NewServer(server.Options{Engine: f.e, Host: host, Dir: dir, Quit: tray.Quit, Alerts: f.n, SNMP: f.p, ISP: f.wan, Expiry: f.exp, Forward: f.fwd, Report: f.src, Weekly: f.rep, Backup: f.bak, BackupErr: f.bakErr, Incidents: f.inc, SaveAll: f.saveAll})
	srv := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 5 * time.Second}
	go srv.Serve(ln)
	if !hidden {
		go tray.OpenWindow(url)
	}
	tray.Run(f.e, url, f.shutdown) // returns when the person quits
	f.shutdown()
}

// listen takes the first free port. If Fanar already runs there, it says so.
func listen(port int) (net.Listener, string, bool) {
	for p := port; p < port+10; p++ {
		host := fmt.Sprintf("127.0.0.1:%d", p)
		ln, err := net.Listen("tcp4", host)
		if err == nil {
			return ln, host, false
		}
		c := http.Client{Timeout: 800 * time.Millisecond}
		if res, err := c.Get("http://" + host + "/api/ping"); err == nil {
			var v struct{ App string }
			json.NewDecoder(res.Body).Decode(&v)
			res.Body.Close()
			if v.App == "fanar" {
				return nil, host, true
			}
		}
	}
	return nil, "", false
}

// openData prefers a data folder next to the program, so the whole app is one
// folder to copy or back up. A program installed under Program Files (the
// MSI) uses the person's own %LOCALAPPDATA%\Fanar instead, and copies the
// one-line install's data there the first time (see pcdata.go).
func openData(want string) (*core.Store, string, error) {
	if want != "" {
		s, err := openStore(want)
		return s, want, err
	}
	exe, _ := os.Executable()
	local, err := os.UserConfigDir()
	if runtime.GOOS == "windows" && os.Getenv("LOCALAPPDATA") != "" {
		local, err = os.Getenv("LOCALAPPDATA"), nil
	}
	if err != nil {
		local = ""
	}
	p := placesFor(exe, local, []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramW6432")})
	var first error
	if p.beside != "" {
		s, err := openStore(p.beside)
		if err == nil {
			return s, p.beside, nil
		}
		first = err
	}
	if p.user == "" {
		return nil, "", first
	}
	if _, err := copyOnce(p.old, p.user); err != nil {
		// The old folder is untouched, so keep using it rather than start empty.
		s, err2 := openStore(p.old)
		if err2 == nil {
			return s, p.old, nil
		}
	}
	s, err := openStore(p.user)
	return s, p.user, err
}

// restored is the folder the data was moved to when a restore was finished
// at this start, "" otherwise.
var restored string

// openStore finishes a restore that waits in the data folder, then opens it.
// A restore that can't be finished leaves the data as it was and says why.
func openStore(dir string) (*core.Store, error) {
	if _, err := os.Stat(dir); err == nil {
		kept, err := snapshot.Apply(dir)
		if err != nil {
			return nil, fmt.Errorf("finishing the restore: %w", err)
		}
		restored = kept
	}
	return core.OpenStore(dir)
}
