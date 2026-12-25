package core

import (
	"runtime/debug"
	"strings"
)

// Version is the app version. The release workflow checks that a tag
// matches it, so bump it with res/fanar.rc, res/fanar.manifest, README.md
// and CHANGELOG.md.
const Version = "1.16.0"

// Tag is set by the release workflow from the git tag it builds, with
// -ldflags "-X fanar/internal/core.Tag=v1.14.0". Other builds leave it empty.
var Tag string

// Build says which build is running, for the window: "v1.14.0" for a
// release built from its tag, or "1.14.0 dev (commit abc1234)" for any
// other build. The commit comes from the build information Go adds when it
// builds inside a git folder, so it is never typed by hand.
func Build() string {
	if Tag != "" && strings.TrimPrefix(Tag, "v") == Version {
		return "v" + Version
	}
	commit, dirty := "", false
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, s := range bi.Settings {
			switch s.Key {
			case "vcs.revision":
				commit = s.Value
			case "vcs.modified":
				dirty = s.Value == "true"
			}
		}
	}
	out := Version + " dev"
	if commit != "" {
		out += " (commit " + commit[:min(7, len(commit))]
		if dirty {
			out += ", with local changes"
		}
		out += ")"
	}
	return out
}
