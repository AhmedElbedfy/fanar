package main

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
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

func itoa(n int) string { return strconv.Itoa(n) }

func span(sec int64) string {
	switch {
	case sec < 60:
		return strconv.FormatInt(sec, 10) + " s"
	case sec < 3600:
		return strconv.FormatInt(sec/60, 10) + " min"
	case sec < 86400:
		return strconv.FormatInt(sec/3600, 10) + " h " + strconv.FormatInt(sec%3600/60, 10) + " min"
	}
	return strconv.FormatInt(sec/86400, 10) + " d " + strconv.FormatInt(sec%86400/3600, 10) + " h"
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

func writeAtomic(path string, b []byte) error {
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	// An antivirus scan can hold the old file open for a moment on Windows.
	for i := 0; ; i++ {
		if err = os.Rename(tmp, path); err == nil || i == 5 {
			return err
		}
		time.Sleep(time.Duration(50*(i+1)) * time.Millisecond)
	}
}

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

// ---------- history.bin ----------

const histMagic = "FANAR1\n\x00"

type wr struct{ b []byte }

func (w *wr) u16(v uint16) { w.b = binary.LittleEndian.AppendUint16(w.b, v) }
func (w *wr) u32(v uint32) { w.b = binary.LittleEndian.AppendUint32(w.b, v) }
func (w *wr) str(v string) { w.u16(uint16(len(v))); w.b = append(w.b, v...) }

type rd struct {
	b   []byte
	bad bool
}

func (r *rd) take(n int) []byte {
	if n < 0 || len(r.b) < n {
		r.bad = true
		return make([]byte, max(n, 0)&0xffff)
	}
	v := r.b[:n]
	r.b = r.b[n:]
	return v
}
func (r *rd) u16() uint16 { return binary.LittleEndian.Uint16(r.take(2)) }
func (r *rd) u32() uint32 { return binary.LittleEndian.Uint32(r.take(4)) }
func (r *rd) str() string { return string(r.take(int(r.u16()))) }

func encodeHistory(devs map[string]*Run) []byte {
	w := &wr{b: append(make([]byte, 0, 1<<20), histMagic...)}
	w.u32(uint32(len(devs)))
	for id, r := range devs {
		w.str(id)
		w.str(r.status)
		w.str(r.reason)
		w.u32(uint32(r.since.Unix()))
		w.u32(uint32(len(r.raw)))
		for _, v := range r.raw {
			w.u32(v.T)
			w.u16(v.Ms)
		}
		w.u32(uint32(len(r.buckets)))
		for _, v := range r.buckets {
			w.u32(v.T)
			w.u16(v.N)
			w.u16(v.Lost)
			w.u16(v.Down)
			w.u16(v.Avg)
			w.u16(v.Max)
		}
		w.u32(uint32(len(r.days)))
		for _, v := range r.days {
			w.u32(v.T)
			w.u32(v.N)
			w.u32(v.Lost)
			w.u32(v.Down)
		}
	}
	return w.b
}

func decodeHistory(b []byte, devs map[string]*Run) error {
	if !strings.HasPrefix(string(b[:min(len(b), len(histMagic))]), histMagic) {
		return errors.New("not a Fanar history file")
	}
	r := &rd{b: b[len(histMagic):]}
	for n := r.u32(); n > 0 && !r.bad; n-- {
		id, status, reason, since := r.str(), r.str(), r.str(), r.u32()
		t := &Run{}
		for k := r.u32(); k > 0 && !r.bad; k-- {
			t.raw = append(t.raw, Sample{r.u32(), r.u16()})
		}
		for k := r.u32(); k > 0 && !r.bad; k-- {
			t.buckets = append(t.buckets, Bucket{r.u32(), r.u16(), r.u16(), r.u16(), r.u16(), r.u16()})
		}
		for k := r.u32(); k > 0 && !r.bad; k-- {
			t.days = append(t.days, Day{r.u32(), r.u32(), r.u32(), r.u32()})
		}
		if d := devs[id]; d != nil && !r.bad {
			d.raw, d.buckets, d.days = t.raw, t.buckets, t.days
			// Carry on from the last known state, so an outage that spans a
			// restart stays one outage. The first check confirms or ends it.
			if d.status == stUnknown && status != stPaused && status != stUnknown {
				d.status, d.reason, d.since = status, reason, time.Unix(int64(since), 0)
			}
			if d.status == stPaused && status == stPaused {
				d.since = time.Unix(int64(since), 0)
			}
		}
	}
	if r.bad {
		return errors.New("history file is cut short")
	}
	return nil
}

func (e *Engine) SaveHistory() {
	e.mu.Lock()
	b := encodeHistory(e.devs)
	e.mu.Unlock()
	writeAtomic(e.store.path("history.bin"), b)
}

func (e *Engine) LoadHistory() {
	b, err := os.ReadFile(e.store.path("history.bin"))
	if err != nil {
		return
	}
	if decodeHistory(b, e.devs) != nil {
		os.Rename(e.store.path("history.bin"), e.store.path("history-damaged.bin"))
	}
}
