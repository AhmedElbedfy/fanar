// Package app starts Fanar: it reads the flags, opens the data folder, wires
// the features together and stops them cleanly.
package app

import (
	"encoding/json"
	"fanar/internal/alerts"
	"fanar/internal/core"
	"fanar/internal/monitor"
	"fanar/internal/server"
	"fanar/internal/snmp"
	"fanar/internal/tray"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sync"
	"time"
)

// Run starts Fanar and returns when the person quits. Call it from the main
// goroutine, locked to the main thread, because the tray needs it.
func Run() {
	port := flag.Int("port", 8470, "local port")
	data := flag.String("data", "", "data folder")
	hidden := flag.Bool("hidden", false, "start in the tray without opening the window")
	flag.Parse()

	debug.SetGCPercent(50)
	debug.SetMemoryLimit(96 << 20)

	ln, host, running := listen(*port)
	if running {
		tray.OpenWindow("http://" + host + "/")
		return
	}
	if ln == nil {
		tray.Fatal("Fanar could not open a local port near " + core.Itoa(*port) + ". Start it with -port and another number.")
	}

	store, dir, err := openData(*data)
	if err != nil {
		tray.Fatal("Fanar cannot write its data folder.\n\n" + err.Error())
	}
	cfg, err := store.LoadConfig()
	if err != nil {
		tray.Fatal("The saved map could not be read, so Fanar stopped without changing it.\n\nFile: " + store.Path("fanar.json") +
			"\nProblem: " + err.Error() + "\n\nTo go back to an earlier day, replace it with a copy from the backup folder.")
	}

	n := alerts.NewNotifier(store.Path("alerts.json"))
	e := monitor.NewEngine(store)
	e.OnRemote(n.Alert)
	e.Restore(store.LoadEvents(5000))
	e.SetConfig(cfg, time.Now())
	e.LoadHistory()
	e.Note("start")
	p := snmp.NewPoller(store.Path("snmp.json"), store.Path("snmp-history.bin"))
	p.Sync(cfg)

	stop := make(chan struct{})
	var once sync.Once
	shutdown := func() {
		once.Do(func() {
			close(stop)
			e.Note("stop")
			e.SaveHistory()
			p.SaveHistory()
			store.Close()
		})
	}

	url := "http://" + host + "/"
	s := server.NewServer(server.Options{Engine: e, Host: host, Dir: dir, Quit: tray.QuitTray, Alerts: n, SNMP: p})
	srv := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 5 * time.Second}
	go srv.Serve(ln)
	go e.Loop(stop)
	go n.Run(stop)
	go p.Loop(stop)
	if !*hidden {
		go tray.OpenWindow(url)
	}
	tray.RunTray(e, url, shutdown) // returns when the person quits
	shutdown()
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
// folder to copy or back up.
func openData(want string) (*core.Store, string, error) {
	if want != "" {
		s, err := core.OpenStore(want)
		return s, want, err
	}
	var first error
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Join(filepath.Dir(exe), "data")
		s, err := core.OpenStore(dir)
		if err == nil {
			return s, dir, nil
		}
		first = err
	}
	base, err := os.UserConfigDir()
	if runtime.GOOS == "windows" && os.Getenv("LOCALAPPDATA") != "" {
		base, err = os.Getenv("LOCALAPPDATA"), nil
	}
	if err != nil {
		return nil, "", first
	}
	dir := filepath.Join(base, "Fanar")
	s, err := core.OpenStore(dir)
	return s, dir, err
}
