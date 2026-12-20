package ui

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// Every file the window asks for must be inside the exe: the page's links
// and scripts, the modules' imports, and the fonts the styles use.
func TestEveryFileIsEmbedded(t *testing.T) {
	refs := map[string]string{}
	add := func(from string, re *regexp.Regexp) {
		b, err := fs.ReadFile(Files, from)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range re.FindAllStringSubmatch(string(b), -1) {
			if !strings.Contains(m[1], ":") {
				refs[strings.TrimPrefix(m[1], "./")] = from
			}
		}
	}
	add("index.html", regexp.MustCompile(`(?:src|href)="([^"#]+)"`))
	js, _ := fs.Glob(Files, "*.js")
	if len(js) < 5 {
		t.Fatalf("only %d scripts embedded", len(js))
	}
	for _, f := range js {
		add(f, regexp.MustCompile(`from '([^']+)'`))
	}
	add("style.css", regexp.MustCompile(`url\(([^)'"]+)\)`))
	for ref, from := range refs {
		if _, err := fs.Stat(Files, ref); err != nil {
			t.Errorf("%s asks for %s, which is not embedded", from, ref)
		}
	}
	if len(refs) < 8 {
		t.Errorf("found only %d references, the patterns may be wrong: %v", len(refs), refs)
	}
}

// The read-only Cisco login for configuration backups must apply its access
// list to the SSH lines. Without access-class the list does nothing, and any
// address that reaches the switch can try the login.
func TestCiscoBackupLoginLimitsSSH(t *testing.T) {
	b, err := fs.ReadFile(Files, "backup.js")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, want := range []string{`ip access-list standard FANAR-SSH`, `line vty 0 15\n access-class FANAR-SSH in`} {
		if !strings.Contains(s, want) {
			t.Errorf("backup.js lacks %q", want)
		}
	}
}
