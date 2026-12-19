package server

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fanar/internal/core"
)

// The status page answers without signing in only when an admin turned it
// on, and shows no addresses.
func TestStatusPage(t *testing.T) {
	o := newOffice(t)
	stranger := o.browser()
	stranger.want(404, "GET", "/api/status", "")
	ad := o.admin()
	var st struct {
		Config core.Config `json:"config"`
	}
	json.Unmarshal(ad.want(200, "GET", "/api/state", "").Body.Bytes(), &st)
	c := st.Config
	c.Devices = []core.Device{{ID: "fw", Name: "Branch 7 FW", Type: "firewall", Addr: "192.0.2.77", Ping: true, TCP: []int{}, Pos: map[string][2]float64{"main": {0, 0}}}}
	c.Settings.StatusOn, c.Settings.StatusNames, c.Settings.StatusTitle = true, true, "Branches"
	b, _ := json.Marshal(c)
	ad.want(200, "PUT", "/api/config", string(b))
	w := stranger.want(200, "GET", "/api/status", "")
	body := w.Body.String()
	if !strings.Contains(body, `"title":"Branches"`) || !strings.Contains(body, "Branch 7 FW") || strings.Contains(body, "192.0.2.77") {
		t.Errorf("status: %s", body)
	}
	stranger.want(200, "GET", "/status.html", "")
}

// Backup and restore of Fanar: admins only, a wrong passphrase changes
// nothing, a good restore waits for the next start, and both are audited.
func TestFanarBackupRestore(t *testing.T) {
	o := newOffice(t)
	ad := o.admin()
	ad.want(200, "POST", "/api/users", `{"name":"op1","role":"operator","password":"`+userPW+`"}`)
	op := o.browser()
	op.want(200, "POST", "/api/login", `{"name":"op1","password":"`+userPW+`"}`)
	const pass = "TEST-not-a-real-passphrase"
	op.want(403, "POST", "/api/snapshot/export", `{"passphrase":"`+pass+`"}`)
	ad.want(400, "POST", "/api/snapshot/export", `{"passphrase":"short"}`)
	w := ad.want(200, "POST", "/api/snapshot/export", `{"passphrase":"`+pass+`"}`)
	if !strings.HasPrefix(w.Body.String(), "FANARBK1") || !strings.Contains(w.Header().Get("Content-Disposition"), ".fanarbak") {
		t.Fatalf("export: %q", w.Header())
	}
	file := base64.StdEncoding.EncodeToString(w.Body.Bytes())
	op.want(403, "POST", "/api/snapshot/restore", `{"passphrase":"`+pass+`","data":"`+file+`"}`)
	ad.want(400, "POST", "/api/snapshot/restore", `{"passphrase":"TEST-not-a-real-wrong-one","data":"`+file+`"}`)
	if _, err := os.Stat(filepath.Join(o.dir, "restore-pending")); !os.IsNotExist(err) {
		t.Fatal("a wrong passphrase staged a restore")
	}
	r := ad.want(200, "POST", "/api/snapshot/restore", `{"passphrase":"`+pass+`","data":"`+file+`"}`)
	if !strings.Contains(r.Body.String(), `"restart":false`) {
		t.Errorf("restore: %s", r.Body)
	}
	if _, err := os.Stat(filepath.Join(o.dir, "restore-pending", ".ready")); err != nil {
		t.Error("the restore was not staged")
	}
	a, _ := os.ReadFile(filepath.Join(o.dir, "audit.jsonl"))
	for _, want := range []string{`"action":"fanar-export","ok":true`, `"action":"fanar-restore","ok":true`} {
		if !strings.Contains(strings.ReplaceAll(string(a), " ", ""), want) {
			t.Errorf("audit lacks %s:\n%s", want, a)
		}
	}
	if strings.Contains(string(a), pass) {
		t.Error("the passphrase is in the audit log")
	}
}
