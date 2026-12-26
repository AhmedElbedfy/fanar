//go:build !windows

package app

import (
	"fmt"
	"os"
	"syscall"
)

// closeDataFolder makes server mode's data folder 0700 when Fanar owns it
// and others may open it. The systemd unit and the Docker image make it
// 0700 already, but a folder made by hand, or a container volume made by a
// builder that leaves its mode at 0755, would let other accounts list it.
// The files in it are 0600 either way. It returns a line for fanar.log, or
// "" when nothing changed.
func closeDataFolder(dir string) string {
	fi, err := os.Stat(dir)
	if err != nil || fi.Mode().Perm()&0o077 == 0 {
		return ""
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); !ok || int(st.Uid) != os.Getuid() {
		return ""
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return ""
	}
	return fmt.Sprintf("The data folder %s was open to other accounts (%04o); Fanar closed it (0700).", dir, fi.Mode().Perm())
}
