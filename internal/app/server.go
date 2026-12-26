package app

import (
	"crypto/rand"
	"crypto/tls"
	"encoding/base32"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"fanar/internal/audit"
	"fanar/internal/auth"
	"fanar/internal/core"
	"fanar/internal/https"
	"fanar/internal/server"
	"fanar/internal/service"
)

// runServer runs server mode: HTTPS on the office network, with accounts.
// As a Windows service, Windows starts and stops it; otherwise Ctrl+C stops
// it.
func runServer(data string, port int) {
	if data == "" {
		data = service.DefaultData()
	}
	run := func(stop <-chan struct{}) error { return serve(data, port, stop) }
	if service.IsService() {
		// As a service nobody sees the error, so it goes in fanar.log too
		// (the service also writes it to the Application event log).
		run = func(stop <-chan struct{}) error {
			err := serve(data, port, stop)
			if err != nil {
				if f, e := os.OpenFile(filepath.Join(data, "fanar.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); e == nil {
					f.WriteString(time.Now().Format("2006-01-02 15:04:05 ") + "Fanar could not start: " + err.Error() + "\n")
					f.Close()
				}
			}
			return err
		}
		if err := service.Run(run); err != nil {
			log.Fatal(err)
		}
		return
	}
	stop := make(chan struct{})
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	go func() { <-sig; close(stop) }()
	if err := run(stop); err != nil {
		fmt.Fprintln(os.Stderr, "Fanar stopped:", err)
		os.Exit(1)
	}
}

// serve starts everything for server mode and returns when stop closes.
// port, when not 0, replaces the port in server.json's addr: the MSI starts
// the service with -port SERVERPORT, so the port and its firewall rules are
// set in one place.
func serve(data string, port int, stop <-chan struct{}) error {
	st, err := openStore(data)
	if err != nil {
		return fmt.Errorf("Fanar cannot write its data folder %s: %w", data, err)
	}
	logf, _ := os.OpenFile(filepath.Join(data, "fanar.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	say := func(format string, a ...any) {
		line := time.Now().Format("2006-01-02 15:04:05 ") + fmt.Sprintf(format, a...) + "\n"
		fmt.Print(line)
		if logf != nil {
			logf.WriteString(line)
		}
	}
	if note := closeDataFolder(data); note != "" {
		say("%s", note)
	}
	conf, err := https.Load(st.Path("server.json"))
	if err != nil {
		return err
	}
	for _, n := range conf.Notes {
		say("%s", n)
	}
	if port != 0 {
		host, was, _ := net.SplitHostPort(conf.Addr)
		if was != strconv.Itoa(port) {
			say("Using port %d from the service's -port (the installer's SERVERPORT) instead of %s in server.json. To change it, give SERVERPORT to the installer.", port, was)
		}
		conf.Addr = net.JoinHostPort(host, strconv.Itoa(port))
	}
	tlsConf, fingerprint, err := conf.TLS(data)
	if err != nil {
		return err
	}
	a, err := auth.Open(st.Path("users.json"))
	if err != nil {
		return err
	}
	al, err := audit.Open(st.Path("audit.jsonl"), conf.Syslog)
	if err != nil {
		return err
	}
	defer al.Close()
	if restored != "" {
		say("Finished restoring a backup. The data as it was is in %s", filepath.Join(data, restored))
		al.Add(audit.Entry{Action: "fanar-restore-applied", OK: true, Detail: "the data as it was is in " + restored})
	}

	f, msg := start(st, data)
	if f == nil {
		return errors.New(msg)
	}
	defer f.shutdown()
	al.Tap(f.fwd.Audit)

	codeFile := st.Path("setup-code.txt")
	if a.NeedsSetup() {
		code := setupCode()
		a.SetSetupCode(code)
		text := "Fanar has no accounts yet. Open Fanar in a browser and enter this setup code to create the first admin:\n\n    " + code + "\n\nThis file is deleted once the admin exists. The code changes each time Fanar starts.\n"
		core.WriteAtomic(codeFile, []byte(text))
		say("No accounts yet. The setup code for the first admin is in %s. An administrator on the server sees it with the addresses and the certificate fingerprint with: %s", codeFile, service.Hint("setup-info"))
		al.Add(audit.Entry{Action: "setup-code", OK: true, Detail: "written to setup-code.txt"})
		go func() { // delete the code once it has been used
			for {
				select {
				case <-stop:
					return
				case <-time.After(5 * time.Second):
					if !a.NeedsSetup() {
						os.Remove(codeFile)
						return
					}
				}
			}
		}()
	} else {
		os.Remove(codeFile)
	}

	// After a restore, a service stops with an error, so Windows (its
	// recovery settings), systemd (Restart=on-failure) or Docker (the
	// container's restart policy) starts it again and the restore is
	// finished at start. Run in a terminal, Fanar asks to be started again
	// instead.
	var restart func()
	if service.IsService() || service.InContainer() {
		restart = func() {
			say("Stopping so Fanar is started again and finishes the restore.")
			f.shutdown()
			os.Exit(1)
		}
	}
	s := server.NewServer(server.Options{Engine: f.e, Dir: data, Alerts: f.n, SNMP: f.p, ISP: f.wan, Expiry: f.exp, Forward: f.fwd, Report: f.src, Weekly: f.rep, Backup: f.bak, BackupErr: f.bakErr, Incidents: f.inc, SaveAll: f.saveAll, Restart: restart, Server: true, Auth: a, Audit: al, Net: conf})
	ln, err := net.Listen("tcp", conf.Addr)
	if err != nil {
		return fmt.Errorf("Fanar could not listen on %s: %w. Change addr in %s", conf.Addr, err, st.Path("server.json"))
	}
	srv := &http.Server{
		Handler:           s.Handler(),
		TLSConfig:         tlsConf,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    32 << 10,
		ErrorLog:          log.New(discard{}, "", 0), // TLS errors from scanners are noise
	}
	go srv.Serve(tls.NewListener(ln, tlsConf))
	say("Fanar %s server mode on https://%s (certificate SHA-256 %s)", core.Version, displayAddr(conf.Addr), fingerprint)
	_, p, _ := net.SplitHostPort(conf.Addr)
	info := serverInfo{Version: core.Version, Port: p, Fingerprint: fingerprint, Started: time.Now().Unix()}
	if b, err := json.MarshalIndent(info, "", " "); err == nil {
		core.WriteAtomic(st.Path(infoFile), b)
	}
	al.Add(audit.Entry{Action: "start", OK: true, Detail: "version " + core.Version})
	<-stop
	srv.Close()
	al.Add(audit.Entry{Action: "stop", OK: true})
	say("Fanar stopped")
	return nil
}

type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }

// setupCode is 12 random letters and digits in three groups, easy to type.
func setupCode() string {
	b := make([]byte, 8)
	rand.Read(b)
	s := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b)[:12]
	return s[:4] + "-" + s[4:8] + "-" + s[8:]
}

func displayAddr(addr string) string {
	host, port, _ := net.SplitHostPort(addr)
	if host == "" || host == "0.0.0.0" || host == "::" {
		host, _ = os.Hostname()
	}
	return net.JoinHostPort(host, port)
}

// serviceCmd handles "fanar service ...".
func serviceCmd(args []string) int {
	if len(args) == 0 {
		fmt.Println("Use: fanar service install [-data DIR] | uninstall | start | stop | status")
		return 2
	}
	fs := flag.NewFlagSet("service", flag.ContinueOnError)
	data := fs.String("data", "", "data folder (default: ProgramData\\Fanar)")
	fs.Parse(args[1:])
	var err error
	switch args[0] {
	case "install":
		exe, _ := os.Executable()
		dir := *data
		if dir == "" {
			dir = service.DefaultData()
		}
		port := 8443
		if c, e := https.Load(filepath.Join(dir, "server.json")); e == nil {
			if _, p, e := net.SplitHostPort(c.Addr); e == nil {
				port, _ = strconv.Atoi(p)
			}
		}
		var done service.Installed
		if done, err = service.Install(service.Options{Exe: exe, Data: dir, Port: port}); err == nil {
			fmt.Printf("Fanar is installed as a Windows service and running.\n\n  Program:  %s\n  Data:     %s\n  Address:  https://%s:%d/\n\n", done.Exe, done.Data, hostname(), port)
			fmt.Printf("Open the address in a browser. Your browser warns about the certificate the first time,\nbecause Fanar made it itself. The setup code for the first admin is in:\n\n  %s\n\nfanar setup-info shows it with every address and the certificate's fingerprint.\n\n", filepath.Join(done.Data, "setup-code.txt"))
			fmt.Println("Settings such as the port, the allowed networks or your own certificate are in server.json in the data folder. Restart the service after changing it.")
		}
	case "uninstall":
		if err = service.Uninstall(); err == nil {
			fmt.Println("The Fanar service is removed. Its data folder is kept.")
		}
	case "start":
		err = service.Start()
	case "stop":
		err = service.Stop()
	case "status":
		var s string
		if s, err = service.Status(); err == nil {
			fmt.Println("Fanar service:", s)
		}
	default:
		fmt.Println("Use: fanar service install | uninstall | start | stop | status")
		return 2
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Fanar:", err)
		return 1
	}
	return 0
}

// userCmd handles "fanar user list|unlock|reset", for an admin at the
// server who is locked out, has lost their password or phone, or forgot
// what an account was renamed to. It works while the service runs, because
// Fanar reloads users.json when it changes.
func userCmd(args []string) int {
	use := func() int {
		fmt.Println("Use:\n  fanar user list [-data DIR]\n  fanar user unlock NAME [-data DIR]\n  fanar user reset NAME [-totp] [-data DIR]")
		return 2
	}
	if len(args) < 1 || (args[0] != "list" && len(args) < 2) {
		return use()
	}
	cmd, rest := args[0], args[1:]
	name := ""
	if cmd != "list" {
		name, rest = args[1], args[2:]
	}
	fs := flag.NewFlagSet("user", flag.ContinueOnError)
	data := fs.String("data", "", "data folder (default: ProgramData\\Fanar)")
	totp := fs.Bool("totp", false, "also remove two-step login, for a lost phone")
	if fs.Parse(rest) != nil {
		return use()
	}
	dir := *data
	if dir == "" {
		dir = service.DefaultData()
	}
	// Linux: "sudo fanar user ..." runs as the service's account, so
	// users.json stays readable by the service.
	if err := service.AsDataOwner(dir); err != nil {
		fmt.Fprintln(os.Stderr, "Fanar:", err)
		return 1
	}
	a, err := auth.Open(filepath.Join(dir, "users.json"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "Fanar:", err)
		return 1
	}
	note := func(detail string) {
		if al, e := audit.Open(filepath.Join(dir, "audit.jsonl"), ""); e == nil {
			al.Add(audit.Entry{User: "server console", Action: "user-change", OK: true, Detail: detail})
			al.Close()
		}
	}
	switch cmd {
	case "list":
		for _, u := range a.List() {
			extra := ""
			if u.Source == auth.FromDir {
				extra += ", from the directory"
			}
			if u.Disabled {
				extra += ", turned off"
			}
			if u.Locked {
				extra += ", LOCKED"
			}
			fmt.Printf("  %-40s %s%s\n", u.Name, u.Role, extra)
		}
		return 0
	case "unlock":
		id := ""
		for _, u := range a.List() {
			if strings.EqualFold(u.Name, name) {
				id = u.ID
			}
		}
		if id == "" {
			err = auth.ErrNoUser
			break
		}
		if _, err = a.Update(id, auth.Change{Unlock: true}); err == nil {
			note(name + ": unlocked")
			fmt.Printf("%s is unlocked. Wrong tries from an address are forgotten when the service restarts.\n", name)
			return 0
		}
	case "reset":
		var pw string
		if pw, err = a.ResetByName(name, *totp); err == nil {
			note(name + ": password reset" + map[bool]string{true: ", two-step login removed"}[*totp])
			fmt.Printf("New temporary password for %s:\n\n    %s\n\nThey must choose their own password when they sign in.\n", name, pw)
			return 0
		}
	default:
		return use()
	}
	fmt.Fprintln(os.Stderr, "Fanar:", strings.TrimSuffix(err.Error(), "."))
	return 1
}

func hostname() string {
	h, _ := os.Hostname()
	if h == "" {
		return "this-server"
	}
	return h
}
