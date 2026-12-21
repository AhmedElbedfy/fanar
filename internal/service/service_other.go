//go:build !windows

package service

import (
	"errors"
	"os"
	"path/filepath"
)

// Linux, Proxmox and Docker come later. Until then server mode runs in the
// foreground with "fanar -server", for testing.

var errOnlyWindows = errors.New("installing Fanar as a service works on Windows only for now. On this system, run \"fanar -server -data DIR\" in the foreground")

func IsService() bool { return false }

func DefaultData() string {
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, "fanar-server")
	}
	return "data"
}

func Install(Options) (Installed, error)         { return Installed{}, errOnlyWindows }
func Uninstall() error                           { return errOnlyWindows }
func Start() error                               { return errOnlyWindows }
func Stop() error                                { return errOnlyWindows }
func Status() (string, error)                    { return "", errOnlyWindows }
func Run(func(stop <-chan struct{}) error) error { return errOnlyWindows }
func Report(string)                              {}
