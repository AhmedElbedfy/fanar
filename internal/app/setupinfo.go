package app

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"fanar/internal/auth"
	"fanar/internal/https"
	"fanar/internal/service"
)

// ownAddresses writes the addresses this server answers to, one https://
// line each.
func ownAddresses(t *strings.Builder, port string) {
	for _, n := range https.OwnNames() {
		if ip := net.ParseIP(n); n == "localhost" || (ip != nil && (ip.IsLoopback() || ip.IsLinkLocalUnicast())) {
			continue
		}
		fmt.Fprintf(t, "  https://%s/\n", net.JoinHostPort(n, port))
	}
}

// infoFile is written by server mode each time it starts, with what
// "fanar setup-info" needs that only the running server knows: the port it
// listens on and its certificate's fingerprint. Nothing secret.
const infoFile = "server-info.json"

type serverInfo struct {
	Version     string `json:"version"`
	Port        string `json:"port"`
	Fingerprint string `json:"fingerprint"` // SHA-256 of the certificate, as the browser shows it
	Started     int64  `json:"started"`
}

var codeRe = regexp.MustCompile(`[A-Z2-7]{4}-[A-Z2-7]{4}-[A-Z2-7]{4}`)

// setupInfoCmd handles "fanar setup-info": everything a person needs after
// installing server mode, in one place, for an administrator of the server.
// The Start menu shortcut "Fanar server setup" runs it with -window. Started
// without administrator rights, it asks Windows to start it again as an
// administrator (the UAC prompt), because the data folder is closed to
// everyone else, and that is what keeps the setup code for someone at the
// server.
func setupInfoCmd(args []string) int {
	fs := flag.NewFlagSet("setup-info", flag.ContinueOnError)
	data := fs.String("data", "", "data folder (default: ProgramData\\Fanar)")
	window := fs.Bool("window", false, "show it in a window instead of the terminal")
	elevated := fs.Bool("elevated", false, "set when Fanar started itself as an administrator")
	if fs.Parse(args) != nil {
		fmt.Println("Use: fanar setup-info [-window] [-data DIR]")
		return 2
	}
	dir := *data
	if dir == "" {
		dir = service.DefaultData()
	}
	text, err := setupInfo(dir, 20*time.Second)
	if errors.Is(err, os.ErrPermission) {
		if !*elevated {
			if elevate(append(slices.Clone(args), "-elevated")) == nil {
				return 0 // the copy started as an administrator shows it
			}
		}
		text = "Only an administrator of this server can see Fanar's setup code and certificate, because they are in its protected data folder:\n\n  " + dir +
			"\n\nOn Windows, open \"Fanar server setup\" from the Start menu and choose Yes when Windows asks, or run fanar setup-info in a terminal opened as administrator. Elsewhere, run it with sudo."
		show(*window, text, true)
		return 1
	}
	if err != nil {
		show(*window, err.Error(), true)
		return 1
	}
	if *window {
		text += "\n\nCtrl+C copies this text."
	}
	show(*window, text, false)
	return 0
}

// setupInfo builds the text: where to open Fanar, the setup code while
// there is no account, and the certificate's fingerprint. It waits up to
// wait for a server that is still starting, as right after an install.
func setupInfo(dir string, wait time.Duration) (string, error) {
	until := time.Now().Add(wait)
	read := func(name string) ([]byte, error) {
		for {
			b, err := os.ReadFile(filepath.Join(dir, name))
			if !errors.Is(err, os.ErrNotExist) || time.Now().After(until) {
				return b, err
			}
			time.Sleep(500 * time.Millisecond)
		}
	}
	b, err := read(infoFile)
	if errors.Is(err, os.ErrNotExist) {
		how := "Check that the Fanar service is running (in Services, or with Get-Service Fanar in PowerShell)"
		switch {
		case service.InContainer():
			how = "Check that the container runs server mode (docker ps, and docker logs with its name)"
		case runtime.GOOS == "linux":
			how = "Check that the Fanar service is running (systemctl status fanar, and journalctl -u fanar)"
		}
		return "", fmt.Errorf("Fanar's server mode hasn't started yet with the data folder %s.\n\n%s, and read fanar.log in that folder for the reason it stopped", dir, how)
	}
	if err != nil {
		return "", err
	}
	var info serverInfo
	if err := json.Unmarshal(b, &info); err != nil || info.Port == "" {
		return "", fmt.Errorf("%s could not be read. Restart the Fanar service to write it again", infoFile)
	}

	var t strings.Builder
	fmt.Fprintf(&t, "Fanar server %s, started %s\n\nOpen Fanar in a browser on the office network:\n", info.Version, time.Unix(info.Started, 0).Format("2006-01-02 15:04"))
	if service.InContainer() {
		// The container's own addresses are Docker's, not ones a browser
		// can reach.
		fmt.Fprintf(&t, "  https://DOCKER-HOST:PORT/\nwith the Docker host's name or address, and the host port published for the container's port %s (the example compose file publishes 8443).\n\n", info.Port)
	} else {
		ownAddresses(&t, info.Port)
		fmt.Fprintf(&t, "On this server: https://%s/\n\n", net.JoinHostPort("localhost", info.Port))
	}

	a, err := auth.Open(filepath.Join(dir, "users.json"))
	if err != nil {
		return "", err
	}
	if a.NeedsSetup() {
		b, err := read("setup-code.txt")
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		if code := codeRe.Find(b); code != nil {
			fmt.Fprintf(&t, "Setup code for the first admin:\n\n  %s\n\nEnter it on Fanar's first page with a name and a password of 12 characters or more. It changes each time Fanar starts, and is deleted once the first admin exists.\n\n", code)
		} else {
			t.WriteString("There is no account yet, but no setup code either. Restart the Fanar service to make one.\n\n")
		}
	} else {
		t.WriteString("An admin account exists, so there is no setup code. Sign in with it. For a lost password: " + service.Hint("user reset NAME") + "\n\n")
	}
	fmt.Fprintf(&t, "If the browser warns about the certificate (it does the first time, because Fanar made its own), go on only if the certificate it shows has this SHA-256 fingerprint:\n\n  %s", info.Fingerprint)
	return t.String(), nil
}

// show prints the text, or puts it in a window for the Start menu shortcut.
func show(window bool, text string, bad bool) {
	if window && messageBox("Fanar server setup", text, bad) {
		return
	}
	if bad {
		fmt.Fprintln(os.Stderr, text)
		return
	}
	fmt.Println(text)
}
