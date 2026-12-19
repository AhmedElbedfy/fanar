package core

import (
	"strings"
	"testing"
)

func TestBuild(t *testing.T) {
	old := Tag
	defer func() { Tag = old }()
	Tag = "v" + Version
	if Build() != "v"+Version {
		t.Fatal(Build())
	}
	for _, tag := range []string{"", "v0.0.1", "nightly"} {
		Tag = tag
		if b := Build(); !strings.HasPrefix(b, Version+" dev") {
			t.Fatalf("tag %q: %s", tag, b)
		}
	}
}
