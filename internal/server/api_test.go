package server

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"fanar/internal/alerts"
	"fanar/internal/monitor"
	"fanar/internal/snmp"
)

const testHost = "127.0.0.1:7171"

// Made-up keys. They have the right shape and work nowhere.
const (
	apiToken   = "123456789:TEST-not-a-real-token-xxxxxxxxxxxxx"
	apiHook    = "https://discord.com/api/webhooks/1234567/TEST-not-a-real-webhook-xxxxxxxxxxxx"
	apiHookKey = "TEST-not-a-real-webhook-xxxxxxxxxxxx"
)

func TestSnmpAPI(t *testing.T) {
	dir := t.TempDir()
	p := snmp.NewPoller(filepath.Join(dir, "snmp.json"), filepath.Join(dir, "snmp-history.bin"))
	t.Cleanup(snmp.UseAgents(map[string]*snmp.FakeAgent{"192.0.2.1": snmp.Fortigate()}))
	s := NewServer(Options{Host: testHost, Alerts: alerts.NewNotifier(filepath.Join(dir, "alerts.json")), Engine: monitor.NewEngine(nil), SNMP: p})
	h := s.Handler()
	do := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Host = testHost
		r.RemoteAddr = "127.0.0.1:5555"
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	w := do("PUT", "/api/snmp", `{"name":"Branches","version":"2c","community":"`+snmp.FakeCommunity+`"}`)
	if w.Code != 200 {
		t.Fatalf("PUT: %d %s", w.Code, w.Body)
	}
	var got struct{ ID string }
	json.Unmarshal(w.Body.Bytes(), &got)
	for _, path := range []string{"/api/snmp", "/api/state"} {
		if w := do("GET", path, ""); strings.Contains(w.Body.String(), snmp.FakeCommunity) || !strings.Contains(w.Body.String(), got.ID) {
			t.Errorf("%s: %s", path, w.Body)
		}
	}
	if w := do("PUT", "/api/snmp", `{"version":"2c","community":"two words"}`); w.Code != 400 {
		t.Errorf("bad community: %d", w.Code)
	}
	w = do("POST", "/api/snmp/test", `{"profile":"`+got.ID+`","addr":"192.0.2.1"}`)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "FGT-Branch-12") || strings.Contains(w.Body.String(), snmp.FakeCommunity) {
		t.Errorf("test: %d %s", w.Code, w.Body)
	}
	if w := do("POST", "/api/snmp/test", `{"profile":"`+got.ID+`","addr":"192.0.2.77"}`); w.Code != 502 || !strings.Contains(w.Body.String(), "No SNMP answer") {
		t.Errorf("test with no answer: %d %s", w.Code, w.Body)
	}
	if w := do("GET", "/api/snmp/dev?id=nope", ""); w.Code != 404 {
		t.Errorf("unknown device: %d", w.Code)
	}
}

func TestAlertAPIHidesKeys(t *testing.T) {
	n := alerts.NewNotifier(filepath.Join(t.TempDir(), "alerts.json"))
	s := NewServer(Options{Host: testHost, Alerts: n, Engine: monitor.NewEngine(nil)})
	h := s.Handler()
	do := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Host = testHost
		r.RemoteAddr = "127.0.0.1:5555"
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	w := do("PUT", "/api/alerts", `{"telegram":{"on":true,"token":"`+apiToken+`","chat":"5"},"discord":{"on":true,"webhook":"`+apiHook+`"}}`)
	if w.Code != 200 {
		t.Fatalf("PUT: %d %s", w.Code, w.Body)
	}
	for _, path := range []string{"/api/alerts"} {
		w := do("GET", path, "")
		if strings.Contains(w.Body.String(), apiToken) || strings.Contains(w.Body.String(), apiHookKey) {
			t.Errorf("%s shows a key: %s", path, w.Body)
		}
	}
	if w := do("PUT", "/api/alerts", `{"telegram":{"on":true,"token":"nope","chat":"5"}}`); w.Code != 400 || !strings.Contains(w.Body.String(), "bot token") {
		t.Errorf("bad token: %d %s", w.Code, w.Body)
	}
	// A plain form post from another site is refused before it reaches the keys.
	r := httptest.NewRequest("PUT", "/api/alerts", strings.NewReader("telegram=x"))
	r.Host = testHost
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code == 200 {
		t.Error("form post accepted")
	}
}
