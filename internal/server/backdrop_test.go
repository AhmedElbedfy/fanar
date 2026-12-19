package server

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
)

func TestBackdrop(t *testing.T) {
	o := newOffice(t)
	ad := o.admin()
	ad.want(200, "POST", "/api/users", `{"name":"junior","role":"viewer","password":"`+userPW+`"}`)
	ju := o.browser()
	ju.want(200, "POST", "/api/login", `{"name":"junior","password":"`+userPW+`"}`)

	img := image.NewRGBA(image.Rect(0, 0, 40, 30))
	img.Set(3, 3, color.RGBA{200, 0, 0, 255})
	var b bytes.Buffer
	png.Encode(&b, img)
	// Data after the picture is dropped, since the picture is drawn again.
	raw := append(b.Bytes(), []byte("<script>alert(1)</script>")...)
	body := `{"map":"main","data":"data:image/png;base64,` + base64.StdEncoding.EncodeToString(raw) + `"}`

	ju.want(403, "POST", "/api/backdrop", body)
	w := ad.want(200, "POST", "/api/backdrop", body)
	if !strings.Contains(w.Body.String(), `"ext":"png"`) || !strings.Contains(w.Body.String(), `"w":40`) {
		t.Fatalf("upload: %s", w.Body)
	}
	got := ju.want(200, "GET", "/api/backdrop?map=main", "")
	if got.Header().Get("Content-Type") != "image/png" || strings.Contains(got.Body.String(), "script") {
		t.Errorf("served %q, %d bytes", got.Header().Get("Content-Type"), got.Body.Len())
	}
	if _, err := png.Decode(got.Body); err != nil {
		t.Errorf("not a picture: %v", err)
	}

	for _, bad := range []string{
		`{"map":"main","data":"` + base64.StdEncoding.EncodeToString([]byte("<svg onload=alert(1)>")) + `"}`,
		`{"map":"../x","data":"` + base64.StdEncoding.EncodeToString(b.Bytes()) + `"}`,
		`{"map":"main","data":"not base64!"}`,
	} {
		ad.want(400, "POST", "/api/backdrop", bad)
	}
	ju.want(404, "GET", "/api/backdrop?map=..%2Fusers", "")

	ad.want(200, "POST", "/api/backdrop", `{"map":"main","remove":true}`)
	ju.want(404, "GET", "/api/backdrop?map=main", "")
}
