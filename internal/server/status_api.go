package server

import (
	"net/http"
	"sync"
	"time"

	"fanar/internal/core"
	"fanar/internal/monitor"
)

// The helpdesk status page: /status.html with /api/status, in server mode,
// without signing in, only when an admin turned it on. It says which maps
// (branches, regions) are up, and nothing else: no addresses, no reasons, no
// settings. The office-network guard still applies to it, like to every page.

type statusDev struct {
	Name  string `json:"name"`
	State string `json:"state"`
}

type statusMap struct {
	Name    string      `json:"name"`
	Depth   int         `json:"depth"`
	State   string      `json:"state"` // worst inside, maps inside it included
	Total   int         `json:"total"`
	Down    int         `json:"down"`
	Warn    int         `json:"warn"`
	Devices []statusDev `json:"devices,omitempty"`
}

type statusView struct {
	Title string      `json:"title"`
	T     int64       `json:"t"`
	Blind bool        `json:"blind,omitempty"`
	Maps  []statusMap `json:"maps"`
}

// The few words the page may show. Anything else reads as "unknown".
var statusWords = map[string]string{"up": "up", "warn": "warn", "down": "down", "unreach": "unreachable", "paused": "paused", "unknown": "unknown"}
var statusRank = map[string]int{"down": 0, "unreachable": 1, "warn": 2, "unknown": 3, "maint": 4, "up": 5, "paused": 6, "": 7}

var statusCache struct {
	sync.Mutex
	at time.Time
	v  statusView
}

func (s *Server) statusRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) {
		set := s.e.Settings()
		if s.mode != Remote || !set.StatusOn {
			http.NotFound(w, r)
			return
		}
		statusCache.Lock()
		if time.Since(statusCache.at) > 5*time.Second {
			cfg := s.e.Config()
			live, blind := s.e.Live()
			statusCache.v, statusCache.at = buildStatus(cfg, live, blind, set), time.Now()
		}
		v := statusCache.v
		statusCache.Unlock()
		send(w, v)
	})
}

func buildStatus(cfg core.Config, live []monitor.Live, blind bool, set core.Settings) statusView {
	state := map[string]string{}
	for _, l := range live {
		w := statusWords[l.Status]
		if w == "" {
			w = "unknown"
		}
		if l.Maint && w != "paused" {
			w = "maint"
		}
		state[l.ID] = w
	}
	title := set.StatusTitle
	if title == "" {
		title = "Network status"
	}
	v := statusView{Title: title, T: time.Now().Unix(), Blind: blind, Maps: []statusMap{}}
	var walk func(parent string, depth int)
	seen := map[string]bool{}
	walk = func(parent string, depth int) {
		for _, m := range cfg.Maps {
			if m.Parent != parent || seen[m.ID] || depth > core.MaxDepth {
				continue
			}
			seen[m.ID] = true
			sm := statusMap{Name: m.Name, Depth: depth, State: ""}
			inside := map[string]bool{}
			for _, id := range cfg.Within(m.ID) {
				inside[id] = true
			}
			for _, d := range cfg.Devices {
				_, here := d.Pos[m.ID]
				within := false
				for id := range d.Pos {
					if inside[id] {
						within = true
					}
				}
				if !within || (d.Addr == "" && d.HTTP == "") {
					continue
				}
				st := state[d.ID]
				if st == "" {
					st = "unknown"
				}
				if st != "paused" {
					sm.Total++
					switch st {
					case "down":
						sm.Down++
					case "warn":
						sm.Warn++
					}
					if statusRank[st] < statusRank[sm.State] {
						sm.State = st
					}
				}
				if set.StatusNames && here {
					sm.Devices = append(sm.Devices, statusDev{Name: d.Name, State: st})
				}
			}
			if sm.State == "" {
				sm.State = "unknown"
			}
			v.Maps = append(v.Maps, sm)
			walk(m.ID, depth+1)
		}
	}
	walk("", 0)
	return v
}
