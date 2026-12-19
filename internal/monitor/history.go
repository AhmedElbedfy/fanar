package monitor

import (
	"encoding/binary"
	"errors"
	"os"
	"strings"
	"time"

	"fanar/internal/core"
)

// history.bin keeps latency and uptime history across restarts.

const histMagic = "FANAR1\n\x00"

type wr struct{ b []byte }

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

func (w *wr) u16(v uint16) { w.b = binary.LittleEndian.AppendUint16(w.b, v) }

func (w *wr) u32(v uint32) { w.b = binary.LittleEndian.AppendUint32(w.b, v) }

func (w *wr) str(v string) { w.u16(uint16(len(v))); w.b = append(w.b, v...) }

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
	core.WriteAtomic(e.store.Path("history.bin"), b)
}

func (e *Engine) LoadHistory() {
	b, err := os.ReadFile(e.store.Path("history.bin"))
	if err != nil {
		return
	}
	if decodeHistory(b, e.devs) != nil {
		os.Rename(e.store.Path("history.bin"), e.store.Path("history-damaged.bin"))
	}
}

func (r *rd) u16() uint16 { return binary.LittleEndian.Uint16(r.take(2)) }
func (r *rd) u32() uint32 { return binary.LittleEndian.Uint32(r.take(4)) }
func (r *rd) str() string { return string(r.take(int(r.u16()))) }
