package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bankai-tensei/gowaku/gowakutest"
)

// A save that cannot be read is moved aside, not left for the first autosave
// to overwrite, and the problem is reported for the viewer to show.
func TestRestoreSavedWorldMovesBadSaveAside(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "world_state.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	var warnings []string
	warn := func(f string, a ...any) { warnings = append(warnings, fmt.Sprintf(f, a...)) }

	world, save := restoreSavedWorld(false, path, warn)
	if world == nil || save != nil {
		t.Fatalf("restoreSavedWorld = %v, %v; want a fresh world and no save", world, save)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("unreadable save still at %q (err %v)", path, err)
	}
	bad, _ := filepath.Glob(path + ".bad-*")
	if len(bad) != 1 {
		t.Fatalf("moved-aside saves = %v, want one", bad)
	}
	if data, _ := os.ReadFile(bad[0]); string(data) != "{not json" {
		t.Errorf("moved-aside save holds %q", data)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], bad[0]) {
		t.Errorf("warnings = %q, want one naming %q", warnings, bad[0])
	}

	// No save at all is a normal first launch, not a problem.
	warnings = nil
	if _, save := restoreSavedWorld(false, path, warn); save != nil || warnings != nil {
		t.Errorf("missing save: save %v, warnings %q", save, warnings)
	}
}

// Launch warnings show above the page until dismissed.
func TestLaunchWarningBanner(t *testing.T) {
	msg := `could not read save "w.json": boom; moved it to "w.json.bad-1" and started a new world`
	tt := gowakutest.New(t, failureBanners{warnings: []string{msg}},
		gowakutest.Options{Fonts: testFonts, Width: 1100, Height: 300, Theme: viewerTheme(), Dark: true})
	if _, ok := tt.Find(msg); !ok {
		t.Fatalf("warning not shown:\n%s", tt.Dump())
	}
	tt.Tap("Copy")
	if got := tt.Clipboard(); got != msg {
		t.Errorf("Copy = %q", got)
	}
	tt.Tap("Dismiss")
	if _, ok := tt.Find(msg); ok {
		t.Errorf("warning shows after Dismiss:\n%s", tt.Dump())
	}
}
