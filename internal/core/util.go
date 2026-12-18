package core

import (
	"os"
	"strconv"
	"strings"
	"time"
)

func Itoa(n int) string { return strconv.Itoa(n) }

func Span(sec int64) string {
	switch {
	case sec < 60:
		return strconv.FormatInt(sec, 10) + " s"
	case sec < 3600:
		return strconv.FormatInt(sec/60, 10) + " min"
	case sec < 86400:
		return strconv.FormatInt(sec/3600, 10) + " h " + strconv.FormatInt(sec%3600/60, 10) + " min"
	}
	return strconv.FormatInt(sec/86400, 10) + " d " + strconv.FormatInt(sec%86400/3600, 10) + " h"
}

func WriteAtomic(path string, b []byte) error {
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	// An antivirus scan can hold the old file open for a moment on Windows.
	for i := 0; ; i++ {
		if err = os.Rename(tmp, path); err == nil || i == 5 {
			return err
		}
		time.Sleep(time.Duration(50*(i+1)) * time.Millisecond)
	}
}

func CutRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

func clampInt(v, lo, hi, def int) int {
	if v == 0 {
		return def
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func Cut(s string, n int) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

func Scrub(s, secret string) string {
	if secret != "" {
		s = strings.ReplaceAll(s, secret, "•••")
	}
	return s
}

func Tail4(s string) string {
	if len(s) < 12 {
		return ""
	}
	return s[len(s)-4:]
}
