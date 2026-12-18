package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/bankai-tensei/gowaku/gowakutest"
	"github.com/bankai-tensei/gowaku/input"
)

// step runs n ticks of the paused viewer and waits for them.
func step(tt *gowakutest.Tester, tick func() int, n int) {
	want := tick() + n
	for range n {
		tt.Tap("Step +1 tick (.)")
		tt.Settle()
	}
	tt.WaitUntil(func() bool { return tick() >= want }, 10*time.Second)
	tt.Settle()
}

// unsaved is the top bar's count of unsaved ticks, "" when there are none.
func unsaved(tt *gowakutest.Tester) string {
	n, ok := tt.FindFunc(func(n *gowakutest.Node) bool { return strings.HasSuffix(n.Label, "unsaved") })
	if !ok {
		return ""
	}
	return n.Label
}

// nameAs types name into the Save As or Rename field.
func nameAs(tt *gowakutest.Tester, name string) {
	tt.Tap("World name")
	tt.Key(input.KeyA, input.ModControl)
	tt.Type(name)
	tt.Settle()
}

// The world is a document: a new one is Untitled with its ticks unsaved; Save asks its name the
// first time and then writes back.
func TestWorldAsDocument(t *testing.T) {
	tt, tick, shows := viewerTester(t)
	if !shows(untitledWorld) || unsaved(tt) == "" {
		t.Fatalf("a new world is not Untitled with unsaved ticks:\n%s", tt.Dump())
	}

	tt.Tap("Save world")
	tt.Settle()
	if _, named := tt.FindFunc(func(n *gowakutest.Node) bool { return n.Label == "World name" && n.Value == untitledWorld }); !shows("Save World As") || !named {
		t.Fatalf("Save of an Untitled world did not ask its name:\n%s", tt.Dump())
	}
	nameAs(tt, "First")
	tt.Tap("Save")
	tt.Settle()
	if shows("Save World As") || !shows("First") || unsaved(tt) != "" {
		t.Fatalf("Save As did not make the world First, all saved (%q):\n%s", unsaved(tt), tt.Dump())
	}

	step(tt, tick, 3)
	if got := unsaved(tt); got != "3 ticks unsaved" {
		t.Fatalf("after three ticks: %q", got)
	}
	tt.Tap("Save world")
	tt.Settle()
	if shows("Save World As") || unsaved(tt) != "" {
		t.Fatalf("Save did not write First back without asking (%q):\n%s", unsaved(tt), tt.Dump())
	}
}

// Open asks to save unsaved ticks, where Cancel keeps the world and Don't Save opens the saved
// one; renaming the world's own snapshot renames the world.
func TestOpenAsksToSave(t *testing.T) {
	tt, tick, shows := viewerTester(t)
	tt.Tap("Save world")
	tt.Settle()
	nameAs(tt, "First")
	tt.Tap("Save")
	tt.Settle()
	saved := tick()

	step(tt, tick, 2)
	tt.Tap("Open world")
	tt.Settle()
	tt.WaitUntil(func() bool { return !shows("Reading…") }, 10*time.Second)
	tt.Settle()
	if !shows("Open World") || !shows("Bots") || !shows("Quicksave") {
		t.Fatalf("Open World does not show First's map and bots, and the quick slot:\n%s", tt.Dump())
	}
	tt.Tap("Open")
	tt.Settle()
	if !shows("Save changes to First before opening First?") || !shows("2 ticks since it was saved.") || !cancelFocused(tt) || shows("Open World") {
		t.Fatalf("Open did not close and ask to save the two ticks, Cancel focused:\n%s", tt.Dump())
	}
	tt.Tap("Cancel")
	tt.Settle()
	if tick() != saved+2 || unsaved(tt) != "2 ticks unsaved" {
		t.Fatalf("Cancel changed the world: tick %d, %q", tick(), unsaved(tt))
	}

	tt.Tap("Open world")
	tt.Settle()
	tt.Tap("Open")
	tt.Settle()
	tt.Tap("Don't Save")
	tt.WaitUntil(func() bool { return tick() == saved }, 10*time.Second)
	tt.Settle()
	if unsaved(tt) != "" || !shows("First") {
		t.Fatalf("Don't Save did not open First as saved (%q):\n%s", unsaved(tt), tt.Dump())
	}

	tt.Tap("Open world")
	tt.Settle()
	tt.Tap("Rename")
	tt.Settle()
	nameAs(tt, "Renamed")
	tt.Key(input.KeyEnter, 0)
	tt.Settle()
	tt.Tap("Close Open World")
	tt.Settle()
	if !shows("Renamed") || shows("First") {
		t.Fatalf("renaming the world's snapshot did not rename the world:\n%s", tt.Dump())
	}
}

// Delete in Open World asks first, with Cancel focused; deleting the world's own snapshot makes
// it Untitled again.
func TestOpenWorldDeleteAsksFirst(t *testing.T) {
	tt, _, shows := viewerTester(t)
	tt.Tap("Save world")
	tt.Settle()
	nameAs(tt, "Doomed")
	tt.Tap("Save")
	tt.Settle()
	tt.Tap("Open world")
	tt.Settle()
	tt.Tap("Delete")
	tt.Settle()
	if !shows("Delete Doomed? This can't be undone.") || !cancelFocused(tt) {
		t.Fatalf("Delete did not ask first:\n%s", tt.Dump())
	}
	tt.Tap("Delete")
	tt.Settle()
	if !shows("No saved worlds yet. Save As… names this one.") {
		t.Fatalf("Doomed was not deleted:\n%s", tt.Dump())
	}
	tt.Tap("Close Open World")
	tt.Settle()
	if !shows(untitledWorld) {
		t.Fatalf("the world of a deleted snapshot is not Untitled:\n%s", tt.Dump())
	}
}

// Quickload of an Untitled world with unsaved ticks asks, offering Save…, which names the world
// first and then quickloads; Save As offers the name already taken to replace.
func TestQuickloadSavesUntitledFirst(t *testing.T) {
	tt, tick, shows := viewerTester(t)
	tt.Key(input.KeyF5, 0)
	tt.Settle()
	quick := tick()
	step(tt, tick, 2)
	tt.Key(input.KeyF9, 0)
	tt.Settle()
	if !shows("Save changes to Untitled world before opening Quicksave?") || !shows("It has never been saved.") || !shows("Save…") {
		t.Fatalf("F9 did not ask to save the Untitled world:\n%s", tt.Dump())
	}
	tt.Tap("Save…")
	tt.Settle()
	if !shows("Save World As") {
		t.Fatalf("Save… did not ask the world's name:\n%s", tt.Dump())
	}
	nameAs(tt, "Kept")
	tt.Tap("Save")
	tt.WaitUntil(func() bool { return tick() == quick }, 10*time.Second)
	tt.Settle()
	if !shows("Quicksave") || unsaved(tt) != "" {
		t.Fatalf("Save… did not save Kept and then quickload (%q):\n%s", unsaved(tt), tt.Dump())
	}

	tt.Tap("Save options")
	tt.Settle()
	tt.Tap("Save As…")
	tt.Settle()
	tt.Tap("Kept")
	tt.Settle()
	tt.Tap("Save")
	tt.Settle()
	if !shows("Kept already exists. Save replaces it.") || !shows("Replace") {
		t.Fatalf("Save As over Kept did not ask to replace it:\n%s", tt.Dump())
	}
}
