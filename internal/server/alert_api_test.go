package server

import (
	"strings"
	"testing"
)

func TestAckForwardAndReportRoles(t *testing.T) {
	o := newOffice(t)
	ad := o.admin()
	ad.want(200, "POST", "/api/users", `{"name":"junior","role":"viewer","password":"`+userPW+`"}`)
	ju := o.browser()
	ju.want(200, "POST", "/api/login", `{"name":"junior","password":"`+userPW+`"}`)

	ju.want(403, "POST", "/api/ack", `{"ids":["fw"]}`)
	ad.want(400, "POST", "/api/ack", `{"ids":[]}`)
	if w := ad.want(200, "POST", "/api/ack", `{"ids":["fw"]}`); !strings.Contains(w.Body.String(), `"acked":0`) {
		t.Errorf("ack of a device that is not down: %s", w.Body)
	}

	// The Wazuh link is for admins only.
	ju.want(403, "GET", "/api/forward", "")
	ju.want(403, "PUT", "/api/forward", `{"on":false,"host":"192.0.2.9"}`)
	ad.want(400, "PUT", "/api/forward", `{"on":true}`)
	if w := ad.want(200, "PUT", "/api/forward", `{"on":true,"host":"192.0.2.9","events":true,"audit":true}`); !strings.Contains(w.Body.String(), `"port":514`) {
		t.Errorf("forward: %s", w.Body)
	}

	// Anyone signed in can read the report; only admins send it.
	if w := ju.want(200, "GET", "/api/report?days=3", ""); !strings.Contains(w.Body.String(), `"days":3`) {
		t.Errorf("report: %s", w.Body)
	}
	w := ju.want(200, "GET", "/api/report.pdf", "")
	if w.Header().Get("Content-Type") != "application/pdf" || !strings.HasPrefix(w.Body.String(), "%PDF-1.4") || !strings.Contains(w.Header().Get("Content-Disposition"), "fanar-uptime-") {
		t.Errorf("pdf: %v", w.Header())
	}
	ju.want(403, "POST", "/api/report/send", `{}`)
	if w := ad.want(400, "POST", "/api/report/send", `{}`); !strings.Contains(w.Body.String(), "Turn on") {
		t.Errorf("send with nothing on: %s", w.Body)
	}
}
