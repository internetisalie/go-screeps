package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/bankai-tensei/gowaku/gowakutest"
	"github.com/bankai-tensei/gowaku/input"

	"go-screeps/internal/lua"
)

// showsPart is whether a label contains part.
func showsPart(tt *gowakutest.Tester, part string) bool {
	_, ok := tt.FindFunc(func(n *gowakutest.Node) bool { return strings.Contains(n.Label, part) })
	return ok
}

// openTitle opens the Checkpoints dialog from the world's title and waits for the map.
func openTitle(tt *gowakutest.Tester, title string) {
	tt.Tap(title)
	tt.Settle()
	tt.WaitUntil(func() bool { return !showsPart(tt, "Reading…") }, 10*time.Second)
	tt.Settle()
}

func savedWorlds(t *testing.T) (lua.SnapshotStore, []lua.SnapshotInfo) {
	t.Helper()
	store, err := lua.DefaultSnapshotStore()
	if err != nil {
		t.Fatal(err)
	}
	all, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	return store, all
}

// F5 and F9 keep and return to the open world's checkpoint without changing which world it is:
// F9 again returns to the same one, not to the automatic one going back made, and Save writes to
// the world's own save.
func TestCheckpointKeepsDocument(t *testing.T) {
	tt, tick, shows := viewerTester(t)
	tt.Key(input.KeyF9, 0)
	tt.Settle()
	if !shows("No checkpoint yet. Press F5 to add one.") {
		t.Fatalf("F9 with no checkpoint:\n%s", tt.Dump())
	}
	saveNewAs(tt, "Mine")
	tt.Key(input.KeyF5, 0)
	tt.Settle()
	kept := tick()
	for range 2 {
		step(tt, tick, 2)
		tt.Key(input.KeyF9, 0)
		tt.WaitUntil(func() bool { return tick() == kept }, 10*time.Second)
		tt.Settle()
		if !shows("Mine") || unsaved(tt) != "Went back to a checkpoint, unsaved" {
			t.Fatalf("F9 changed the document, or it counts as saved (%q):\n%s", unsaved(tt), tt.Dump())
		}
	}
	store, worlds := savedWorlds(t)
	if len(worlds) != 1 || store.CountCheckpoints(worlds[0].ID) != 3 {
		t.Fatalf("want one world with F5's checkpoint and two from before going back: %+v", worlds)
	}
	step(tt, tick, 1)
	tt.Tap("Save world")
	tt.Settle()
	if _, worlds := savedWorlds(t); len(worlds) != 1 || worlds[0].Tick != int64(kept+1) || unsaved(tt) != "" {
		t.Fatalf("Save did not write back to Mine (%q): %+v", unsaved(tt), worlds)
	}
}

// The Checkpoints dialog lists the checkpoints, adds one, goes back, which going back again
// undoes, and asks before it deletes.
func TestCheckpointsDialog(t *testing.T) {
	tt, tick, shows := viewerTester(t)
	first := tick()
	openTitle(tt, untitledWorld)
	if !shows("Checkpoints") || !shows("No checkpoints yet. F5 adds one.") {
		t.Fatalf("the title did not open an empty Checkpoints dialog:\n%s", tt.Dump())
	}
	tt.Key(input.KeyF5, 0)
	tt.Settle()
	own := fmt.Sprintf("Tick %d: Checkpoint", first)
	if !shows(own) || !shows(fmt.Sprintf("Go back to %d", first)) {
		t.Fatalf("F5 in the dialog did not add and pick a checkpoint:\n%s", tt.Dump())
	}
	tt.Tap("Close Checkpoints")
	tt.Settle()

	step(tt, tick, 3)
	openTitle(tt, untitledWorld)
	if !showsPart(tt, "3 ticks ago") || !shows("Bots") {
		t.Fatalf("the detail lacks its age or its bots:\n%s", tt.Dump())
	}
	tt.Tap(fmt.Sprintf("Go back to %d", first))
	tt.WaitUntil(func() bool { return tick() == first }, 10*time.Second)
	tt.Settle()

	openTitle(tt, untitledWorld)
	undo := fmt.Sprintf("Tick %d: Before going back to %d", first+3, first)
	tt.Tap(undo)
	tt.Settle()
	if !showsPart(tt, "3 ticks ahead") {
		t.Fatalf("the checkpoint before going back is not ahead:\n%s", tt.Dump())
	}
	tt.Tap(fmt.Sprintf("Go back to %d", first+3))
	tt.WaitUntil(func() bool { return tick() == first+3 }, 10*time.Second)
	tt.Settle()

	openTitle(tt, untitledWorld)
	tt.Tap(own)
	tt.Settle()
	tt.Tap("Delete")
	tt.Settle()
	if !shows(fmt.Sprintf("Delete the checkpoint at tick %d? This can't be undone.", first)) || !cancelFocused(tt) {
		t.Fatalf("Delete did not ask first:\n%s", tt.Dump())
	}
	tt.Tap("Delete")
	tt.Settle()
	if shows(own) || !shows(undo) {
		t.Fatalf("Delete did not delete just the one picked:\n%s", tt.Dump())
	}
}

// Open as new world asks to save and opens an Untitled world with no checkpoints; those of the
// saved world stay with it, shown in Open World and deleted with it.
func TestCheckpointAsNewWorld(t *testing.T) {
	tt, tick, shows := viewerTester(t)
	tt.Key(input.KeyF5, 0) // Untitled's checkpoint moves to the save
	tt.Settle()
	saveNewAs(tt, "Mine")
	kept := tick()
	step(tt, tick, 1)
	openTitle(tt, "Mine")
	tt.Tap("Open as new world")
	tt.Settle()
	if !shows(fmt.Sprintf("Save changes to Mine before opening tick %d as a new world?", kept)) {
		t.Fatalf("Open as new world did not ask to save:\n%s", tt.Dump())
	}
	tt.Tap("Don't Save")
	tt.WaitUntil(func() bool { return tick() == kept }, 10*time.Second)
	tt.Settle()
	openTitle(tt, untitledWorld)
	if !shows("No checkpoints yet. F5 adds one.") {
		t.Fatalf("the new world has checkpoints:\n%s", tt.Dump())
	}
	tt.Tap("Close Checkpoints")
	tt.Settle()

	store, worlds := savedWorlds(t)
	tt.Tap("Open world")
	tt.Settle()
	if !showsPart(tt, "1 checkpoint") {
		t.Fatalf("Open World does not count Mine's checkpoint:\n%s", tt.Dump())
	}
	tt.Tap("Delete")
	tt.Settle()
	if !shows("Delete Mine and its checkpoint? This can't be undone.") {
		t.Fatalf("Delete does not say the checkpoint goes too:\n%s", tt.Dump())
	}
	tt.Tap("Delete")
	tt.Settle()
	if n := store.CountCheckpoints(worlds[0].ID); n != 0 {
		t.Fatalf("%d checkpoints outlive their world", n)
	}
}

// Going back branches: what follows comes from the checkpoint gone back to, also after the world
// is opened again from its save.
func TestCheckpointsBranch(t *testing.T) {
	tt, tick, _ := viewerTester(t)
	saveNewAs(tt, "Mine")
	tt.Key(input.KeyF5, 0)
	tt.Settle()
	kept := tick()
	step(tt, tick, 2)
	tt.Key(input.KeyF9, 0)
	tt.WaitUntil(func() bool { return tick() == kept }, 10*time.Second)
	tt.Settle()
	step(tt, tick, 1)
	tt.Tap("Save world")
	tt.Settle()
	tt.Key(input.KeyF5, 0)
	tt.Settle()
	tt.Tap("Open world")
	tt.Settle()
	tt.Tap("Open")
	tt.Settle()
	step(tt, tick, 1)
	tt.Key(input.KeyF5, 0)
	tt.Settle()

	store, worlds := savedWorlds(t)
	c, err := store.Checkpoints(worlds[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	all, err := c.List()
	if err != nil || len(all) != 4 {
		t.Fatalf("want three checkpoints and the one before going back: %+v, %v", all, err)
	}
	first := all[3].ID
	for i, p := range all[:3] {
		if len(p.Ancestors) != 1 || p.Ancestors[0] != first {
			t.Errorf("checkpoint %d at tick %d came from %v, want only %s", i, p.Tick, p.Ancestors, first)
		}
	}
}
