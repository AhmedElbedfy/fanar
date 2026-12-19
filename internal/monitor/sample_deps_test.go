package monitor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"fanar/internal/core"
)

// The sample map must also behave as drawn.

// With the head office firewall down, the branches behind it are unreachable,
// not down. The camera hangs off an unmanaged switch with no address, so it
// follows the core switch above it.
func TestSampleDependencies(t *testing.T) {
	w := newWorld(loadSampleMap(t))
	w.run(2 * time.Minute)
	for id, r := range w.e.devs {
		if r.checkable() {
			w.want(t, id, stUp)
		}
	}
	w.alive = func(id string, _ time.Time) bool { return id == "isp" }
	w.run(3 * time.Minute)
	w.want(t, "fw", stDown)
	for _, id := range []string{"core", "srv", "prn", "ap", "cam", "b1r", "b1p", "b2r", "b2c"} {
		w.want(t, id, stUnreach)
	}
	if a := alertKinds(w.e); a[stDown] != 1 || len(w.e.alerts) != 1 {
		t.Errorf("want one alert for the firewall, got %v", a)
	}
	w.alive = func(id string, _ time.Time) bool { return id != "core" && id != "cam" }
	w.run(3 * time.Minute)
	w.want(t, "fw", stUp)
	w.want(t, "core", stDown)
	w.want(t, "cam", stUnreach)
	w.want(t, "b1p", stUp)
}

func loadSampleMap(t *testing.T) *core.Config {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "examples", "fanar.sample.json"))
	if err != nil {
		t.Fatal(err)
	}
	c := core.DefaultConfig()
	if err := json.Unmarshal(b, c); err != nil {
		t.Fatal(err)
	}
	return c
}
