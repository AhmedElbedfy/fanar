package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// repo makes a throwaway git repository with one feature folder.
func repo(t *testing.T) (string, func(args ...string), func(path, text string)) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	root := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(path, text string) {
		t.Helper()
		p := filepath.Join(root, path)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "-q", "-b", "main")
	write("internal/alerts/notify.go", "package alerts\n")
	write("internal/alerts/NOTES.md", "# Alerts\n\nStamp: 1.0.0\n")
	run("add", "-A")
	run("commit", "-qm", "first")
	return root, run, write
}

func problems(t *testing.T, root string) []string {
	t.Helper()
	p, err := check(root)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestFreshNotesPass(t *testing.T) {
	root, _, _ := repo(t)
	if p := problems(t, root); len(p) != 0 {
		t.Errorf("want none, got %v", p)
	}
}

func TestCodeAfterStampFails(t *testing.T) {
	root, run, write := repo(t)
	write("internal/alerts/notify.go", "package alerts\n\nfunc X() {}\n")
	run("commit", "-qam", "change code")
	p := problems(t, root)
	if len(p) != 1 || !strings.Contains(p[0], "internal/alerts") || !strings.Contains(p[0], "change code") {
		t.Fatalf("got %v", p)
	}
	// Editing the notes without touching the stamp is not enough.
	write("internal/alerts/NOTES.md", "# Alerts\n\nMore words.\n\nStamp: 1.0.0\n")
	run("commit", "-qam", "words")
	if len(problems(t, root)) != 1 {
		t.Error("notes edit without a new stamp passed")
	}
	write("internal/alerts/NOTES.md", "# Alerts\n\nMore words.\n\nStamp: 1.1.0\n")
	run("commit", "-qam", "stamp")
	if p := problems(t, root); len(p) != 0 {
		t.Errorf("after the stamp: %v", p)
	}
}

func TestStampInTheSameCommitPasses(t *testing.T) {
	root, run, write := repo(t)
	write("internal/alerts/notify.go", "package alerts\n\nfunc X() {}\n")
	write("internal/alerts/NOTES.md", "# Alerts\n\nStamp: 1.1.0\n")
	run("commit", "-qam", "both")
	if p := problems(t, root); len(p) != 0 {
		t.Errorf("got %v", p)
	}
}

func TestTestsAloneNeedNoStamp(t *testing.T) {
	root, run, write := repo(t)
	write("internal/alerts/notify_test.go", "package alerts\n")
	run("add", "-A")
	run("commit", "-qm", "test")
	if p := problems(t, root); len(p) != 0 {
		t.Errorf("got %v", p)
	}
}

func TestWorkingCopy(t *testing.T) {
	root, _, write := repo(t)
	write("internal/alerts/notify.go", "package alerts\n\nfunc Y() {}\n")
	if len(problems(t, root)) != 1 {
		t.Error("uncommitted code without a stamp passed")
	}
	write("internal/alerts/NOTES.md", "# Alerts\n\nStamp: 1.1.0\n")
	if p := problems(t, root); len(p) != 0 {
		t.Errorf("with the stamp edited: %v", p)
	}
}

func TestMissingNotesAndStamp(t *testing.T) {
	root, run, write := repo(t)
	write("internal/snmp/snmp.go", "package snmp\n")
	write("internal/maps/NOTES.md", "# Maps\n") // no Go files: not a feature yet
	write("internal/checks/checks.go", "package checks\n")
	write("internal/checks/NOTES.md", "# Checks, no stamp\n")
	run("add", "-A")
	run("commit", "-qm", "two more")
	p := strings.Join(problems(t, root), "\n")
	if !strings.Contains(p, "internal/snmp: has no NOTES.md") || !strings.Contains(p, "internal/checks/NOTES.md: has no") || strings.Contains(p, "maps") {
		t.Errorf("got %s", p)
	}
}

// A second change within one version moves the stamp with a date.
func TestDatedStampWithinAVersion(t *testing.T) {
	root, run, write := repo(t)
	write("internal/alerts/notify.go", "package alerts\n\nfunc Z() {}\n")
	write("internal/alerts/NOTES.md", "# Alerts\n\nStamp: 1.0.0 (2026-12-19)\n")
	run("commit", "-qam", "same version, dated stamp")
	if p := problems(t, root); len(p) != 0 {
		t.Errorf("got %v", p)
	}
	write("internal/alerts/NOTES.md", "# Alerts\n\nStamp: 1.0.0 (19 Dec)\n")
	run("commit", "-qam", "bad date")
	if p := problems(t, root); len(p) != 1 || !strings.Contains(p[0], "has no") {
		t.Errorf("a stamp with a bad date passed: %v", p)
	}
}
