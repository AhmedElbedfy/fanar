package server

import (
	"strings"
	"testing"
)

// Backups hold whole configurations, so only admins reach any of it.
func TestBackupIsAdminOnly(t *testing.T) {
	o := newOffice(t)
	ad := o.admin()
	ad.want(200, "POST", "/api/users", `{"name":"junior","role":"operator","password":"`+userPW+`"}`)
	op := o.browser()
	op.want(200, "POST", "/api/login", `{"name":"junior","password":"`+userPW+`"}`)

	for _, c := range [][3]string{
		{"GET", "/api/backup", ""}, {"GET", "/api/backup/versions?id=fw", ""}, {"GET", "/api/backup/text?id=fw&t=1", ""},
		{"GET", "/api/backup/diff?id=fw&a=1&b=2", ""}, {"GET", "/api/backup/raw?id=fw&t=1", ""},
		{"PUT", "/api/backup/login", `{"name":"x","user":"fanar","newKey":true}`}, {"PUT", "/api/backup/device", `{"id":"fw","on":false,"kind":"fortigate"}`},
		{"POST", "/api/backup/run", `{"id":"fw"}`}, {"POST", "/api/backup/trust", `{"id":"fw"}`}, {"POST", "/api/backup/forget", `{"id":"fw"}`},
	} {
		op.want(403, c[0], c[1], c[2])
	}

	w := ad.want(200, "PUT", "/api/backup/login", `{"name":"Branch firewalls","user":"fanar-backup","newKey":true}`)
	if !strings.Contains(w.Body.String(), "ssh-ed25519 ") || strings.Contains(w.Body.String(), "PRIVATE") {
		t.Fatalf("login view: %s", w.Body)
	}
	ad.want(400, "PUT", "/api/backup/login", `{"name":"x","user":"bad user;rm"}`)
	ad.want(400, "PUT", "/api/backup/device", `{"id":"fw","on":true,"login":"nope","kind":"fortigate"}`)
	ad.want(400, "PUT", "/api/backup/device", `{"id":"fw","on":false,"kind":"telnet"}`)
	ad.want(404, "GET", "/api/backup/raw?id=fw&t=1", "")
	ad.want(400, "GET", "/api/backup/versions?id=../../x", "")
}
