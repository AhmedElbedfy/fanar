//go:build !windows

package service

import (
	"errors"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
)

// On Linux the Fanar package (.deb) or install.sh installs the systemd unit
// "fanar", which sets FANAR_SERVICE=systemd and runs
// "fanar -server -data /var/lib/fanar" as the system user fanar. Install,
// Uninstall, Start, Stop and Status stay Windows-only: on Linux, systemctl
// and the package manager own the service. See packaging/linux/NOTES.md.

var errOnlyWindows = errors.New("on Linux, install Fanar with its package or install.sh, then use systemctl (see https://ahmedelbedfy.github.io/fanar/linux.html). To try server mode without installing, run \"fanar -server -data DIR\" in the foreground")

// LinuxData is the data folder of the Linux service.
const LinuxData = "/var/lib/fanar"

// IsService reports whether systemd started this process from Fanar's own
// unit. The unit sets FANAR_SERVICE=systemd; anyone else setting it only
// puts their own process in server mode.
func IsService() bool { return os.Getenv("FANAR_SERVICE") == "systemd" }

// DefaultData is the Linux service's data folder once Fanar is installed
// there, so "sudo fanar user reset NAME" finds it. Otherwise a folder in the
// person's own configuration folder.
func DefaultData() string {
	if runtime.GOOS == "linux" {
		if fi, err := os.Stat(LinuxData); err == nil && fi.IsDir() {
			return LinuxData
		}
	}
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, "fanar-server")
	}
	return "data"
}

func Install(Options) (Installed, error) { return Installed{}, errOnlyWindows }
func Uninstall() error                   { return errOnlyWindows }
func Start() error                       { return errOnlyWindows }
func Stop() error                        { return errOnlyWindows }
func Status() (string, error)            { return "", errOnlyWindows }

// Run runs server mode under systemd: SIGTERM (systemctl stop) closes stop.
// An error makes the process end with exit code 1, so the unit's
// Restart=on-failure starts it again, as Windows' recovery actions do.
func Run(fn func(stop <-chan struct{}) error) error {
	if !IsService() {
		return errOnlyWindows
	}
	stop := make(chan struct{})
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	go func() { <-sig; close(stop) }()
	return fn(stop)
}

// Report is the Windows event log; under systemd, stderr goes to the journal.
func Report(string) {}
