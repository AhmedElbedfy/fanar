package forward

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"fanar/internal/audit"
	"fanar/internal/core"
)

// Conf is forward.json. It holds no secret: syslog has no password.
type Conf struct {
	On     bool   `json:"on"`
	Host   string `json:"host"`
	Port   int    `json:"port"`
	Proto  string `json:"proto"`  // udp or tcp
	Events bool   `json:"events"` // device states, ISP links, renewals, maintenance
	Audit  bool   `json:"audit"`  // sign-ins and changes (server mode)
}

// Sent is the outcome of the last line sent.
type Sent struct {
	T     int64  `json:"t"`
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
	N     int64  `json:"n"` // lines sent since Fanar started
}

var hostRe = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)

type Forwarder struct {
	mu   sync.Mutex
	path string
	conf Conf
	q    chan []byte
	last Sent
	host string
	conn net.Conn
	to   string // where conn goes
}

func New(path string) *Forwarder {
	f := &Forwarder{path: path, q: make(chan []byte, 500)}
	f.host, _ = os.Hostname()
	if f.host = strings.Map(func(r rune) rune {
		if r > ' ' && r < 127 {
			return r
		}
		return -1
	}, f.host); f.host == "" {
		f.host = "fanar"
	}
	if b, err := os.ReadFile(path); err == nil {
		json.Unmarshal(b, &f.conf)
	}
	return f
}

// Event queues one event. It never blocks; when 500 lines wait, it drops.
func (f *Forwarder) Event(ev core.Event) {
	f.mu.Lock()
	on := f.conf.On && f.conf.Events
	f.mu.Unlock()
	if !on {
		return
	}
	m := map[string]any{"fanar": "event", "kind": ev.Kind, "time": time.Unix(ev.T, 0).UTC().Format(time.RFC3339)}
	put := func(k string, v any) {
		switch x := v.(type) {
		case string:
			if x != "" {
				m[k] = x
			}
		case int64:
			if x != 0 {
				m[k] = x
			}
		case bool:
			if x {
				m[k] = x
			}
		}
	}
	put("device_id", ev.Dev)
	put("device", ev.Name)
	put("from", ev.From)
	put("to", ev.To)
	put("reason", ev.Reason)
	put("what", ev.What)
	put("by", ev.By)
	put("map", ev.Map)
	put("seconds", ev.Dur)
	put("until", ev.Until)
	put("maintenance", ev.Maint)
	m["level"] = level(ev)
	f.queue(m, ev.T, level(ev) == "alert")
}

// level is a word Wazuh rules can match: alert, warning or info.
func level(ev core.Event) string {
	switch {
	case ev.Maint:
		return "info"
	case ev.Kind == "escalate", ev.Kind == "blind", ev.Kind == "stilldown",
		ev.Kind == "dev" && ev.To == "down", ev.Kind == "steady" && ev.To == "down", ev.Kind == "wan" && ev.To == "down":
		return "alert"
	case ev.Kind == "backup" && ev.To == "failed":
		return "warning"
	case ev.Kind == "flap", ev.Kind == "expiry", ev.Kind == "wan" && ev.To == "poor", ev.Kind == "dev" && (ev.To == "warn" || ev.To == "unreach"):
		return "warning"
	}
	return "info"
}

// Audit queues one audit entry.
func (f *Forwarder) Audit(e audit.Entry) {
	f.mu.Lock()
	on := f.conf.On && f.conf.Audit
	f.mu.Unlock()
	if !on {
		return
	}
	m := map[string]any{"fanar": "audit", "action": e.Action, "ok": e.OK, "time": time.Unix(e.T, 0).UTC().Format(time.RFC3339)}
	if e.User != "" {
		m["user"] = e.User
	}
	if e.IP != "" {
		m["srcip"] = e.IP
	}
	if e.Detail != "" {
		m["detail"] = e.Detail
	}
	f.queue(m, e.T, !e.OK)
}

func (f *Forwarder) queue(m map[string]any, t int64, warn bool) {
	b, _ := json.Marshal(m)
	select {
	case f.q <- line(t, f.host, b, warn):
	default:
	}
}

// line is one syslog line in the BSD format (RFC 3164), which Wazuh's
// syslog listener reads: facility local0, then "fanar:" and the JSON.
func line(t int64, host string, body []byte, warn bool) []byte {
	pri := 16*8 + 6 // local0.info
	if warn {
		pri = 16*8 + 4 // local0.warning
	}
	ts := time.Unix(t, 0).Format(time.Stamp)
	return []byte(fmt.Sprintf("<%d>%s %s fanar: %s\n", pri, ts, host, body))
}

// Run sends queued lines until stop is closed.
func (f *Forwarder) Run(stop <-chan struct{}) {
	for {
		select {
		case <-stop:
			f.mu.Lock()
			if f.conn != nil {
				f.conn.Close()
			}
			f.mu.Unlock()
			return
		case b := <-f.q:
			f.send(b)
		}
	}
}

func (f *Forwarder) send(b []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	c := f.conf
	to := c.Proto + "://" + net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	if f.conn != nil && f.to != to {
		f.conn.Close()
		f.conn = nil
	}
	var err error
	for try := 0; try < 2; try++ {
		if f.conn == nil {
			if f.conn, err = net.DialTimeout(c.Proto, net.JoinHostPort(c.Host, strconv.Itoa(c.Port)), 5*time.Second); err != nil {
				f.conn = nil
				break
			}
			f.to = to
		}
		f.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if c.Proto == "udp" {
			_, err = f.conn.Write(b[:len(b)-1]) // one datagram, one line
		} else {
			_, err = f.conn.Write(b)
		}
		if err == nil {
			break
		}
		f.conn.Close()
		f.conn = nil // TCP: the server closed it; try once more
	}
	f.last = Sent{T: time.Now().Unix(), OK: err == nil, N: f.last.N}
	if err != nil {
		f.last.Error = "Could not send to " + c.Host + ": " + short(err)
	} else {
		f.last.N++
	}
	return err
}

func short(err error) string {
	s := err.Error()
	switch {
	case strings.Contains(s, "refused"):
		return "connection refused"
	case strings.Contains(s, "timeout"):
		return "no answer"
	case strings.Contains(s, "no such host"):
		return "name not found in DNS"
	}
	return s
}

// Test sends one line now, and says what happened.
func (f *Forwarder) Test() error {
	f.mu.Lock()
	c := f.conf
	f.mu.Unlock()
	if c.Host == "" {
		return errors.New("Save the address of the syslog server first.")
	}
	b, _ := json.Marshal(map[string]any{"fanar": "test", "kind": "test", "level": "info", "time": time.Now().UTC().Format(time.RFC3339), "reason": "Test line from Fanar"})
	if err := f.send(line(time.Now().Unix(), f.host, b, false)); err != nil {
		return errors.New(f.View().Last.Error)
	}
	return nil
}

// View is the settings and the last outcome.
type View struct {
	Conf
	Last Sent `json:"last"`
}

func (f *Forwarder) View() View {
	f.mu.Lock()
	defer f.mu.Unlock()
	return View{Conf: f.conf, Last: f.last}
}

// Change checks and saves new settings.
func (f *Forwarder) Change(c Conf) error {
	c.Host = strings.TrimSpace(c.Host)
	if c.Proto != "tcp" {
		c.Proto = "udp"
	}
	if c.Port == 0 {
		c.Port = 514
	}
	if c.Port < 1 || c.Port > 65535 {
		return errors.New("The port is a number from 1 to 65535, usually 514.")
	}
	if c.Host != "" && !hostRe.MatchString(c.Host) {
		return errors.New("Write the Wazuh or syslog server as an IP address or a host name.")
	}
	if c.On && c.Host == "" {
		return errors.New("Write the address of the Wazuh or syslog server.")
	}
	if c.On && !c.Events && !c.Audit {
		return errors.New("Pick what to send: events, the audit log, or both.")
	}
	b, _ := json.MarshalIndent(c, "", " ")
	if err := core.WriteAtomic(f.path, b); err != nil {
		return err
	}
	f.mu.Lock()
	f.conf = c
	f.mu.Unlock()
	return nil
}
