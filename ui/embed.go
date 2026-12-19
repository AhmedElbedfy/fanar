// Package ui holds the window: the HTML, scripts, styles and fonts that the
// server sends to the browser. Nothing here runs on the server.
package ui

import "embed"

// Files is the window, served at /.
//
//go:embed index.html style.css icon.svg manifest.json status.html status.css *.js fonts
var Files embed.FS
