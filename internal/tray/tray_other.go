//go:build !windows

package tray

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"fanar/internal/monitor"
)

// Builds for Linux and macOS run without a tray icon.

var quitCh = make(chan os.Signal, 1)

func Quit() { quitCh <- syscall.SIGTERM }

func Run(e *monitor.Engine, url string, _ func()) {
	fmt.Println("Fanar is running at", url)
	signal.Notify(quitCh, syscall.SIGINT, syscall.SIGTERM)
	<-quitCh
}

func OpenWindow(string) {}

func Fatal(msg string) {
	fmt.Fprintln(os.Stderr, msg)
	os.Exit(1)
}
