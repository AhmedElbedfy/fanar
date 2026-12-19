package server

import (
	"strings"
	"testing"
)

func TestScanPatterns(t *testing.T) {
	o := newOffice(t)
	ad := o.admin()
	ad.want(200, "POST", "/api/users", `{"name":"op1","role":"operator","password":"`+userPW+`"}`)
	op := o.browser()
	op.want(200, "POST", "/api/login", `{"name":"op1","password":"`+userPW+`"}`)
	op.want(403, "POST", "/api/scan/preview", `{"net":"192.168.x.200-210"}`)
	op.want(403, "POST", "/api/scan", `{"net":"127.0.0.1"}`)

	w := ad.want(200, "POST", "/api/scan/preview", `{"net":"192.168.x.200-210"}`)
	for _, want := range []string{`"count":2816`, `"subnets":256`, `"confirm":true`, `"first":"192.168.0.200"`, `"last":"192.168.255.210"`} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("preview lacks %s: %s", want, w.Body)
		}
	}
	ad.want(400, "POST", "/api/scan/preview", `{"net":"10.x.x.x"}`)
	// A large pattern needs confirm; without it nothing is sent.
	w = ad.want(409, "POST", "/api/scan", `{"net":"192.168.x.200-210"}`)
	if !strings.Contains(w.Body.String(), `"needConfirm":true`) {
		t.Fatalf("%s", w.Body)
	}
	if v := ad.want(200, "GET", "/api/scan", "").Body.String(); strings.Contains(v, `"busy":true`) {
		t.Fatal("a scan started without confirm")
	}
	ad.want(200, "POST", "/api/scan", `{"net":"127.0.0.1"}`)
	if a := auditText(t, o); !strings.Contains(a, `"action":"scan","ok":true,"detail":"127.0.0.1:1addresses"`) {
		t.Errorf("the scan is not in the audit log:\n%s", a)
	}
}
