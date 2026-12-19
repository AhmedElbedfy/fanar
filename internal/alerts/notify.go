package alerts

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"fanar/internal/core"
	"fanar/internal/secrets"
)

// Alerts to Telegram and Discord.
//
// The bot token and the webhook address are keys: whoever has one can send
// messages as your bot or into your channel. So they live in their own file,
// data/alerts.json, never in fanar.json, its daily backups or a downloaded
// map. The window only ever gets them back masked.

type AlertConf struct {
	Telegram struct {
		On    bool   `json:"on"`
		Token string `json:"token"` // from @BotFather
		Chat  string `json:"chat"`  // chat, group or channel id
	} `json:"telegram"`
	Discord struct {
		On      bool   `json:"on"`
		Webhook string `json:"webhook"`
	} `json:"discord"`
}

var (
	tgTokenRe = regexp.MustCompile(`^[0-9]{5,15}:[A-Za-z0-9_-]{30,60}$`)
	tgChatRe  = regexp.MustCompile(`^(-?[0-9]{1,20}|@[A-Za-z][A-Za-z0-9_]{4,31})$`)
	webhookRe = regexp.MustCompile(`^https://(?:(?:ptb|canary)\.)?discord(?:app)?\.com/api/webhooks/[0-9]{5,25}/[A-Za-z0-9_-]{20,120}$`)
)

// Where messages go. Tests point these at a local server.
var (
	telegramAPI = "https://api.telegram.org"
	discordBase = "" // empty: use the webhook address as saved
)

// Sent is the outcome of the last message to one service.
type Sent struct {
	T     int64  `json:"t"`
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
	Test  bool   `json:"test,omitempty"`
}

type Notifier struct {
	mu     sync.Mutex
	path   string
	conf   AlertConf
	last   map[string]Sent
	queue  chan note
	client *http.Client
}

type note struct {
	title, text string
	bad         bool
	at          time.Time
}

func NewNotifier(path string) *Notifier {
	n := &Notifier{path: path, last: map[string]Sent{}, queue: make(chan note, 32),
		client: &http.Client{Timeout: 15 * time.Second}}
	if b, err := os.ReadFile(path); err == nil {
		var c AlertConf
		if json.Unmarshal(b, &c) == nil {
			n.conf = opened(c)
		}
	}
	return n
}

// Run sends queued alerts one at a time, so they arrive in order.
func (n *Notifier) Run(stop <-chan struct{}) {
	for {
		select {
		case <-stop:
			return
		case m := <-n.queue:
			n.deliver(m, false)
		}
	}
}

// Alert is the engine's onRemote. It never blocks the engine.
func (n *Notifier) Alert(title, text string, bad bool) {
	n.mu.Lock()
	on := n.conf.Telegram.On || n.conf.Discord.On
	n.mu.Unlock()
	if !on {
		return
	}
	select {
	case n.queue <- note{title, text, bad, time.Now()}:
	default: // the network is down and 32 alerts are waiting: drop this one
	}
}

// Test sends a test message to one service now and returns what happened.
func (n *Notifier) Test(to string) error {
	m := note{"Test alert from Fanar", "If you can read this, Fanar alerts reach you here.", false, time.Now()}
	n.mu.Lock()
	c := n.conf
	n.mu.Unlock()
	var err error
	switch to {
	case "telegram":
		if c.Telegram.Token == "" || c.Telegram.Chat == "" {
			return errors.New("Save a bot token and a chat id first.")
		}
		err = n.telegram(c, m)
	case "discord":
		if c.Discord.Webhook == "" {
			return errors.New("Save a webhook address first.")
		}
		err = n.discord(c, m)
	default:
		return errors.New("Unknown service.")
	}
	n.mark(to, err, true)
	return err
}

func (n *Notifier) deliver(m note, test bool) {
	n.mu.Lock()
	c := n.conf
	n.mu.Unlock()
	if c.Telegram.On && c.Telegram.Token != "" && c.Telegram.Chat != "" {
		n.mark("telegram", n.telegram(c, m), test)
	}
	if c.Discord.On && c.Discord.Webhook != "" {
		n.mark("discord", n.discord(c, m), test)
	}
}

func (n *Notifier) mark(to string, err error, test bool) {
	s := Sent{T: time.Now().Unix(), OK: err == nil, Test: test}
	if err != nil {
		s.Error = err.Error()
	}
	n.mu.Lock()
	n.last[to] = s
	n.mu.Unlock()
}

func alertMessage(m note) string {
	mark := "🟢"
	if m.bad {
		mark = "🔴"
	}
	s := mark + " " + m.title
	if m.text != "" {
		s += "\n" + m.text
	}
	return s + "\n" + m.at.Format("2 Jan 15:04") + " · Fanar"
}

func (n *Notifier) telegram(c AlertConf, m note) error {
	body, _ := json.Marshal(map[string]any{"chat_id": c.Telegram.Chat, "text": core.CutRunes(alertMessage(m), 4000), "disable_web_page_preview": true})
	return n.post(telegramAPI+"/bot"+c.Telegram.Token+"/sendMessage", body, c.Telegram.Token, "Telegram")
}

func (n *Notifier) discord(c AlertConf, m note) error {
	u := c.Discord.Webhook
	if discordBase != "" {
		u = discordBase + u[strings.Index(u, "/api/webhooks/"):]
	}
	// No @everyone or @here pings, whatever a device is called.
	body, _ := json.Marshal(map[string]any{"username": "Fanar", "content": core.CutRunes(alertMessage(m), 1900), "allowed_mentions": map[string]any{"parse": []string{}}})
	key := u[strings.LastIndex(u, "/")+1:]
	return n.post(u+"?wait=true", body, key, "Discord")
}

// post sends JSON and turns any failure into a sentence. secret is taken out
// of every error, because Go puts the whole address in its network errors.
func (n *Notifier) post(addr string, body []byte, secret, service string) error {
	for try := 0; ; try++ {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		req, _ := http.NewRequestWithContext(ctx, "POST", addr, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "Fanar/"+core.Version)
		res, err := n.client.Do(req)
		if err != nil {
			cancel()
			var ue *url.Error
			if errors.As(err, &ue) {
				err = ue.Err
			}
			return fmt.Errorf("%s could not be reached: %s", service, core.Scrub(err.Error(), secret))
		}
		b, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
		res.Body.Close()
		cancel()
		if res.StatusCode < 300 {
			return nil
		}
		var v struct {
			Description string  `json:"description"` // Telegram
			Message     string  `json:"message"`     // Discord
			RetryAfter  float64 `json:"retry_after"` // Discord
			Parameters  struct {
				RetryAfter float64 `json:"retry_after"`
			} `json:"parameters"` // Telegram
		}
		json.Unmarshal(b, &v)
		wait := max(v.RetryAfter, v.Parameters.RetryAfter)
		if res.StatusCode == 429 && try == 0 && wait > 0 && wait <= 30 {
			time.Sleep(time.Duration(wait*1000) * time.Millisecond)
			continue
		}
		why := strings.TrimSpace(v.Description + v.Message)
		if why == "" {
			why = "HTTP " + strconv.Itoa(res.StatusCode)
		}
		return fmt.Errorf("%s refused the message: %s", service, core.Scrub(core.CutRunes(why, 200), secret))
	}
}

// ---------- What the window sees ----------

// AlertView is the settings with every key masked.
type AlertView struct {
	Telegram struct {
		On       bool   `json:"on"`
		TokenSet bool   `json:"tokenSet"`
		TokenEnd string `json:"tokenEnd,omitempty"` // last 4 characters
		Chat     string `json:"chat"`
		Last     *Sent  `json:"last,omitempty"`
	} `json:"telegram"`
	Discord struct {
		On      bool   `json:"on"`
		HookOK  bool   `json:"hookSet"`
		HookEnd string `json:"hookEnd,omitempty"`
		Last    *Sent  `json:"last,omitempty"`
	} `json:"discord"`
	File string `json:"file"`
}

func (n *Notifier) View() AlertView {
	n.mu.Lock()
	defer n.mu.Unlock()
	var v AlertView
	c := n.conf
	v.Telegram.On, v.Telegram.Chat = c.Telegram.On, c.Telegram.Chat
	v.Telegram.TokenSet, v.Telegram.TokenEnd = c.Telegram.Token != "", core.Tail4(c.Telegram.Token)
	v.Discord.On = c.Discord.On
	v.Discord.HookOK, v.Discord.HookEnd = c.Discord.Webhook != "", core.Tail4(c.Discord.Webhook)
	if s, ok := n.last["telegram"]; ok {
		v.Telegram.Last = &s
	}
	if s, ok := n.last["discord"]; ok {
		v.Discord.Last = &s
	}
	v.File = n.path
	return v
}

// AlertChange is what the window sends. A key left empty keeps the saved one;
// Forget removes it.
type AlertChange struct {
	Telegram *struct {
		On     bool   `json:"on"`
		Token  string `json:"token"`
		Chat   string `json:"chat"`
		Forget bool   `json:"forget"`
	} `json:"telegram"`
	Discord *struct {
		On      bool   `json:"on"`
		Webhook string `json:"webhook"`
		Forget  bool   `json:"forget"`
	} `json:"discord"`
}

func (n *Notifier) Change(ch AlertChange) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	c := n.conf
	if t := ch.Telegram; t != nil {
		tok, chat := strings.TrimSpace(t.Token), strings.TrimSpace(t.Chat)
		tok = strings.TrimPrefix(tok, "bot")
		if t.Forget {
			c.Telegram.On, c.Telegram.Token, c.Telegram.Chat = false, "", ""
		} else {
			if tok != "" {
				if !tgTokenRe.MatchString(tok) {
					return errors.New("That does not look like a bot token. It has numbers, a colon, then about 35 letters, like 123456789:AA…")
				}
				c.Telegram.Token = tok
			}
			if chat != "" && !tgChatRe.MatchString(chat) {
				return errors.New("The chat id is a number, like 123456789 or -1001234567890, or a channel name like @mychannel.")
			}
			c.Telegram.Chat = chat
			c.Telegram.On = t.On
			if t.On && (c.Telegram.Token == "" || c.Telegram.Chat == "") {
				return errors.New("Telegram needs both a bot token and a chat id.")
			}
		}
	}
	if d := ch.Discord; d != nil {
		hook := strings.TrimSpace(d.Webhook)
		if d.Forget {
			c.Discord.On, c.Discord.Webhook = false, ""
		} else {
			if hook != "" {
				if !webhookRe.MatchString(hook) {
					return errors.New("That is not a Discord webhook address. It starts with https://discord.com/api/webhooks/")
				}
				c.Discord.Webhook = hook
			}
			c.Discord.On = d.On
			if d.On && c.Discord.Webhook == "" {
				return errors.New("Discord needs a webhook address.")
			}
		}
	}
	b, _ := json.MarshalIndent(sealed(c), "", " ")
	if c == (AlertConf{}) {
		if err := os.Remove(n.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	} else if err := core.WriteAtomic(n.path, b); err != nil { // writeAtomic creates it as 0600
		return err
	}
	n.conf = c
	if ch.Telegram != nil && ch.Telegram.Forget {
		delete(n.last, "telegram")
	}
	if ch.Discord != nil && ch.Discord.Forget {
		delete(n.last, "discord")
	}
	return nil
}

// sealed returns c with its keys sealed for the file (DPAPI on Windows).
func sealed(c AlertConf) AlertConf {
	c.Telegram.Token = secrets.Seal(c.Telegram.Token)
	c.Discord.Webhook = secrets.Seal(c.Discord.Webhook)
	return c
}

// opened reverses sealed. A key sealed by another Windows account can't be
// opened, so it is dropped and that service is turned off until the key is
// entered again.
func opened(c AlertConf) AlertConf {
	var err error
	if c.Telegram.Token, err = secrets.Open(c.Telegram.Token); err != nil {
		c.Telegram.Token, c.Telegram.On = "", false
	}
	if c.Discord.Webhook, err = secrets.Open(c.Discord.Webhook); err != nil {
		c.Discord.Webhook, c.Discord.On = "", false
	}
	return c
}
