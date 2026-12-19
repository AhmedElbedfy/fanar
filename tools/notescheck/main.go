// Command notescheck fails when a feature folder's code changed after the
// last time someone checked its NOTES.md.
//
// Every folder under internal/, and ui/, must have a NOTES.md with a line
//
//	Stamp: 1.5.0 (2026-12-19)
//
// The date is optional. It lets a second change within one version move the
// stamp too.
//
// Whoever changes code in the folder reads the notes, fixes what is no longer
// true, and sets the stamp to the version they are working on. Changing the
// stamp line is the signal that the notes were checked. The check uses git:
// a folder is stale when a commit changed its code (not its tests or its
// NOTES.md) and no later commit changed its stamp line.
//
// Run it from anywhere inside the repository:
//
//	go run ./tools/notescheck
//
// It needs the full git history; in a shallow clone it stops and says so.
package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// stampRe is the stamp line. Keep it in step with AGENTS.md.
var stampRe = regexp.MustCompile(`(?m)^Stamp: (\d+\.\d+\.\d+)(?: \(\d{4}-\d{2}-\d{2}\))?\s*$`)

// gitStamp finds changes to the stamp line in git's diffs (POSIX regex).
const gitStamp = "^Stamp: [0-9]"

func main() {
	root, err := git(".", "rev-parse", "--show-toplevel")
	if err != nil {
		fmt.Fprintln(os.Stderr, "notescheck: run it inside the Fanar git repository:", err)
		os.Exit(2)
	}
	problems, err := check(strings.TrimSpace(root))
	if err != nil {
		fmt.Fprintln(os.Stderr, "notescheck:", err)
		os.Exit(2)
	}
	if len(problems) > 0 {
		for _, p := range problems {
			fmt.Println("✗", p)
		}
		fmt.Println("\nRead the NOTES.md of each folder above, fix what is no longer true, and set its Stamp line to the version you are working on. See AGENTS.md.")
		os.Exit(1)
	}
	fmt.Println("✓ every feature's NOTES.md was checked after its last code change")
}

// check returns one line per folder whose notes are missing or stale.
func check(root string) ([]string, error) {
	if out, _ := git(root, "rev-parse", "--is-shallow-repository"); strings.TrimSpace(out) == "true" {
		return nil, errors.New("this clone is shallow, so the history is missing. Run: git fetch --unshallow (in CI, use fetch-depth: 0)")
	}
	dirs, err := features(root)
	if err != nil {
		return nil, err
	}
	var problems []string
	for _, dir := range dirs {
		p, err := checkDir(root, dir)
		if err != nil {
			return nil, err
		}
		if p != "" {
			problems = append(problems, p)
		}
	}
	return problems, nil
}

// features lists the folders that must have notes: each folder under
// internal/ that holds Go files, and ui/.
func features(root string) ([]string, error) {
	var dirs []string
	err := filepath.WalkDir(filepath.Join(root, "internal"), func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if m, _ := filepath.Glob(filepath.Join(p, "*.go")); len(m) > 0 {
				rel, _ := filepath.Rel(root, p)
				dirs = append(dirs, filepath.ToSlash(rel))
			}
		}
		return nil
	})
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if _, err := os.Stat(filepath.Join(root, "ui")); err == nil {
		dirs = append(dirs, "ui")
	}
	sort.Strings(dirs)
	return dirs, nil
}

func checkDir(root, dir string) (string, error) {
	notes := dir + "/NOTES.md"
	b, err := os.ReadFile(filepath.Join(root, notes))
	if err != nil {
		return dir + ": has no NOTES.md", nil
	}
	if !stampRe.Match(b) {
		return notes + `: has no "Stamp: x.y.z" or "Stamp: x.y.z (YYYY-MM-DD)" line`, nil
	}
	code := []string{"--", dir, ":(exclude)" + notes, ":(exclude,glob)" + dir + "/**/*_test.go"}

	// Uncommitted work: code edited in the working tree needs the stamp
	// edited too.
	changed, err := git(root, append([]string{"diff", "HEAD", "--name-only"}, code...)...)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(changed) != "" {
		stampDiff, err := git(root, "diff", "HEAD", "-G", gitStamp, "--name-only", "--", notes)
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(stampDiff) == "" {
			return fmt.Sprintf("%s: code changed in your working copy (%s), but the Stamp line in NOTES.md did not", dir, first(changed)), nil
		}
		return "", nil
	}

	// Committed work: every commit that changed the code must be followed,
	// in the history, by a commit that changed the stamp line.
	stamps, err := git(root, "log", "--format=%H", "-G", gitStamp, "--", notes)
	if err != nil {
		return "", err
	}
	args := []string{"log", "--format=%h %s", "HEAD"}
	for _, h := range strings.Fields(stamps) {
		args = append(args, "^"+h)
	}
	late, err := git(root, append(args, code...)...)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(late) != "" {
		return fmt.Sprintf("%s: code changed after its NOTES.md was last stamped, in %s", dir, first(late)), nil
	}
	return "", nil
}

func first(lines string) string {
	sc := bufio.NewScanner(strings.NewReader(lines))
	n, top := 0, ""
	for sc.Scan() {
		if n == 0 {
			top = sc.Text()
		}
		n++
	}
	if n > 1 {
		return fmt.Sprintf("%s and %d more", top, n-1)
	}
	return top
}

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), strings.TrimSpace(string(ee.Stderr)))
		}
		return "", err
	}
	return string(out), nil
}
