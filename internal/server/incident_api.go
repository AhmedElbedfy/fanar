package server

import (
	"encoding/json"
	"net/http"
	"strconv"

	"fanar/internal/auth"
	"fanar/internal/incident"
)

// Notes on outages. Anyone signed in reads them; operators and admins write
// them. A note can be deleted by its writer or by an admin.
func (s *Server) incidentRoutes(mux *http.ServeMux) {
	who := func(r *http.Request) (string, bool) {
		if me, ok := meOf(r); ok {
			return me.Name, me.Role == auth.Admin
		}
		return "you", true // PC mode: the one person at this PC
	}
	mux.HandleFunc("GET /api/incidents", func(w http.ResponseWriter, r *http.Request) {
		if s.inc == nil {
			send(w, []incident.Outage{})
			return
		}
		from, _ := strconv.ParseInt(r.URL.Query().Get("from"), 10, 64)
		send(w, s.inc.List(r.URL.Query().Get("dev"), from))
	})
	mux.HandleFunc("POST /api/incidents", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Dev   string `json:"dev"`
			Start int64  `json:"start"`
			Text  string `json:"text"`
			Cause string `json:"cause"`
		}
		if s.inc == nil || json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&q) != nil {
			fail(w, 400, "Fanar could not read that.")
			return
		}
		name := ""
		for _, d := range s.e.Config().Devices {
			if d.ID == q.Dev {
				name = d.Name
			}
		}
		by, _ := who(r)
		o, err := s.inc.Add(q.Dev, name, q.Start, by, q.Text, q.Cause)
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		send(w, o)
	})
	mux.HandleFunc("POST /api/incidents/remove", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Dev   string `json:"dev"`
			Start int64  `json:"start"`
			ID    string `json:"id"`
		}
		if s.inc == nil || json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&q) != nil {
			fail(w, 400, "Fanar could not read that.")
			return
		}
		by, admin := who(r)
		if err := s.inc.Remove(q.Dev, q.Start, q.ID, by, admin); err != nil {
			fail(w, 400, err.Error())
			return
		}
		send(w, "ok")
	})
}
