package server

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"fanar/internal/forward"
	"fanar/internal/report"
)

// Routes for acknowledging outages, the Wazuh link and the uptime report.
func (s *Server) alertRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/ack", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			IDs []string `json:"ids"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&q) != nil || len(q.IDs) == 0 || len(q.IDs) > 5000 {
			fail(w, 400, "Say which devices.")
			return
		}
		by := ""
		if me, ok := meOf(r); ok {
			by = me.Name
		}
		send(w, map[string]int{"acked": s.e.Ack(q.IDs, by)})
	})

	mux.HandleFunc("GET /api/forward", func(w http.ResponseWriter, r *http.Request) {
		if s.fwd == nil {
			send(w, forward.View{})
			return
		}
		send(w, s.fwd.View())
	})
	mux.HandleFunc("PUT /api/forward", func(w http.ResponseWriter, r *http.Request) {
		var c forward.Conf
		if s.fwd == nil || json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&c) != nil {
			fail(w, 400, "Fanar could not read that.")
			return
		}
		if err := s.fwd.Change(c); err != nil {
			fail(w, 400, err.Error())
			return
		}
		send(w, s.fwd.View())
	})
	mux.HandleFunc("POST /api/forward/test", func(w http.ResponseWriter, r *http.Request) {
		if s.fwd == nil {
			fail(w, 404, "The Wazuh link is not running.")
			return
		}
		if err := s.fwd.Test(); err != nil {
			fail(w, 502, err.Error())
			return
		}
		send(w, s.fwd.View())
	})

	// The report covers whole days up to today, 1 to 31 of them.
	build := func(r *http.Request) (report.Report, bool) {
		if s.rep.Config == nil {
			return report.Report{}, false
		}
		days, _ := strconv.Atoi(r.URL.Query().Get("days"))
		if days < 1 || days > 31 {
			days = 7
		}
		from, to := report.Period(time.Now(), days)
		return report.Build(s.rep, from, to), true
	}
	mux.HandleFunc("GET /api/report", func(w http.ResponseWriter, r *http.Request) {
		rep, ok := build(r)
		if !ok {
			fail(w, 404, "Reports are not running.")
			return
		}
		send(w, map[string]any{"report": rep, "title": report.Title(rep), "text": report.Text(rep)})
	})
	mux.HandleFunc("GET /api/report.pdf", func(w http.ResponseWriter, r *http.Request) {
		rep, ok := build(r)
		if !ok {
			fail(w, 404, "Reports are not running.")
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", `attachment; filename="fanar-uptime-`+time.Unix(rep.To-1, 0).Format("2006-01-02")+`.pdf"`)
		w.Write(report.PDF(rep))
	})
	mux.HandleFunc("POST /api/report/send", func(w http.ResponseWriter, r *http.Request) {
		if s.week == nil {
			fail(w, 404, "Reports are not running.")
			return
		}
		if s.n != nil && !s.n.AnyOn() {
			fail(w, 400, "Turn on Telegram, Discord or email first. The report goes to the services that are on.")
			return
		}
		go s.week.Send(time.Now())
		send(w, "ok")
	})
}
