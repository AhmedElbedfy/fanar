package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"fanar/internal/https"
)

// The hosts list in server.json: listed names and the server's own names
// pass, others get a "wrong host" page that says what Fanar got.
func TestWrongHostNamesTheHost(t *testing.T) {
	c := https.Default()
	c.Hosts = https.List{"fanar.corp.example"}
	s := &Server{mode: Remote, net: c, host: ":8443"}
	h := s.guard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	try := func(host string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "https://"+host+"/", nil)
		r.Host, r.RemoteAddr = host, "10.0.0.5:50000"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	for _, host := range []string{"fanar.corp.example:8443", "localhost:8443", "127.0.0.1:8443"} {
		if w := try(host); w.Code != 200 {
			t.Errorf("%s: %d %s", host, w.Code, w.Body)
		}
	}
	w := try("evil.example:8443")
	if w.Code != 403 || !strings.Contains(w.Body.String(), `"evil.example:8443"`) || !strings.Contains(w.Body.String(), "hosts in server.json") {
		t.Errorf("evil.example: %d %s", w.Code, w.Body)
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Errorf("the page should be plain text, not %q", ct)
	}
}
