package server

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"fanar/internal/audit"
	"fanar/internal/core"
	"fanar/internal/snapshot"
)

// Backup and restore of Fanar itself. Admins only: neither route is listed
// in routes. Both are written to the audit log with who and from where; the
// passphrase is never logged or kept.
func (s *Server) snapshotRoutes(mux *http.ServeMux) {
	who := func(r *http.Request) string {
		if me, ok := meOf(r); ok {
			return me.Name
		}
		return "you"
	}
	uid := func(r *http.Request) string {
		me, _ := meOf(r)
		return me.ID
	}
	mux.HandleFunc("POST /api/snapshot/export", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Passphrase string `json:"passphrase"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q) != nil {
			fail(w, 400, "Fanar could not read that.")
			return
		}
		if s.saveAll != nil {
			s.saveAll() // the history in memory goes to disk first
		}
		var b bytes.Buffer
		man, err := snapshot.Export(s.dir, q.Passphrase, core.Version, &b)
		if err != nil {
			s.audit.Add(audit.Entry{User: who(r), IP: clientIP(r).String(), UID: uid(r), Action: "fanar-export", Detail: err.Error()})
			fail(w, 400, err.Error())
			return
		}
		s.audit.Add(audit.Entry{User: who(r), IP: clientIP(r).String(), UID: uid(r), Action: "fanar-export", OK: true,
			Detail: strconv.Itoa(man.Files) + " files, " + strconv.FormatInt(man.Bytes>>10, 10) + " KB"})
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", `attachment; filename="fanar-backup-`+time.Now().Format("2006-01-02-1504")+`.fanarbak"`)
		w.Write(b.Bytes())
	})
	mux.HandleFunc("POST /api/snapshot/restore", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Passphrase string `json:"passphrase"`
			Data       string `json:"data"` // the file, base64
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, snapshot.MaxBytes/3*4+(1<<20))).Decode(&q) != nil {
			fail(w, 400, "Fanar could not read that. A backup can be up to 256 MB.")
			return
		}
		if i := strings.IndexByte(q.Data, ','); i >= 0 && i < 80 {
			q.Data = q.Data[i+1:]
		}
		raw, err := base64.StdEncoding.DecodeString(q.Data)
		if err != nil {
			fail(w, 400, "That is not a Fanar backup file.")
			return
		}
		deny := func(msg string) {
			s.audit.Add(audit.Entry{User: who(r), UID: uid(r), IP: clientIP(r).String(), Action: "fanar-restore", Detail: msg})
			fail(w, 400, msg)
		}
		// Wrong passphrases count like wrong passwords, per admin.
		guard := "restore:" + uid(r)
		if s.auth != nil {
			if err := s.auth.Guard(guard); err != nil {
				deny(err.Error())
				return
			}
		}
		bk, err := snapshot.Open(raw, q.Passphrase)
		if err != nil {
			if errors.Is(err, snapshot.ErrWrongPassphrase) && s.auth != nil && s.auth.GuardFail(guard) {
				p, _ := s.auth.LockPolicy(nil)
				s.audit.Add(audit.Entry{User: who(r), UID: uid(r), IP: clientIP(r).String(), Action: "locked", Detail: fmt.Sprintf("restore refused for %d minutes after %d wrong passphrases", p.LockMinutes, p.MaxFails)})
			}
			deny(err.Error())
			return
		}
		if s.auth != nil {
			s.auth.GuardOK(guard)
		}
		// In server mode a backup without accounts would leave nobody able
		// to sign in, so it is refused.
		if s.mode == Remote && (!bk.Has("users.json") || !bk.HasAdmin()) {
			deny("This backup has no admin account (it was made in PC mode, or before accounts). Restoring it would leave nobody able to sign in.")
			return
		}
		if err := bk.Stage(s.dir); err != nil {
			deny("Could not write the restore: " + err.Error())
			return
		}
		m := bk.Manifest
		s.audit.Add(audit.Entry{User: who(r), UID: uid(r), IP: clientIP(r).String(), Action: "fanar-restore", OK: true,
			Detail: "backup of " + time.Unix(m.Made, 0).Format("2006-01-02 15:04") + " from " + core.Cut(m.Host, 40) + ", Fanar " + core.Cut(m.App, 20) + ", " + strconv.Itoa(m.Files) + " files; applied at the next start"})
		send(w, map[string]any{"made": m.Made, "app": m.App, "host": m.Host, "files": m.Files, "unsealed": m.Unsealed, "restart": s.restart != nil})
		if s.restart != nil {
			go func() { time.Sleep(1500 * time.Millisecond); s.restart() }()
		}
	})
}
