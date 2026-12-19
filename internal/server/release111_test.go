package server

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fanar/internal/ldap/ldaptest"
)

const (
	tBase   = "DC=corp,DC=example,DC=com"
	tSvc    = "CN=fanar-read,OU=Service,DC=corp,DC=example,DC=com"
	tSvcPW  = "TEST-not-a-real-bind-password"
	tAdmins = "CN=Fanar Admins,OU=Groups,DC=corp,DC=example,DC=com"
	tView   = "CN=Fanar Viewers,OU=Groups,DC=corp,DC=example,DC=com"
)

func auditText(t *testing.T, o *office) string {
	t.Helper()
	b, _ := os.ReadFile(filepath.Join(o.dir, "audit.jsonl"))
	return strings.ReplaceAll(string(b), " ", "")
}

func TestDirectorySignInEndToEnd(t *testing.T) {
	d, err := ldaptest.Start(false, tSvc, tSvcPW)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	d.Add(ldaptest.Person{DN: "CN=Alice,OU=Staff," + tBase, Name: "alice", Password: "TEST-not-a-real-alice-pw", Groups: []string{tAdmins}})
	d.Add(ldaptest.Person{DN: "CN=Bob,OU=Staff," + tBase, Name: "bob", Password: "TEST-not-a-real-bob-pw", Groups: []string{tView}})

	o := newOffice(t)
	ad := o.admin()
	cfg := map[string]any{"on": true, "host": d.Host, "port": d.Port, "mode": "ldaps", "ca": d.CA, "baseDN": tBase, "bindDN": tSvc, "bindPassword": tSvcPW, "adminGroup": tAdmins, "viewerGroup": tView}
	body, _ := json.Marshal(cfg)
	op := o.browser()
	ad.want(200, "POST", "/api/users", `{"name":"op1","role":"operator","password":"`+userPW+`"}`)
	op.want(200, "POST", "/api/login", `{"name":"op1","password":"`+userPW+`"}`)
	op.want(403, "PUT", "/api/ldap", string(body))
	op.want(403, "POST", "/api/ldap/test", `{}`)

	w := ad.want(200, "PUT", "/api/ldap", string(body))
	if strings.Contains(w.Body.String(), tSvcPW) || !strings.Contains(w.Body.String(), `"passwordSet":true`) {
		t.Fatalf("the bind password came back to the window: %s", w.Body)
	}
	// Saving again with no password keeps the saved one.
	cfg["bindPassword"] = ""
	body, _ = json.Marshal(cfg)
	ad.want(200, "PUT", "/api/ldap", string(body))
	if w := ad.want(200, "POST", "/api/ldap/test", `{"name":"alice"}`); !strings.Contains(w.Body.String(), "alice is found and would sign in as admin") {
		t.Fatalf("test: %s", w.Body)
	}

	al := o.browser()
	w = al.want(200, "POST", "/api/login", `{"name":"CORP\\alice","password":"TEST-not-a-real-alice-pw"}`)
	if !strings.Contains(w.Body.String(), `"source":"ldap"`) || !strings.Contains(w.Body.String(), `"role":"admin"`) {
		t.Fatalf("alice: %s", w.Body)
	}
	al.want(200, "GET", "/api/users", "")
	bob := o.browser()
	bob.want(200, "POST", "/api/login", `{"name":"bob","password":"TEST-not-a-real-bob-pw"}`)
	bob.want(403, "PUT", "/api/ldap", string(body))

	var users struct {
		Users []struct{ ID, Name, Source string }
	}
	json.Unmarshal(ad.want(200, "GET", "/api/users", "").Body.Bytes(), &users)
	for _, u := range users.Users {
		if u.Source == "ldap" {
			ad.want(400, "PUT", "/api/users/"+u.ID, `{"role":"operator"}`)
			ad.want(400, "PUT", "/api/users/"+u.ID, `{"name":"renamed"}`)
		}
	}
	// Wrong directory passwords lock bob, like any account.
	x := o.browser()
	x.ip = "10.20.30.41:50000"
	for range 5 {
		x.want(401, "POST", "/api/login", `{"name":"bob","password":"wrong-password-xx"}`)
	}
	x.want(401, "POST", "/api/login", `{"name":"bob","password":"TEST-not-a-real-bob-pw"}`)
	a := auditText(t, o)
	for _, want := range []string{`"action":"login","ok":true,"detail":"withthedirectory,asadmin"`, `"action":"locked"`, "directory:wrongpasswordinthedirectory", `"action":"directory-change"`, `"action":"directory-test"`} {
		if !strings.Contains(a, want) {
			t.Errorf("audit lacks %s", want)
		}
	}
	if strings.Contains(a, "TEST-not-a-real") {
		t.Error("a password is in the audit log")
	}
	// The directory down: local accounts still sign in.
	d.Close()
	y := o.browser()
	y.ip = "10.20.30.42:50000"
	if w := y.do("POST", "/api/login", `{"name":"carol","password":"whatever-password"}`); w.Code != 503 {
		t.Fatalf("directory down: %d %s", w.Code, w.Body)
	}
	y.want(200, "POST", "/api/login", `{"name":"ahmed","password":"`+adminPW+`"}`)
}

func TestRenameAdminAndLocks(t *testing.T) {
	o := newOffice(t)
	ad := o.admin()
	var v struct {
		Users []struct{ ID, Name string }
	}
	json.Unmarshal(ad.want(200, "GET", "/api/users", "").Body.Bytes(), &v)
	me := v.Users[0].ID
	ad.want(200, "PUT", "/api/users/"+me, `{"name":"netadmin"}`)
	ad.want(200, "GET", "/api/state", "") // still signed in
	ad.want(400, "PUT", "/api/users/"+me, `{"disabled":true}`)
	ad.want(200, "POST", "/api/users", `{"name":"second","role":"admin","password":"`+userPW+`"}`)
	b := o.browser()
	b.want(200, "POST", "/api/login", `{"name":"second","password":"`+userPW+`"}`)
	b.want(200, "GET", "/api/users", "")
	a := auditText(t, o)
	if !strings.Contains(a, `"user":"ahmed","uid":"`+me+`"`) || !strings.Contains(a, "ahmed:renamedtonetadmin") {
		t.Errorf("the audit trail does not follow the id:\n%s", a)
	}

	// Lock rules can be changed, inside bounds.
	w := ad.want(200, "PUT", "/api/security", `{"lock":{"maxFails":3,"lockMinutes":5,"ipMaxFails":10}}`)
	if !strings.Contains(w.Body.String(), `"lock":{"maxFails":3,"lockMinutes":5,"ipMaxFails":10}`) {
		t.Fatalf("%s", w.Body)
	}
	// Ten wrong tries from one address, any names, block it.
	g := o.browser()
	g.ip = "10.20.30.43:50000"
	for i := range 10 {
		g.want(401, "POST", "/api/login", fmt.Sprintf(`{"name":"guess%d","password":"wrong-password-xx"}`, i%3))
	}
	g.want(429, "POST", "/api/login", `{"name":"second","password":"`+userPW+`"}`)
	if w := ad.want(200, "GET", "/api/users", ""); !strings.Contains(w.Body.String(), `"ip":"10.20.30.43"`) {
		t.Fatalf("blocks: %s", w.Body)
	}
	ad.want(200, "POST", "/api/security/unblock", `{}`)
	g.want(200, "POST", "/api/login", `{"name":"second","password":"`+userPW+`"}`)
	a = auditText(t, o)
	for _, want := range []string{`"action":"ip-blocked"`, `"action":"login-blocked"`, `"action":"unblock"`, `"action":"lock-policy"`} {
		if !strings.Contains(a, want) {
			t.Errorf("audit lacks %s", want)
		}
	}

	// Wrong backup passphrases lock restore for that admin.
	const pass = "TEST-not-a-real-passphrase"
	file := base64.StdEncoding.EncodeToString(ad.want(200, "POST", "/api/snapshot/export", `{"passphrase":"`+pass+`"}`).Body.Bytes())
	for range 3 {
		ad.want(400, "POST", "/api/snapshot/restore", `{"passphrase":"TEST-not-a-real-wrong-one","data":"`+file+`"}`)
	}
	if w := ad.want(400, "POST", "/api/snapshot/restore", `{"passphrase":"`+pass+`","data":"`+file+`"}`); !strings.Contains(w.Body.String(), "Too many wrong passphrases") {
		t.Fatalf("restore after 3 wrong passphrases: %s", w.Body)
	}
	b.want(200, "POST", "/api/snapshot/restore", `{"passphrase":"`+pass+`","data":"`+file+`"}`) // another admin is not locked
	if a := auditText(t, o); !strings.Contains(a, "restorerefusedfor5minutesafter3wrongpassphrases") {
		t.Error("the restore lock is not in the audit log")
	}
}
