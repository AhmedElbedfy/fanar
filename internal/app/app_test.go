package app

import (
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// listen must bind to this PC only, and must spot a Fanar already running.
func TestListenIsLocalOnly(t *testing.T) {
	ln, host, running := listen(18470)
	if ln == nil || running {
		t.Skip("no free port here")
	}
	defer ln.Close()
	if !strings.HasPrefix(host, "127.0.0.1:") || !strings.HasPrefix(ln.Addr().String(), "127.0.0.1:") {
		t.Errorf("listens on %s (%s), want 127.0.0.1 only", ln.Addr(), host)
	}
}

func TestListenFindsRunningFanar(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	defer ln.Close()
	go http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"app":"fanar","version":"0"}`))
	}))
	port := ln.Addr().(*net.TCPAddr).Port
	got, host, running := listen(port)
	if got != nil {
		got.Close()
	}
	if !running || host != ln.Addr().String() {
		t.Errorf("running=%v host=%s, want the Fanar on %s", running, host, ln.Addr())
	}
}

func TestOpenDataUsesTheFolderGiven(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	s, got, err := openData(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if got != dir || s.Path("fanar.json") != filepath.Join(dir, "fanar.json") {
		t.Errorf("got %s", got)
	}
}

func TestSetupCodeShape(t *testing.T) {
	a, b := setupCode(), setupCode()
	if len(a) != 14 || a[4] != '-' || a[9] != '-' || a == b || strings.ToUpper(a) != a {
		t.Errorf("codes %q %q", a, b)
	}
}

func TestPlacesBesideTheProgram(t *testing.T) {
	root := t.TempDir()
	pf := filepath.Join(root, "Program Files")
	exe := filepath.Join(root, "Tools", "Fanar", "fanar.exe")
	p := placesFor(exe, filepath.Join(root, "Local"), []string{pf, ""})
	if p.beside != filepath.Join(root, "Tools", "Fanar", "data") || p.old != "" || p.user != filepath.Join(root, "Local", "Fanar") {
		t.Errorf("got %+v", p)
	}
}

func TestPlacesUnderProgramFiles(t *testing.T) {
	root := t.TempDir()
	pf := filepath.Join(root, "Program Files")
	exe := filepath.Join(strings.ToUpper(pf), "Fanar", "fanar.exe") // case doesn't matter
	p := placesFor(exe, filepath.Join(root, "Local"), []string{"", pf})
	if p.beside != "" || p.user != filepath.Join(root, "Local", "Fanar") || p.old != filepath.Join(root, "Local", "Programs", "Fanar", "data") {
		t.Errorf("got %+v", p)
	}
	// A folder whose name only starts the same is not inside it.
	if under(filepath.Join(root, "Program Files Extra", "fanar.exe"), []string{pf}) {
		t.Error("Program Files Extra is not Program Files")
	}
}

func TestCopyOnceKeepsTheOldMap(t *testing.T) {
	root := t.TempDir()
	old := filepath.Join(root, "old")
	dst := filepath.Join(root, "new")
	if err := os.MkdirAll(filepath.Join(old, "backup"), 0o700); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(old, "fanar.json"), []byte(`{"name":"map"}`), 0o600)
	os.WriteFile(filepath.Join(old, "backup", "fanar-2026-12-24.json"), []byte("b"), 0o600)
	copied, err := copyOnce(old, dst)
	if err != nil || !copied {
		t.Fatalf("copied=%v err=%v", copied, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "backup", "fanar-2026-12-24.json")); string(b) != "b" {
		t.Error("backup not copied")
	}
	if !hasMap(old) {
		t.Error("the old folder must stay as it was")
	}
	if _, err := os.Stat(dst + ".copying"); err == nil {
		t.Error("temporary folder left behind")
	}
	// Second start: the new folder has its map, so nothing is copied again.
	os.WriteFile(filepath.Join(dst, "fanar.json"), []byte(`{"name":"newer"}`), 0o600)
	if copied, err := copyOnce(old, dst); copied || err != nil {
		t.Errorf("copied again: %v %v", copied, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "fanar.json")); string(b) != `{"name":"newer"}` {
		t.Error("the newer map was overwritten")
	}
}

func TestCopyOnceLeavesAFolderWithOtherFiles(t *testing.T) {
	root := t.TempDir()
	old, dst := filepath.Join(root, "old"), filepath.Join(root, "new")
	os.MkdirAll(old, 0o700)
	os.MkdirAll(dst, 0o700)
	os.WriteFile(filepath.Join(old, "fanar.json"), []byte("{}"), 0o600)
	os.WriteFile(filepath.Join(dst, "notes.txt"), []byte("mine"), 0o600)
	if copied, err := copyOnce(old, dst); copied || err != nil {
		t.Errorf("copied=%v err=%v", copied, err)
	}
	if hasMap(dst) {
		t.Error("copied over a folder that holds other files")
	}
}
