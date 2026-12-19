package server

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"fanar/internal/core"
)

// A backdrop is a picture under a map: a country outline, a floor plan, a
// photo of a rack. It arrives as base64 in JSON (writes are JSON only), is
// decoded and drawn again from its pixels, so nothing but the picture is
// kept: no metadata, no hidden data after the image, no SVG script.

const (
	maxBackdropBytes = 6 << 20 // the file as uploaded
	maxBackdropSide  = 6000    // pixels
)

var mapIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)

func (s *Server) backdropPath(id, ext string) string {
	return filepath.Join(s.dir, "backdrops", id+"."+ext)
}

// cleanPicture decodes a PNG or JPEG and encodes it again. It refuses
// anything else, and pictures too large to hold in memory safely.
func cleanPicture(raw []byte) (out []byte, ext string, w, h int, err error) {
	cfg, kind, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || (kind != "png" && kind != "jpeg") {
		return nil, "", 0, 0, errors.New("Use a PNG or JPEG picture.")
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > maxBackdropSide || cfg.Height > maxBackdropSide {
		return nil, "", 0, 0, errors.New("The picture can be up to 6000 by 6000 pixels.")
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, "", 0, 0, errors.New("That picture could not be read.")
	}
	var b bytes.Buffer
	if kind == "png" {
		err, ext = png.Encode(&b, img), "png"
	} else {
		err, ext = jpeg.Encode(&b, img, &jpeg.Options{Quality: 88}), "jpg"
	}
	if err != nil {
		return nil, "", 0, 0, err
	}
	return b.Bytes(), ext, cfg.Width, cfg.Height, nil
}

func (s *Server) backdropRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/backdrop", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Map    string `json:"map"`
			Data   string `json:"data"` // base64, with or without a data: prefix
			Remove bool   `json:"remove"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBackdropBytes*4/3+4096)).Decode(&q) != nil || !mapIDRe.MatchString(q.Map) {
			fail(w, 400, "Fanar could not read that. A picture can be up to 6 MB.")
			return
		}
		if q.Remove {
			for _, ext := range []string{"png", "jpg"} {
				os.Remove(s.backdropPath(q.Map, ext))
			}
			send(w, "ok")
			return
		}
		if i := bytes.IndexByte([]byte(q.Data), ','); i >= 0 && i < 64 {
			q.Data = q.Data[i+1:]
		}
		raw, err := base64.StdEncoding.DecodeString(q.Data)
		if err != nil || len(raw) == 0 || len(raw) > maxBackdropBytes {
			fail(w, 400, "Use a PNG or JPEG picture of up to 6 MB.")
			return
		}
		out, ext, pw, ph, err := cleanPicture(raw)
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		if err := os.MkdirAll(filepath.Join(s.dir, "backdrops"), 0o700); err != nil {
			fail(w, 500, "Could not write to "+s.dir+".")
			return
		}
		for _, old := range []string{"png", "jpg"} {
			if old != ext {
				os.Remove(s.backdropPath(q.Map, old))
			}
		}
		if err := core.WriteAtomic(s.backdropPath(q.Map, ext), out); err != nil {
			fail(w, 500, "Could not write to "+s.dir+".")
			return
		}
		send(w, map[string]any{"ext": ext, "w": pw, "h": ph, "v": time.Now().UnixMilli()})
	})
	// GET /api/backdrop?map=ID&v=... (v only makes a new address per upload)
	mux.HandleFunc("GET /api/backdrop", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("map")
		if !mapIDRe.MatchString(id) {
			http.NotFound(w, r)
			return
		}
		for ext, typ := range map[string]string{"png": "image/png", "jpg": "image/jpeg"} {
			b, err := os.ReadFile(s.backdropPath(id, ext))
			if err != nil {
				continue
			}
			w.Header().Set("Content-Type", typ)
			w.Header().Set("Cache-Control", "private, max-age=86400")
			w.Write(b)
			return
		}
		http.NotFound(w, r)
	})
}
