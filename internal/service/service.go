package service

import (
	"errors"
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
