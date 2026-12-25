//go:build !windows

package app

import "errors"

// messageBox has no window to use here, so the text is printed instead.
func messageBox(title, text string, bad bool) bool { return false }

// elevate isn't done for the person here: run the command with sudo.
func elevate(args []string) error { return errors.ErrUnsupported }
