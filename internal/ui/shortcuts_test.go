package ui

import (
	"testing"

	"github.com/bankai-tensei/gowaku/gowakutest"
	"github.com/bankai-tensei/gowaku/input"
	"github.com/bankai-tensei/gowaku/semantics"
)

// A label only each toolbar page shows, in toolbar order.
var pageMarkers = []string{
	"▾ Events", "Jump to Room", "Finances · Hivemind", "Manufacturing · Hivemind", "Market energy",
	"CPU & Bucket Profiler (Hivemind)", "Logs · Hivemind", "Lua console",
}

// Ctrl+1 to Ctrl+8 open the toolbar's pages by position, from any page.
func TestCtrlDigitOpensPages(t *testing.T) {
	if len(pageMarkers) != len(toolbarPages) {
		t.Fatalf("%d markers for %d pages", len(pageMarkers), len(toolbarPages))
	}
	tt, _, shows := viewerTester(t)
	for i := len(toolbarPages) - 1; i >= 0; i-- {
		tt.Key(input.Key1+input.KeyCode(i), input.ModControl)
		tt.Settle()
		if !shows(pageMarkers[i]) {
			t.Errorf("Ctrl+%d did not open %s", i+1, pageInfo[toolbarPages[i]].name)
		}
		if i+1 < len(pageMarkers) && shows(pageMarkers[i+1]) {
			t.Errorf("Ctrl+%d left %s open", i+1, pageInfo[toolbarPages[i+1]].name)
		}
	}
}

// Space plays and pauses from a page other than World, but not while a text field has the focus;
// Alt+digit picks the speed.
func TestSpaceAndAltDigitWorkOnEveryPage(t *testing.T) {
	tt, _, _ := viewerTester(t)
	tt.Tap("Colonies") // a click leaves no button holding Space
	tt.Settle()
	// paused is whether the top bar's Pause segment is the selected one.
	paused := func() bool {
		n, ok := tt.Find("Pause (Space)")
		return ok && n.State&semantics.Selected != 0
	}
	if !paused() {
		t.Fatal("the viewer is not paused")
	}
	tt.Key(input.KeySpace, 0)
	tt.Settle()
	if paused() {
		t.Error("Space on Colonies did not play")
	}
	tt.Key(input.KeySpace, 0)
	tt.Settle()
	if !paused() {
		t.Error("Space on Colonies did not pause")
	}

	tt.Key(input.Key8, input.ModControl) // Console
	tt.Settle()
	tt.Tap("Lua console")
	tt.Settle()
	tt.Key(input.KeySpace, 0)
	tt.Settle()
	if !paused() {
		t.Error("Space typed in the Lua console played the game")
	}

	speedShown := func(label string) bool {
		_, ok := tt.FindFunc(func(n *gowakutest.Node) bool { return n.Label == label+" ▾" })
		return ok
	}
	for i := len(localSpeeds) - 1; i >= 0; i-- {
		tt.Key(input.Key1+input.KeyCode(i), input.ModAlt)
		tt.Settle()
		if !speedShown(localSpeeds[i].label) {
			t.Errorf("Alt+%d: speed is not %s", i+1, localSpeeds[i].label)
		}
	}
}
