package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// Made-up keys. They have the right shape and work nowhere.
const (
	fakeToken = "123456789:TEST-not-a-real-token-xxxxxxxxxxxxx"
	fakeHook  = "https://discord.com/api/webhooks/1234567/TEST-not-a-real-webhook-xxxxxxxxxxxx"
	hookKey   = "TEST-not-a-real-webhook-xxxxxxxxxxxx"
)

type tgChange = struct {
	On     bool   `json:"on"`
	Token  string `json:"token"`
	Chat   string `json:"chat"`
	Forget bool   `json:"forget"`
}

type dcChange = struct {
	On      bool   `json:"on"`
	Webhook string `json:"webhook"`
	Forget  bool   `json:"forget"`
}

func newTestNotifier(t *testing.T) *Notifier {
	t.Helper()
	return NewNotifier(filepath.Join(t.TempDir(), "alerts.json"))
}

func saveBoth(t *testing.T, n *Notifier) {
	t.Helper()
	err := n.Change(AlertChange{
		Telegram: &tgChange{On: true, Token: fakeToken, Chat: "-1001234567890"},
		Discord:  &dcChange{On: true, Webhook: fakeHook},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestAlertKeysAreMasked(t *testing.T) {
	n := newTestNotifier(t)
	saveBoth(t, n)
	b, _ := json.Marshal(n.View())
	s := string(b)
	for _, secret := range []string{fakeToken, hookKey, "not-a-real", "webhooks/"} {
		if strings.Contains(s, secret) {
			t.Errorf("the view shows %q: %s", secret, s)
		}
	}
	v := n.View()
	if !v.Telegram.TokenSet || v.Telegram.TokenEnd != "xxxx" || !v.Discord.HookOK || v.Discord.HookEnd != "xxxx" {
		t.Errorf("masked view is wrong: %+v", v)
	}
	if v.Telegram.Chat != "-1001234567890" {
		t.Errorf("chat id should show: %q", v.Telegram.Chat)
	}
}

func TestAlertFileIsPrivate(t *testing.T) {
	n := newTestNotifier(t)
	saveBoth(t, n)
	fi, err := os.Stat(n.path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("alerts.json is %v, want -rw-------", fi.Mode().Perm())
	}
	// A restart reads the keys back.
	m := NewNotifier(n.path)
	if m.conf != n.conf {
		t.Errorf("reloaded %+v, want %+v", m.conf, n.conf)
	}
	// Removing both deletes the file.
	if err := n.Change(AlertChange{Telegram: &tgChange{Forget: true}, Discord: &dcChange{Forget: true}}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(n.path); !os.IsNotExist(err) {
		t.Errorf("alerts.json should be gone, got %v", err)
	}
}

func TestAlertKeysStayOutOfTheMap(t *testing.T) {
	dir := t.TempDir()
	st, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	n := NewNotifier(st.path("alerts.json"))
	saveBoth(t, n)
	c := defaultConfig()
	if err := st.SaveConfig(c); err != nil {
		t.Fatal(err)
	}
	filepath.Walk(dir, func(p string, fi os.FileInfo, err error) error {
		if err != nil || fi.IsDir() || filepath.Base(p) == "alerts.json" {
			return nil
		}
		b, _ := os.ReadFile(p)
		if strings.Contains(string(b), fakeToken) || strings.Contains(string(b), hookKey) {
			t.Errorf("%s holds a key", p)
		}
		return nil
	})
}

func TestAlertChangeChecksInput(t *testing.T) {
	n := newTestNotifier(t)
	bad := []AlertChange{
		{Telegram: &tgChange{On: true, Token: "hello", Chat: "1"}},
		{Telegram: &tgChange{On: true, Token: fakeToken, Chat: "my group"}},
		{Telegram: &tgChange{On: true, Chat: "12345"}}, // no token saved yet
		{Discord: &dcChange{On: true, Webhook: "https://evil.example/api/webhooks/1/abc"}},
		{Discord: &dcChange{On: true, Webhook: "http://discord.com/api/webhooks/1234567/" + hookKey}},
		{Discord: &dcChange{On: true}},
	}
	for i, ch := range bad {
		if err := n.Change(ch); err == nil {
			t.Errorf("change %d was accepted", i)
		}
	}
	if _, err := os.Stat(n.path); !os.IsNotExist(err) {
		t.Error("a refused change wrote the file")
	}
	// "bot" in front, as people copy it from the API address, is fine.
	if err := n.Change(AlertChange{Telegram: &tgChange{On: true, Token: "bot" + fakeToken, Chat: "@fanar_alerts"}}); err != nil {
		t.Error(err)
	}
	if n.conf.Telegram.Token != fakeToken {
		t.Errorf("token saved as %q", n.conf.Telegram.Token)
	}
}

func TestEmptyKeyKeepsTheSavedOne(t *testing.T) {
	n := newTestNotifier(t)
	saveBoth(t, n)
	// The window sends the form back with the key boxes empty.
	err := n.Change(AlertChange{
		Telegram: &tgChange{On: false, Chat: "42"},
		Discord:  &dcChange{On: false},
	})
	if err != nil {
		t.Fatal(err)
	}
	if n.conf.Telegram.Token != fakeToken || n.conf.Discord.Webhook != fakeHook {
		t.Error("an empty box removed a saved key")
	}
	if n.conf.Telegram.On || n.conf.Discord.On || n.conf.Telegram.Chat != "42" {
		t.Errorf("the rest did not change: %+v", n.conf)
	}
	n.Change(AlertChange{Discord: &dcChange{Forget: true}})
	if n.conf.Discord.Webhook != "" || n.conf.Telegram.Token != fakeToken {
		t.Error("Remove should clear only Discord")
	}
}

// fakeServices stands in for Telegram and Discord.
type fakeServices struct {
	mu    sync.Mutex
	got   []string // path + body
	reply func(w http.ResponseWriter, r *http.Request) bool
}

func (f *fakeServices) start(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.got = append(f.got, r.URL.String()+" "+string(b))
		reply := f.reply
		f.mu.Unlock()
		if reply != nil && reply(w, r) {
			return
		}
		w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(srv.Close)
	oldT, oldD := telegramAPI, discordBase
	telegramAPI, discordBase = srv.URL, srv.URL
	t.Cleanup(func() { telegramAPI, discordBase = oldT, oldD })
}

func (f *fakeServices) all() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.got...)
}

func TestSendTestAlert(t *testing.T) {
	f := &fakeServices{}
	f.start(t)
	n := newTestNotifier(t)
	saveBoth(t, n)
	if err := n.Test("telegram"); err != nil {
		t.Fatal(err)
	}
	if err := n.Test("discord"); err != nil {
		t.Fatal(err)
	}
	got := f.all()
	if len(got) != 2 {
		t.Fatalf("sent %d, want 2: %v", len(got), got)
	}
	if !strings.HasPrefix(got[0], "/bot"+fakeToken+"/sendMessage ") || !strings.Contains(got[0], `"chat_id":"-1001234567890"`) {
		t.Errorf("telegram got %s", got[0])
	}
	if !strings.HasPrefix(got[1], "/api/webhooks/1234567/"+hookKey+"?wait=true ") || !strings.Contains(got[1], `"allowed_mentions":{"parse":[]}`) {
		t.Errorf("discord got %s", got[1])
	}
	v := n.View()
	if v.Telegram.Last == nil || !v.Telegram.Last.OK || !v.Telegram.Last.Test {
		t.Errorf("last telegram send not recorded: %+v", v.Telegram.Last)
	}
}

func TestAlertErrorsHideTheKey(t *testing.T) {
	f := &fakeServices{reply: func(w http.ResponseWriter, r *http.Request) bool {
		w.WriteHeader(401)
		// A service that echoes the address back must not leak it either.
		w.Write([]byte(`{"description":"Unauthorized for ` + r.URL.Path + `","message":"Unknown Webhook ` + r.URL.Path + `"}`))
		return true
	}}
	f.start(t)
	n := newTestNotifier(t)
	saveBoth(t, n)
	for _, to := range []string{"telegram", "discord"} {
		err := n.Test(to)
		if err == nil {
			t.Fatalf("%s: want an error", to)
		}
		if strings.Contains(err.Error(), fakeToken) || strings.Contains(err.Error(), hookKey) {
			t.Errorf("%s error shows the key: %v", to, err)
		}
		if !strings.Contains(err.Error(), "refused") {
			t.Errorf("%s error is unclear: %v", to, err)
		}
	}
	// An address that cannot be reached.
	telegramAPI = "http://127.0.0.1:1"
	err := n.Test("telegram")
	if err == nil || strings.Contains(err.Error(), fakeToken) {
		t.Errorf("unreachable: %v", err)
	}
	b, _ := json.Marshal(n.View())
	if strings.Contains(string(b), fakeToken) || strings.Contains(string(b), hookKey) {
		t.Errorf("view shows a key: %s", b)
	}
}

func TestAlertWaitsWhenAskedToSlowDown(t *testing.T) {
	tries := 0
	f := &fakeServices{reply: func(w http.ResponseWriter, r *http.Request) bool {
		tries++
		if tries == 1 {
			w.WriteHeader(429)
			w.Write([]byte(`{"message":"You are being rate limited.","retry_after":0.05}`))
			return true
		}
		return false
	}}
	f.start(t)
	n := newTestNotifier(t)
	saveBoth(t, n)
	if err := n.Test("discord"); err != nil {
		t.Fatal(err)
	}
	if tries != 2 {
		t.Errorf("tries = %d, want 2", tries)
	}
}

func TestAlertsQueueAndArrive(t *testing.T) {
	f := &fakeServices{}
	f.start(t)
	n := newTestNotifier(t)
	// Nothing is on: nothing is queued.
	n.Alert("x", "", true)
	if len(n.queue) != 0 {
		t.Fatal("queued with alerts off")
	}
	saveBoth(t, n)
	stop := make(chan struct{})
	defer close(stop)
	go n.Run(stop)
	n.Alert("Shop 7 is down", "@everyone It does not answer.", true)
	deadline := time.Now().Add(5 * time.Second)
	for len(f.all()) < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	got := f.all()
	if len(got) != 2 {
		t.Fatalf("sent %d, want 2", len(got))
	}
	for _, g := range got {
		if !strings.Contains(g, "Shop 7 is down") || !strings.Contains(g, "🔴") {
			t.Errorf("message is %s", g)
		}
	}
}

func TestAlertAPIHidesKeys(t *testing.T) {
	n := newTestNotifier(t)
	s := &Server{host: "127.0.0.1:7171", n: n, e: NewEngine(nil)}
	h := s.Handler()
	do := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Host = s.host
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	w := do("PUT", "/api/alerts", `{"telegram":{"on":true,"token":"`+fakeToken+`","chat":"5"},"discord":{"on":true,"webhook":"`+fakeHook+`"}}`)
	if w.Code != 200 {
		t.Fatalf("PUT: %d %s", w.Code, w.Body)
	}
	for _, path := range []string{"/api/alerts"} {
		w := do("GET", path, "")
		if strings.Contains(w.Body.String(), fakeToken) || strings.Contains(w.Body.String(), hookKey) {
			t.Errorf("%s shows a key: %s", path, w.Body)
		}
	}
	if w := do("PUT", "/api/alerts", `{"telegram":{"on":true,"token":"nope","chat":"5"}}`); w.Code != 400 || !strings.Contains(w.Body.String(), "bot token") {
		t.Errorf("bad token: %d %s", w.Code, w.Body)
	}
	// A plain form post from another site is refused before it reaches the keys.
	r := httptest.NewRequest("PUT", "/api/alerts", strings.NewReader("telegram=x"))
	r.Host = s.host
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code == 200 {
		t.Error("form post accepted")
	}
}
