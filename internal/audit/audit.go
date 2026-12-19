package audit

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"fanar/internal/core"
)

// Entry is one line of the audit log.
type Entry struct {
	T      int64  `json:"t"`              // unix seconds
	User   string `json:"user,omitempty"` // who did it, if known
	UID    string `json:"uid,omitempty"`  // their account's id, which stays the same when the name changes
	IP     string `json:"ip,omitempty"`   // where from
	Action string `json:"action"`         // login, login-failed, locked, logout, user-add, ...
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
}

// Log appends entries to a file and, optionally, to syslog. It never holds
// a password, a code or a key: callers pass names and actions only.
type Log struct {
	mu     sync.Mutex
	path   string
	f      *os.File
	syslog net.Conn
	host   string
	recent []Entry
	tap    func(Entry)
}

// Tap sets a function that gets every new entry, such as the Wazuh link.
// It must not block.
func (l *Log) Tap(fn func(Entry)) {
	if l == nil {
		return
	}
	l.mu.Lock()
	l.tap = fn
	l.mu.Unlock()
}

// keep is how many entries the window can show.
const keep = 500

// Open starts the log at path. syslogAddr is "host:port" for UDP syslog, or
// empty for none.
func Open(path, syslogAddr string) (*Log, error) {
	l := &Log{path: path}
	l.host, _ = os.Hostname()
	if l.host == "" {
		l.host = "fanar"
	}
	l.recent = readTail(path, keep)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	l.f = f
	if syslogAddr != "" {
		c, err := net.Dial("udp", syslogAddr)
		if err != nil {
			f.Close()
			return nil, fmt.Errorf("syslog %s: %w", syslogAddr, err)
		}
		l.syslog = c
	}
	return l, nil
}

// Add records one entry. A nil Log records nothing, so PC mode can pass nil.
func (l *Log) Add(e Entry) {
	if l == nil {
		return
	}
	if e.T == 0 {
		e.T = time.Now().Unix()
	}
	e.User, e.Detail = clean(e.User, 80), clean(e.Detail, 300)
	b, _ := json.Marshal(e)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.f.Write(append(b, '\n'))
	l.recent = append(l.recent, e)
	if len(l.recent) > keep+100 {
		l.recent = append([]Entry(nil), l.recent[len(l.recent)-keep:]...)
	}
	if l.syslog != nil {
		l.syslog.Write([]byte(rfc5424(e, l.host)))
	}
	if l.tap != nil {
		l.tap(e)
	}
}

// Recent returns the newest entries, newest last.
func (l *Log) Recent() []Entry {
	if l == nil {
		return []Entry{}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]Entry{}, l.recent[max(0, len(l.recent)-keep):]...)
}

func (l *Log) Close() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.f.Close()
	if l.syslog != nil {
		l.syslog.Close()
	}
}

// rfc5424 formats one syslog line: facility auth (4), severity notice (5)
// or warning (4) for failures.
func rfc5424(e Entry, host string) string {
	pri := 4*8 + 5
	if !e.OK {
		pri = 4*8 + 4
	}
	msg := e.Action
	if e.User != "" {
		msg += " user=" + e.User
	}
	if e.IP != "" {
		msg += " ip=" + e.IP
	}
	msg += fmt.Sprintf(" ok=%v", e.OK)
	if e.Detail != "" {
		msg += " detail=" + e.Detail
	}
	return fmt.Sprintf("<%d>1 %s %s fanar - %s - %s", pri, time.Unix(e.T, 0).UTC().Format(time.RFC3339), host, e.Action, msg)
}

// clean cuts text and drops line breaks, so a crafted user name can't forge
// a log line.
func clean(s string, n int) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, s)
	return core.CutRunes(s, n)
}

func readTail(path string, n int) []Entry {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []Entry
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var e Entry
		if json.Unmarshal(sc.Bytes(), &e) == nil && e.T > 0 {
			out = append(out, e)
			if len(out) > 2*n {
				out = append([]Entry(nil), out[len(out)-n:]...)
			}
		}
	}
	return out[max(0, len(out)-n):]
}
