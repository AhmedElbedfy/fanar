package server

import (
	"encoding/json"
	"net/http"
)

// Routes for ISP links and things that expire.
func (s *Server) monitorRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/isp", func(w http.ResponseWriter, r *http.Request) {
		if s.wan == nil {
			send(w, []any{})
			return
		}
		send(w, s.wan.View())
	})
	mux.HandleFunc("GET /api/isp/points", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		rng := q.Get("range")
		if rng != "24h" && rng != "7d" && rng != "30d" {
			rng = "24h"
		}
		if s.wan == nil {
			fail(w, 404, "That ISP link is not on any device.")
			return
		}
		pts, step, ok := s.wan.Points(q.Get("dev"), q.Get("wan"), rng)
		if !ok {
			fail(w, 404, "That ISP link is not on any device.")
			return
		}
		send(w, map[string]any{"points": pts, "step": step, "range": rng})
	})
	mux.HandleFunc("POST /api/isp/check", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Dev string `json:"dev"`
		}
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&q)
		if s.wan != nil {
			s.wan.CheckNow(q.Dev)
		}
		send(w, "ok")
	})
	mux.HandleFunc("GET /api/expiry", func(w http.ResponseWriter, r *http.Request) {
		if s.exp == nil {
			send(w, map[string]any{"items": []any{}, "checked": 0})
			return
		}
		items, checked := s.exp.Items()
		send(w, map[string]any{"items": items, "checked": checked})
	})
	mux.HandleFunc("POST /api/expiry/check", func(w http.ResponseWriter, r *http.Request) {
		if s.exp != nil {
			s.exp.CheckNow()
		}
		send(w, "ok")
	})
}
