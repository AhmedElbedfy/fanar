//go:build linux

package service

import (
	"fmt"
	"os"
	"syscall"
)

// AsDataOwner lets "sudo fanar user ..." work on Linux. Run as root on a data
// folder that another account owns (the service's user fanar), it switches
// this process to that account first, so the files it writes stay readable
// by the service and are never left owned by root. As anyone else, or on a
// folder root owns, it does nothing.
func AsDataOwner(dir string) error {
	if os.Geteuid() != 0 {
		return nil
	}
	fi, err := os.Stat(dir)
	if err != nil {
		return nil // nothing there yet; the command says what is missing
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || st.Uid == 0 {
		return nil
	}
	// Go applies these to every thread of the process (Go 1.16 and newer).
	if err := syscall.Setgroups([]int{}); err != nil {
		return fmt.Errorf("could not switch to the account that owns %s: %w", dir, err)
	}
	if err := syscall.Setgid(int(st.Gid)); err != nil {
		return fmt.Errorf("could not switch to the account that owns %s: %w", dir, err)
	}
	if err := syscall.Setuid(int(st.Uid)); err != nil {
		return fmt.Errorf("could not switch to the account that owns %s: %w", dir, err)
	}
	return nil
}
