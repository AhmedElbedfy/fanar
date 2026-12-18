// Fanar: a small network monitor. Draw the network, see what is up.
//
// This file only starts the app. The wiring is in internal/app, and each
// feature has its own folder under internal/. AGENTS.md has the map.
package main

import (
	"runtime"

	"fanar/internal/app"
)

func init() { runtime.LockOSThread() } // the tray needs the main thread

func main() { app.Run() }
