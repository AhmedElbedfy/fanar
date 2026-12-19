package server

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestIncidentNotes(t *testing.T) {
	o := newOffice(t)
	ad := o.admin()
	ad.want(200, "POST", "/api/users", `{"name":"viewer1","role":"viewer","password":"`+userPW+`"}`)
	ad.want(200, "POST", "/api/users", `{"name":"op1","role":"operator","password":"`+userPW+`"}`)
	ad.want(200, "POST", "/api/users", `{"name":"op2","role":"operator","password":"`+userPW+`"}`)
	login := func(n string) *browser {
		b := o.browser()
		b.want(200, "POST", "/api/login", `{"name":"`+n+`","password":"`+userPW+`"}`)
		return b
	}
	vi, op1, op2 := login("viewer1"), login("op1"), login("op2")
	start := strconv.FormatInt(time.Now().Add(-time.Hour).Unix(), 10)
	note := `{"dev":"fw","start":` + start + `,"text":"Power cut at the mall","cause":"power"}`
	vi.want(403, "POST", "/api/incidents", note)
	w := op1.want(200, "POST", "/api/incidents", note)
	if !strings.Contains(w.Body.String(), `"by":"op1"`) {
		t.Fatalf("note: %s", w.Body)
	}
	id := w.Body.String()[strings.Index(w.Body.String(), `"id":"`)+6:]
	id = id[:strings.Index(id, `"`)]
	if w := vi.want(200, "GET", "/api/incidents?dev=fw", ""); !strings.Contains(w.Body.String(), "Power cut") {
		t.Errorf("viewer read: %s", w.Body)
	}
	rm := `{"dev":"fw","start":` + start + `,"id":"` + id + `"}`
	op2.want(400, "POST", "/api/incidents/remove", rm) // not theirs
	ad.want(200, "POST", "/api/incidents/remove", rm)
	op1.want(400, "POST", "/api/incidents", `{"dev":"fw","start":`+start+`,"text":""}`)
	if b, _ := os.ReadFile(filepath.Join(o.dir, "audit.jsonl")); !strings.Contains(string(b), "POST /api/incidents as operator") {
		t.Error("notes are not in the audit log")
	}
}
