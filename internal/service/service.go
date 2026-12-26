package service

import (
	"errors"
	"os"
	"runtime"
	"strings"
)

// Name is the Windows service name, also used for the firewall rule.
const Name = "Fanar"

// Options for Install.
type Options struct {
	Exe  string // the fanar.exe to install; it is copied to Program Files
	Data string // the data folder; empty for %ProgramData%\Fanar
	Port int    // the HTTPS port, for the firewall rule
}

// Installed is what Install did, for the person running it.
type Installed struct {
	Exe  string
	Data string
}

// The Fanar installer (MSI) puts the service's own copy of fanar.exe in
// %ProgramFiles%\Fanar\Server and owns the service, its firewall rules and
// its event log source. "fanar service install" and "uninstall" leave such
// a service alone, so Windows Installer's record of it stays true.
func fromInstaller(binaryPath string) bool {
	return strings.Contains(strings.ToLower(binaryPath), `\fanar\server\fanar.exe`)
}

var errInstaller = errors.New("this Fanar service was installed with the Fanar installer (MSI). To update it, run the newer MSI. To remove it, use Settings > Apps > Fanar")

// InContainer reports whether Fanar runs from its Docker image, which sets
// FANAR_CONTAINER=docker. Server mode then names "docker exec" in its hints
// and exits with code 1 to finish a restore, so the container's restart
// policy starts it again. Anyone else setting it only changes those hints.
func InContainer() bool { return os.Getenv("FANAR_CONTAINER") == "docker" }

// Hint is how an administrator runs a Fanar command on this server, such as
// Hint("setup-info"): the Start menu item and "fanar setup-info" on
// Windows, sudo on a Linux install, docker exec in the image.
func Hint(cmd string) string {
	switch {
	case InContainer():
		return "docker exec fanar fanar " + cmd + " (with your container's name)"
	case runtime.GOOS == "windows":
		if cmd == "setup-info" {
			return "Start > Fanar server setup, or fanar setup-info in a terminal opened as administrator"
		}
		return "fanar " + cmd + " in a terminal opened as administrator"
	case cmd == "setup-info" && IsService():
		return "sudo fanar-server info"
	}
	return "sudo fanar " + cmd
}
