package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Store keeps everything in plain files next to the program:
//   fanar.json    the drawing, devices and settings
//   events.jsonl  one line per change of state
//   history.bin   latency and uptime history
//   backup/       the drawing as it was on each of the last 14 days it changed

type Store struct {
	dir string
	mu  sync.Mutex
	ev  *os.File
}

func OpenStore(dir string) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(dir, "backup"), 0o700); err != nil {
		return nil, err
	}
	t := filepath.Join(dir, ".write-test")
	if err := os.WriteFile(t, []byte("ok"), 0o600); err != nil {
		return nil, err
	}
	os.Remove(t)
	return &Store{dir: dir}, nil
}

func (s *Store) path(n string) string { return filepath.Join(s.dir, n) }

func (s *Store) LoadConfig() (*Config, error) {
	b, err := os.ReadFile(s.path("fanar.json"))
	if errors.Is(err, os.ErrNotExist) {
		return defaultConfig(), nil
	}
	if err != nil {
		return nil, err
	}
	c := defaultConfig()
	if err := json.Unmarshal(b, c); err != nil {
		return nil, err
	}
	return c, c.clean()
}

func (s *Store) SaveConfig(c *Config) error {
	b, err := json.MarshalIndent(c, "", " ")
	if err != nil {
		return err
	}
	// First save of the day: keep yesterday's drawing.
	bak := filepath.Join(s.dir, "backup", "fanar-"+time.Now().Format("2006-01-02")+".json")
	if _, err := os.Stat(bak); errors.Is(err, os.ErrNotExist) {
		if old, err := os.ReadFile(s.path("fanar.json")); err == nil {
			os.WriteFile(bak, old, 0o600)
			if all, _ := filepath.Glob(filepath.Join(s.dir, "backup", "fanar-*.json")); len(all) > 14 {
				for _, f := range all[:len(all)-14] { // Glob sorts by name, so oldest first
					os.Remove(f)
				}
			}
		}
	}
	return writeAtomic(s.path("fanar.json"), b)
}

func (s *Store) AppendEvent(ev Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ev == nil {
		f, err := os.OpenFile(s.path("events.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return
		}
		s.ev = f
	}
	b, _ := json.Marshal(ev)
	s.ev.Write(append(b, '\n'))
}

func (s *Store) LoadEvents(keep int) []Event {
	f, err := os.Open(s.path("events.jsonl"))
	if err != nil {
		return nil
	}
	var out []Event
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	n := 0
	for sc.Scan() {
		var ev Event
		if json.Unmarshal(sc.Bytes(), &ev) == nil && ev.T > 0 {
			out = append(out, ev)
			n++
		}
	}
	f.Close()
	if n > keep+2000 { // trim the file now and then
		out = out[n-keep:]
		var sb strings.Builder
		for _, ev := range out {
			b, _ := json.Marshal(ev)
			sb.Write(b)
			sb.WriteByte('\n')
		}
		writeAtomic(s.path("events.jsonl"), []byte(sb.String()))
	}
	return out
}

func (s *Store) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ev != nil {
		s.ev.Close()
		s.ev = nil
	}
}
