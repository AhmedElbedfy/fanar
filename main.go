// Fanar: a small network monitor. Draw the network, see what is up.
package main

import (
	"encoding/json"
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

const version = "1.3.0"

func init() { runtime.LockOSThread() } // the tray needs the main thread

func main() {
	port := flag.Int("port", 8470, "local port")
	data := flag.String("data", "", "data folder")
	hidden := flag.Bool("hidden", false, "start in the tray without opening the window")
	flag.Parse()

	debug.SetGCPercent(50)
	debug.SetMemoryLimit(96 << 20)

	ln, host, running := listen(*port)
	if running {
		openWindow("http://" + host + "/")
		return
	}
	if ln == nil {
		fatal("Fanar could not open a local port near " + itoa(*port) + ". Start it with -port and another number.")
	}

	store, dir, err := openData(*data)
	if err != nil {
		fatal("Fanar cannot write its data folder.\n\n" + err.Error())
	}
	cfg, err := store.LoadConfig()
	if err != nil {
		fatal("The saved map could not be read, so Fanar stopped without changing it.\n\nFile: " + store.path("fanar.json") +
			"\nProblem: " + err.Error() + "\n\nTo go back to an earlier day, replace it with a copy from the backup folder.")
	}

	n := NewNotifier(store.path("alerts.json"))
	e := NewEngine(store)
	e.onRemote = n.Alert
	e.events = store.LoadEvents(5000)
	e.SetConfig(cfg, time.Now())
	e.LoadHistory()
	e.log(Event{T: time.Now().Unix(), Kind: "start"})
	p := NewPoller(store.path("snmp.json"), store.path("snmp-history.bin"))
	p.Sync(cfg)

	stop := make(chan struct{})
	var once sync.Once
	shutdown := func() {
		once.Do(func() {
			close(stop)
			e.mu.Lock()
			e.log(Event{T: time.Now().Unix(), Kind: "stop"})
			e.mu.Unlock()
			e.SaveHistory()
			p.SaveHistory()
			store.Close()
		})
	}

	url := "http://" + host + "/"
	s := &Server{e: e, host: host, dir: dir, quit: quitTray, n: n, p: p}
	srv := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 5 * time.Second}
	go srv.Serve(ln)
	go e.Loop(stop)
	go n.Run(stop)
	go p.Loop(stop)
	if !*hidden {
		go openWindow(url)
	}
	runTray(e, url, shutdown) // returns when the person quits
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
func openData(want string) (*Store, string, error) {
	if want != "" {
		s, err := OpenStore(want)
		return s, want, err
	}
	var first error
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Join(filepath.Dir(exe), "data")
		s, err := OpenStore(dir)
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
	s, err := OpenStore(dir)
	return s, dir, err
}
