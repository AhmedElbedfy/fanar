package server

import (
	"encoding/json"
	"net/http"

	"fanar/internal/discovery"
	"fanar/internal/snmp"
)

// The window's questions about SNMP and discovery.
func (s *Server) snmpRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/snmp", func(w http.ResponseWriter, r *http.Request) { send(w, s.p.View()) })
	mux.HandleFunc("PUT /api/snmp", func(w http.ResponseWriter, r *http.Request) {
		var ch snmp.ProfileChange
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&ch); err != nil {
			fail(w, 400, "Fanar could not read that.")
			return
		}
		id, err := s.p.Change(ch)
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		send(w, map[string]any{"id": id, "snmp": s.p.View()})
	})
	mux.HandleFunc("POST /api/snmp/test", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Profile string `json:"profile"`
			Addr    string `json:"addr"`
		}
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q)
		h, err := s.p.Ask(q.Addr, q.Profile)
		if err != nil {
			fail(w, 502, err.Error())
			return
		}
		up := 0
		for _, f := range h.Ifs {
			if f.Up {
				up++
			}
		}
		send(w, map[string]any{"name": h.Name, "descr": h.Descr, "uptime": h.Uptime, "cpu": h.CPU, "mem": h.Mem, "ifs": len(h.Ifs), "up": up})
	})
	mux.HandleFunc("GET /api/snmp/live", func(w http.ResponseWriter, r *http.Request) { send(w, s.p.Live()) })
	// What each device says about itself over SNMP, for asset details.
	mux.HandleFunc("GET /api/snmp/hardware", func(w http.ResponseWriter, r *http.Request) {
		send(w, s.p.Hardware())
	})
	mux.HandleFunc("GET /api/snmp/dev", func(w http.ResponseWriter, r *http.Request) {
		v, ok := s.p.Device(r.URL.Query().Get("id"))
		if !ok {
			fail(w, 404, "Fanar does not ask this device over SNMP.")
			return
		}
		send(w, v)
	})
	mux.HandleFunc("GET /api/snmp/points", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		rng := q.Get("range")
		if rng != "1h" {
			rng = "24h"
		}
		pts, ok := s.p.Points(q.Get("id"), q.Get("what"), rng)
		if !ok {
			fail(w, 404, "There is no graph for that yet.")
			return
		}
		send(w, map[string]any{"range": rng, "points": pts})
	})

	mux.HandleFunc("GET /api/discover", func(w http.ResponseWriter, r *http.Request) {
		send(w, s.disc.View(r.URL.Query().Get("root")))
	})
	mux.HandleFunc("POST /api/discover", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Net     string `json:"net"`
			Profile string `json:"profile"`
		}
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q)
		var prof *snmp.SnmpProfile
		if q.Profile != "" {
			p, ok := s.p.Profile(q.Profile)
			if !ok {
				fail(w, 400, "That SNMP profile is gone. Pick another one.")
				return
			}
			prof = &p
		}
		if err := s.disc.Start(q.Net, prof); err != nil {
			code := 400
			if err == discovery.ErrBusy {
				code = 409
			}
			msg := err.Error()
			if msg[len(msg)-1] != '.' {
				msg += "."
			}
			fail(w, code, msg)
			return
		}
		send(w, "ok")
	})
}
