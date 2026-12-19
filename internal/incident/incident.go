package incident

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"fanar/internal/core"
)

const (
	maxText     = 1000 // letters in one note
	maxNotes    = 30   // notes on one outage
	maxOutages  = 5000 // outages with notes; the oldest go first
	keepForDays = 400  // like the daily history
)

// Causes a note can name. "" is not known yet.
var Causes = []string{"power", "isp", "hardware", "config", "planned", "other"}

type Note struct {
	ID    string `json:"id"`
	T     int64  `json:"t"`
	By    string `json:"by"`
	Text  string `json:"text"`
	Cause string `json:"cause,omitempty"`
}

// Outage is one device's time down, with its notes.
type Outage struct {
	Dev   string `json:"dev"`
	Start int64  `json:"start"` // unix seconds it went down
	Name  string `json:"name"`  // the device's name when the first note was written
	Notes []Note `json:"notes"`
}

// Cause is the cause named by the newest note that names one.
func (o Outage) Cause() string {
	for i := len(o.Notes) - 1; i >= 0; i-- {
		if o.Notes[i].Cause != "" {
			return o.Notes[i].Cause
		}
	}
	return ""
}

type Store struct {
	mu   sync.Mutex
	path string
	all  map[string]*Outage // dev@start
}

func key(dev string, start int64) string { return dev + "@" + strconv.FormatInt(start, 10) }

var idRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)

// Open loads incidents.json. A damaged file is moved aside, so notes never
// stop Fanar.
func Open(path string) *Store {
	s := &Store{path: path, all: map[string]*Outage{}}
	b, err := os.ReadFile(path)
	if err != nil {
		return s
	}
	var list []*Outage
	if json.Unmarshal(b, &list) != nil {
		os.Rename(path, path+".damaged")
		return s
	}
	for _, o := range list {
		if idRe.MatchString(o.Dev) && o.Start > 0 {
			s.all[key(o.Dev, o.Start)] = o
		}
	}
	return s
}

func (s *Store) save() error {
	list := make([]*Outage, 0, len(s.all))
	old := time.Now().AddDate(0, 0, -keepForDays).Unix()
	for k, o := range s.all {
		if o.Start < old || len(o.Notes) == 0 {
			delete(s.all, k)
			continue
		}
		list = append(list, o)
	}
	slices.SortFunc(list, func(a, b *Outage) int { return int(b.Start - a.Start) })
	if len(list) > maxOutages {
		for _, o := range list[maxOutages:] {
			delete(s.all, key(o.Dev, o.Start))
		}
		list = list[:maxOutages]
	}
	b, _ := json.MarshalIndent(list, "", " ")
	return core.WriteAtomic(s.path, b)
}

// oneLine keeps line breaks (a note can have several lines) but no other
// control characters.
func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '\n' {
			return r
		}
		if r < 32 || r == 127 {
			return ' '
		}
		return r
	}, strings.ReplaceAll(s, "\r\n", "\n"))
	return core.CutRunes(strings.TrimSpace(s), maxText)
}

// Add writes a note on an outage. by is who wrote it.
func (s *Store) Add(dev, name string, start int64, by, text, cause string) (Outage, error) {
	if !idRe.MatchString(dev) || start <= 0 || start > time.Now().Unix()+60 {
		return Outage{}, errors.New("Say which outage.")
	}
	text = clean(text)
	if text == "" && cause == "" {
		return Outage{}, errors.New("Write what happened, or pick a cause.")
	}
	if cause != "" && !slices.Contains(Causes, cause) {
		return Outage{}, errors.New("Pick a cause from the list.")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	o := s.all[key(dev, start)]
	if o == nil {
		o = &Outage{Dev: dev, Start: start, Name: core.Cut(name, 80)}
		s.all[key(dev, start)] = o
	}
	if len(o.Notes) >= maxNotes {
		return Outage{}, errors.New("An outage can have up to 30 notes.")
	}
	b := make([]byte, 6)
	rand.Read(b)
	o.Notes = append(o.Notes, Note{ID: base64.RawURLEncoding.EncodeToString(b), T: time.Now().Unix(), By: core.Cut(by, 80), Text: text, Cause: cause})
	return copyOf(o), s.save()
}

// Remove deletes a note. Only its writer or an admin may (admin true).
func (s *Store) Remove(dev string, start int64, id, by string, admin bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	o := s.all[key(dev, start)]
	if o == nil {
		return errors.New("That note is not there.")
	}
	i := slices.IndexFunc(o.Notes, func(n Note) bool { return n.ID == id })
	if i < 0 {
		return errors.New("That note is not there.")
	}
	if !admin && o.Notes[i].By != by {
		return errors.New("Only the person who wrote a note, or an admin, can delete it.")
	}
	o.Notes = slices.Delete(o.Notes, i, i+1)
	return s.save()
}

func copyOf(o *Outage) Outage {
	c := *o
	c.Notes = slices.Clone(o.Notes)
	return c
}

// List gives the outages with notes, newest first: for one device when dev
// is set, and those that started from `from` on.
func (s *Store) List(dev string, from int64) []Outage {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []Outage{}
	for _, o := range s.all {
		if (dev == "" || o.Dev == dev) && o.Start >= from && len(o.Notes) > 0 {
			out = append(out, copyOf(o))
		}
	}
	slices.SortFunc(out, func(a, b Outage) int { return int(b.Start - a.Start) })
	return out
}

// Get gives one outage's notes.
func (s *Store) Get(dev string, start int64) (Outage, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o := s.all[key(dev, start)]
	if o == nil {
		return Outage{}, false
	}
	return copyOf(o), true
}
