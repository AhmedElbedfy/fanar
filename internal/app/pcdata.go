package app

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// PC mode's data folder.
//
// A copy of fanar.exe in a folder the person owns (the one-line install,
// or C:\Tools\Fanar) keeps its data beside it. A copy installed for every
// user under Program Files (the MSI) can't: the folder is read-only for
// people, and one PC can have several people. It uses %LOCALAPPDATA%\Fanar,
// so each Windows user has their own map, and the service's data in
// %ProgramData%\Fanar is never touched.

// pcPlaces says where PC mode looks for its data folder.
type pcPlaces struct {
	beside string // the data folder beside the program; "" when installed under Program Files
	user   string // the person's own folder, %LOCALAPPDATA%\Fanar
	old    string // the one-line install's data folder, copied to user once
}

// placesFor works out pcPlaces from the program's path, the person's
// %LOCALAPPDATA% (or config folder) and the Program Files folders.
func placesFor(exe, local string, programFiles []string) pcPlaces {
	var p pcPlaces
	if local != "" {
		p.user = filepath.Join(local, "Fanar")
	}
	if exe == "" {
		return p
	}
	if !under(exe, programFiles) {
		p.beside = filepath.Join(filepath.Dir(exe), "data")
		return p
	}
	if local != "" {
		p.old = filepath.Join(local, "Programs", "Fanar", "data")
	}
	return p
}

// under reports whether path sits inside one of the folders. Windows paths
// don't care about case.
func under(path string, roots []string) bool {
	path = filepath.Clean(path)
	for _, r := range roots {
		if r == "" {
			continue
		}
		r = filepath.Clean(r) + string(filepath.Separator)
		if len(path) > len(r) && strings.EqualFold(path[:len(r)], r) {
			return true
		}
	}
	return false
}

// hasMap reports whether dir holds a saved map.
func hasMap(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "fanar.json"))
	return err == nil
}

// copyOnce copies the one-line install's data folder old to dst the first
// time the installed Fanar starts, so the person keeps their map. It does
// nothing when dst already has a map, when old has none, or when dst holds
// something else. old is never changed. It copies to a temporary folder
// first and renames it, so a copy cut short is never taken for the data.
func copyOnce(old, dst string) (bool, error) {
	if old == "" || dst == "" || hasMap(dst) || !hasMap(old) {
		return false, nil
	}
	if ents, err := os.ReadDir(dst); err == nil && len(ents) > 0 {
		return false, nil
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	tmp := dst + ".copying"
	os.RemoveAll(tmp) // only ever a copy of ours that was cut short
	if err := copyTree(old, tmp); err != nil {
		os.RemoveAll(tmp)
		return false, err
	}
	os.Remove(dst) // empty, checked above
	if err := os.Rename(tmp, dst); err != nil {
		os.RemoveAll(tmp)
		return false, err
	}
	return true, nil
}

// copyTree copies the files and folders under src to dst, with their
// permissions. Links are skipped.
func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		to := filepath.Join(dst, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.IsDir():
			return os.MkdirAll(to, 0o700)
		case !info.Mode().IsRegular():
			return nil
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, info.Mode().Perm())
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			out.Close()
			return err
		}
		if err := out.Close(); err != nil {
			return err
		}
		return os.Chtimes(to, info.ModTime(), info.ModTime())
	})
}
