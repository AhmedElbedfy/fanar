package incident

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNotes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "incidents.json")
	s := Open(path)
	start := time.Now().Add(-time.Hour).Unix()
	if _, err := s.Add("br7", "Branch 7", start, "mona", "", ""); err == nil {
		t.Error("an empty note was kept")
	}
	if _, err := s.Add("../x", "x", start, "mona", "text", ""); err == nil {
		t.Error("a bad device id was kept")
	}
	if _, err := s.Add("br7", "Branch 7", start, "mona", "text", "aliens"); err == nil {
		t.Error("an unknown cause was kept")
	}
	o, err := s.Add("br7", "Branch 7", start, "mona", "Power cut at the mall.\r\nUPS lasted 20 minutes.\x07", "power")
	if err != nil {
		t.Fatal(err)
	}
	if len(o.Notes) != 1 || strings.Contains(o.Notes[0].Text, "\r") || strings.Contains(o.Notes[0].Text, "\x07") || !strings.Contains(o.Notes[0].Text, "\n") || o.Cause() != "power" {
		t.Errorf("note: %+v", o)
	}
	s.Add("br7", "Branch 7", start, "sameh", "Called the mall; power back 11:40.", "")
	// After a restart.
	s2 := Open(path)
	got, ok := s2.Get("br7", start)
	if !ok || len(got.Notes) != 2 || got.Cause() != "power" {
		t.Fatalf("after a restart: %+v", got)
	}
	if err := s2.Remove("br7", start, got.Notes[0].ID, "sameh", false); err == nil {
		t.Error("someone deleted another person's note")
	}
	if err := s2.Remove("br7", start, got.Notes[0].ID, "sameh", true); err != nil {
		t.Errorf("admin delete: %v", err)
	}
	if l := s2.List("", start-10); len(l) != 1 || len(l[0].Notes) != 1 {
		t.Errorf("list: %+v", l)
	}
	if l := s2.List("other", 0); len(l) != 0 {
		t.Errorf("list for another device: %+v", l)
	}
}
