package app

import (
	"crypto/tls"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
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

func TestSetupInfo(t *testing.T) {
	dir := t.TempDir()
	if _, err := setupInfo(dir, 0); err == nil || !strings.Contains(err.Error(), "hasn't started") {
		t.Errorf("no server-info.json: %v", err)
	}
	os.WriteFile(filepath.Join(dir, infoFile), []byte(`{"version":"1.16.0","port":"9443","fingerprint":"AB:CD","started":1798200000}`), 0o600)
	os.WriteFile(filepath.Join(dir, "setup-code.txt"), []byte("Fanar has no accounts yet...\n\n    ABCD-EFGH-2345\n\nThis file is deleted"), 0o600)
	text, err := setupInfo(dir, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"ABCD-EFGH-2345", "AB:CD", "https://localhost:9443/", "1.16.0"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in:\n%s", want, text)
		}
	}
	if host, _ := os.Hostname(); host != "" && !strings.Contains(text, "https://"+host+":9443/") {
		t.Errorf("the server's name is missing:\n%s", text)
	}
	os.WriteFile(filepath.Join(dir, "users.json"), []byte(`{"users":[{"id":"a","name":"admin","role":"admin"}]}`), 0o600)
	if text, _ := setupInfo(dir, 0); strings.Contains(text, "ABCD-EFGH-2345") || !strings.Contains(text, "admin account exists") {
		t.Errorf("with an account there is no code:\n%s", text)
	}
}

// The MSI starts the service with -port SERVERPORT: that port wins over
// addr in server.json, and server-info.json says which port and certificate
// are in use, for "fanar setup-info".
func TestServePortAndInfo(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "server.json"), []byte(`{"addr":"127.0.0.1:8443","hosts":"fanar.corp.example","nope":1}`), 0o600)
	stop := make(chan struct{})
	done := make(chan error, 1)
	go func() { done <- serve(dir, port, stop) }()
	defer func() { close(stop); <-done }()
	var info serverInfo
	for i := 0; i < 100; i++ {
		if b, err := os.ReadFile(filepath.Join(dir, infoFile)); err == nil && json.Unmarshal(b, &info) == nil {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("serve stopped: %v", err)
		case <-time.After(100 * time.Millisecond):
		}
	}
	if info.Port != strconv.Itoa(port) || len(info.Fingerprint) != 95 {
		t.Fatalf("server-info.json: %+v", info)
	}
	c := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	r, err := c.Get("https://localhost:" + info.Port + "/api/ping")
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != 200 {
		t.Errorf("localhost with a hosts list: %d", r.StatusCode)
	}
	// fanar health: the port answers with the certificate Fanar started
	// with, and not with any other.
	if err := health(dir, 5*time.Second); err != nil {
		t.Errorf("health: %v", err)
	}
	other := t.TempDir()
	b, _ := json.Marshal(serverInfo{Port: info.Port, Fingerprint: strings.Repeat("AB:", 31) + "AB"})
	os.WriteFile(filepath.Join(other, infoFile), b, 0o600)
	if err := health(other, 5*time.Second); err == nil || !strings.Contains(err.Error(), "not the one") {
		t.Errorf("health with another fingerprint: %v", err)
	}
	if err := health(t.TempDir(), time.Second); err == nil {
		t.Error("health without server-info.json passed")
	}
	log, _ := os.ReadFile(filepath.Join(dir, "fanar.log"))
	for _, want := range []string{"instead of 8443", `the key "nope"`} {
		if !strings.Contains(string(log), want) {
			t.Errorf("no %q in fanar.log:\n%s", want, log)
		}
	}
}

// In the Docker image the container's own addresses mean nothing to a
// browser, so setup-info names the Docker host and docker exec instead.
func TestSetupInfoContainer(t *testing.T) {
	t.Setenv("FANAR_CONTAINER", "docker")
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, infoFile), []byte(`{"version":"1.17.0","port":"8443","fingerprint":"AB:CD","started":1798200000}`), 0o600)
	os.WriteFile(filepath.Join(dir, "users.json"), []byte(`{"users":[{"id":"a","name":"admin","role":"admin"}]}`), 0o600)
	text, err := setupInfo(dir, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"https://DOCKER-HOST:PORT/", "container's port 8443", "docker exec fanar fanar user reset NAME", "AB:CD"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in:\n%s", want, text)
		}
	}
	if strings.Contains(text, "https://localhost:") {
		t.Errorf("localhost is the container's own:\n%s", text)
	}
	if _, err := setupInfo(t.TempDir(), 0); err == nil || !strings.Contains(err.Error(), "docker logs") {
		t.Errorf("not started: %v", err)
	}
}

// A data folder others may open is closed to 0700 at start.
func TestCloseDataFolder(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows uses the folder's ACL")
	}
	dir := t.TempDir()
	os.Chmod(dir, 0o755)
	if note := closeDataFolder(dir); !strings.Contains(note, "0755") {
		t.Errorf("note %q", note)
	}
	if fi, _ := os.Stat(dir); fi.Mode().Perm() != 0o700 {
		t.Errorf("mode %o", fi.Mode().Perm())
	}
	if note := closeDataFolder(dir); note != "" {
		t.Errorf("second time: %q", note)
	}
}
