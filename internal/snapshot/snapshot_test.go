package snapshot

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fanar/internal/core"
)

const pass = "a long test passphrase"

// fakeSeal stands in for DPAPI: "dpapi:S:" + the value.
func fakeSeal(t *testing.T) {
	oldIs, oldOpen, oldSeal := isSealed, open, seal
	isSealed = func(s string) bool { return strings.HasPrefix(s, "dpapi:") }
	open = func(s string) (string, error) { return strings.TrimPrefix(s, "dpapi:S:"), nil }
	seal = func(s string) string { return "dpapi:S:" + s }
	t.Cleanup(func() { isSealed, open, seal = oldIs, oldOpen, oldSeal })
}

func write(t *testing.T, dir, name, text string) {
	p := filepath.Join(dir, filepath.FromSlash(name))
	os.MkdirAll(filepath.Dir(p), 0o700)
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func dataFolder(t *testing.T) string {
	dir := t.TempDir()
	cfg, _ := json.Marshal(core.DefaultConfig())
	write(t, dir, "fanar.json", string(cfg))
	write(t, dir, "alerts.json", `{"telegram":{"on":true,"token":"dpapi:S:TEST-not-a-real-token","chat":"-100"},"list":["x","dpapi:S:TEST-not-a-real-other"]}`)
	write(t, dir, "history.bin", "FANAR1\x00\x01binary")
	write(t, dir, "backups/fw1/1797600000.cfg", "encrypted bytes")
	write(t, dir, "audit.jsonl", `{"action":"login"}`+"\n")
	write(t, dir, "setup-code.txt", "SETUP-CODE-1234")
	write(t, dir, "server-info.json", `{"port":"8443"}`)
	write(t, dir, "fanar.log", "log line")
	return dir
}

func TestRoundTrip(t *testing.T) {
	fakeSeal(t)
	dir := dataFolder(t)
	var file bytes.Buffer
	man, err := Export(dir, pass, "1.10.0", &file)
	if err != nil {
		t.Fatal(err)
	}
	if man.Files != 5 || len(man.Opened) != 2 {
		t.Fatalf("manifest: %+v", man)
	}
	if bytes.Contains(file.Bytes(), []byte("telegram")) || bytes.Contains(file.Bytes(), []byte("FANAR1")) {
		t.Error("the file is not encrypted")
	}
	if _, err := Export(dir, "short", "1.10.0", &bytes.Buffer{}); err == nil {
		t.Error("a short passphrase was taken")
	}

	// Wrong passphrase, or one changed byte: refused.
	if _, err := Open(file.Bytes(), "the wrong passphrase!"); err == nil || !strings.Contains(err.Error(), "passphrase is wrong") {
		t.Errorf("wrong passphrase: %v", err)
	}
	bad := bytes.Clone(file.Bytes())
	bad[len(bad)-20] ^= 1
	if _, err := Open(bad, pass); err == nil {
		t.Error("a changed file opened")
	}
	b, err := Open(file.Bytes(), pass)
	if err != nil {
		t.Fatal(err)
	}
	if b.Has("setup-code.txt") || b.Has("server-info.json") || b.Has("fanar.log") || !b.Has("backups/fw1/1797600000.cfg") {
		t.Errorf("files: %v", b.Files())
	}
	// Inside the file the keys are opened; on restore they are sealed again.
	if !strings.Contains(string(b.files["alerts.json"]), "TEST-not-a-real-token") {
		t.Errorf("alerts in the backup: %s", b.files["alerts.json"])
	}

	// A new server: restore, then apply at the next start.
	to := t.TempDir()
	write(t, to, "fanar.json", `{"maps":[{"id":"old","name":"Old"}],"devices":[],"links":[],"zones":[]}`)
	write(t, to, "audit.jsonl", `{"action":"export"}`+"\n")
	if err := b.Stage(to); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(to, "fanar.json")); !strings.Contains(string(got), `"Old"`) {
		t.Error("staging changed the data folder")
	}
	kept, err := Apply(to)
	if err != nil || !strings.HasPrefix(kept, "before-restore-") {
		t.Fatalf("apply: %q %v", kept, err)
	}
	al, _ := os.ReadFile(filepath.Join(to, "alerts.json"))
	if !strings.Contains(string(al), "dpapi:S:TEST-not-a-real-token") || !strings.Contains(string(al), "dpapi:S:TEST-not-a-real-other") {
		t.Errorf("keys not sealed again: %s", al)
	}
	if old, _ := os.ReadFile(filepath.Join(to, kept, "fanar.json")); !strings.Contains(string(old), `"Old"`) {
		t.Error("the data before the restore was not kept")
	}
	if a, _ := os.ReadFile(filepath.Join(to, "audit.jsonl")); !strings.Contains(string(a), "export") {
		t.Error("the audit log did not carry on")
	}
	if _, err := os.Stat(filepath.Join(to, "audit-from-backup.jsonl")); err != nil {
		t.Error("the backup's audit log was not kept")
	}
	if _, err := os.Stat(filepath.Join(to, Pending)); !os.IsNotExist(err) {
		t.Error("the staged files were left behind")
	}
	if k, _ := Apply(to); k != "" {
		t.Error("applied twice")
	}
}

// A file whose names leave the data folder, or whose map is broken, is refused.
func TestRefusesBadContents(t *testing.T) {
	make := func(files map[string]string) []byte {
		var zb bytes.Buffer
		zw := zip.NewWriter(&zb)
		for n, c := range files {
			f, _ := zw.Create(n)
			f.Write([]byte(c))
		}
		zw.Close()
		var out bytes.Buffer
		encrypt(pass, zb.Bytes(), &out)
		return out.Bytes()
	}
	man := `{"app":"1.10.0","made":1}`
	cfg, _ := json.Marshal(core.DefaultConfig())
	for name, files := range map[string]map[string]string{
		"path out":   {"manifest.json": man, "fanar.json": string(cfg), "../evil.txt": "x"},
		"absolute":   {"manifest.json": man, "fanar.json": string(cfg), "/etc/x": "x"},
		"broken map": {"manifest.json": man, "fanar.json": `{"maps":[{"id":"bad id!"}]}`},
		"no list":    {"fanar.json": string(cfg)},
		"bad json":   {"manifest.json": man, "fanar.json": string(cfg), "alerts.json": "{"},
	} {
		if _, err := Open(make(files), pass); err == nil {
			t.Errorf("%s: opened", name)
		}
	}
	if _, err := Open([]byte("not a backup at all, just text"), pass); err == nil {
		t.Error("text opened")
	}
}

func TestUnfinishedStageIsDropped(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "fanar.json", "{}")
	write(t, dir, Pending+"/fanar.json", "half")
	if k, err := Apply(dir); k != "" || err != nil {
		t.Fatalf("%q %v", k, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "fanar.json")); string(b) != "{}" {
		t.Error("an unfinished restore was applied")
	}
}
