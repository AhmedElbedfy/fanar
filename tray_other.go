//go:build !windows

package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"
)

// Builds for Linux and macOS run without a tray icon.

var quitCh = make(chan os.Signal, 1)

func quitTray() { quitCh <- syscall.SIGTERM }

func runTray(e *Engine, url string, _ func()) {
	fmt.Println("Fanar is running at", url)
	signal.Notify(quitCh, syscall.SIGINT, syscall.SIGTERM)
	<-quitCh
}

func openWindow(string) {}

func fatal(msg string) {
	fmt.Fprintln(os.Stderr, msg)
	os.Exit(1)
}
