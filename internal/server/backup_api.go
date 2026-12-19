package server

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"fanar/internal/audit"
	"fanar/internal/backup"
)

// Configuration backups. Every route here is admin-only: none is listed in
// routes, so the guard refuses everyone else. The text is shown with
// secrets masked; only Download gives the file as the device printed it,
// and that is written to the audit log.
func (s *Server) backupRoutes(mux *http.ServeMux) {
	off := func(w http.ResponseWriter) bool {
		if s.bak == nil {
			msg := "Configuration backups are off."
			if s.bakErr != "" {
				msg = "Configuration backups are off: " + s.bakErr
			}
			fail(w, 503, msg)
			return true
		}
		return false
	}
	read := func(w http.ResponseWriter, r *http.Request, n int64, v any) bool {
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, n)).Decode(v) != nil {
			fail(w, 400, "Fanar could not read that.")
			return false
		}
		return true
	}
	ok := func(w http.ResponseWriter, err error) {
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		send(w, s.bak.View())
	}
	mux.HandleFunc("GET /api/backup", func(w http.ResponseWriter, r *http.Request) {
		if off(w) {
			return
		}
		send(w, s.bak.View())
	})
	mux.HandleFunc("PUT /api/backup/login", func(w http.ResponseWriter, r *http.Request) {
		var q backup.LoginChange
		if off(w) || !read(w, r, 4096, &q) {
			return
		}
		ok(w, s.bak.SetLogin(q))
	})
	mux.HandleFunc("PUT /api/backup/device", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			ID string `json:"id"`
			backup.DevConf
		}
		if off(w) || !read(w, r, 4096, &q) {
			return
		}
		ok(w, s.bak.SetDevice(q.ID, q.DevConf))
	})
	one := func(w http.ResponseWriter, r *http.Request) (string, bool) {
		var q struct {
			ID string `json:"id"`
		}
		if off(w) || !read(w, r, 1024, &q) {
			return "", false
		}
		return q.ID, true
	}
	mux.HandleFunc("POST /api/backup/run", func(w http.ResponseWriter, r *http.Request) {
		id, good := one(w, r)
		if !good {
			return
		}
		go s.bak.Run(id, true)             // an admin's press may save a new device's SSH key
		time.Sleep(150 * time.Millisecond) // so the view shows it running
		send(w, s.bak.View())
	})
	mux.HandleFunc("POST /api/backup/trust", func(w http.ResponseWriter, r *http.Request) {
		if id, good := one(w, r); good {
			ok(w, s.bak.Trust(id))
		}
	})
	mux.HandleFunc("POST /api/backup/forget", func(w http.ResponseWriter, r *http.Request) {
		if id, good := one(w, r); good {
			ok(w, s.bak.Forget(id))
		}
	})
	mux.HandleFunc("GET /api/backup/versions", func(w http.ResponseWriter, r *http.Request) {
		if off(w) {
			return
		}
		v, err := s.bak.Versions(r.URL.Query().Get("id"))
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		send(w, v)
	})
	at := func(r *http.Request, k string) int64 {
		t, _ := strconv.ParseInt(r.URL.Query().Get(k), 10, 64)
		return t
	}
	mux.HandleFunc("GET /api/backup/text", func(w http.ResponseWriter, r *http.Request) {
		if off(w) {
			return
		}
		t, err := s.bak.Text(r.URL.Query().Get("id"), at(r, "t"), false)
		if err != nil {
			fail(w, 404, err.Error())
			return
		}
		send(w, map[string]string{"text": t})
	})
	mux.HandleFunc("GET /api/backup/diff", func(w http.ResponseWriter, r *http.Request) {
		if off(w) {
			return
		}
		d, err := s.bak.Compare(r.URL.Query().Get("id"), at(r, "a"), at(r, "b"))
		if err != nil {
			fail(w, 404, err.Error())
			return
		}
		send(w, d)
	})
	mux.HandleFunc("GET /api/backup/raw", func(w http.ResponseWriter, r *http.Request) {
		if off(w) {
			return
		}
		id, t := r.URL.Query().Get("id"), at(r, "t")
		text, err := s.bak.Text(id, t, true)
		if err != nil {
			fail(w, 404, err.Error())
			return
		}
		who := "you"
		if me, ok := meOf(r); ok {
			who = me.Name
		}
		s.audit.Add(audit.Entry{User: who, IP: clientIP(r).String(), Action: "backup-download", OK: true, Detail: id + " " + time.Unix(t, 0).Format("2006-01-02 15:04")})
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="`+id+"-"+time.Unix(t, 0).Format("2006-01-02-1504")+`.conf"`)
		w.Write([]byte(text))
	})
}
