package ui

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"go-screeps/internal/engine"
	"go-screeps/internal/lua"

	"github.com/bankai-tensei/gowaku/gowakutest"
	"github.com/bankai-tensei/gowaku/semantics"
)

// The Colonies pane runs on its own, as a user drives it: picking a colony,
// bookmarking, the event filter and Jump to Room act on the model the viewer
// keeps between pages, and leaving the page goes through the viewer.
func TestColoniesPane(t *testing.T) {
	runner := newColoniesRunner(t)
	defer runner.Close()
	var m coloniesModel
	var opened string
	saves := 0
	pane := func() coloniesPane {
		return coloniesPane{
			model: &m, runner: runner, room: "W1N1",
			open: func(room string) { opened = room }, openTile: func(string, int, int) {}, saved: func() { saves++ },
		}
	}
	opts := gowakutest.Options{Fonts: testFonts, Width: 1400, Height: 800, Theme: viewerTheme(), Dark: true}
	tt := gowakutest.New(t, pane(), opts)
	if m.selectedColony != "W1N1" {
		t.Fatalf("first colony %q:\n%s", m.selectedColony, tt.Dump())
	}

	tt.Tap("Bookmark W1N1")
	if !slices.Equal(m.bookmarks, []string{"W1N1"}) || saves != 1 {
		t.Errorf("bookmark: %v, saved %d times", m.bookmarks, saves)
	}
	if _, ok := tt.Find("Unpin W1N1"); !ok {
		t.Errorf("no Unpin W1N1:\n%s", tt.Dump())
	}

	tt.Tap("Select W2N1")
	if m.selectedColony != "W2N1" || m.sectorFocus != "W2N1" {
		t.Errorf("sector tile: colony %q, focus %q", m.selectedColony, m.sectorFocus)
	}
	tt.Tap("Open W2N1 in World")
	if opened != "W2N1" {
		t.Errorf("opened %q", opened)
	}

	tt.Tap("Show Combat events")
	if m.eventFilter != "combat" {
		t.Errorf("event filter %q", m.eventFilter)
	}

	tt.Tap("Jump to Room")
	tt.Type("w1n2")
	tt.Tap("Go")
	if m.sectorFocus != "W1N2" || m.selectedColony != "W2N1" {
		t.Errorf("jump: focus %q, colony %q", m.sectorFocus, m.selectedColony)
	}
	// A page switch takes the pane out of the tree; built again, the box
	// shows what was typed.
	tt2 := gowakutest.New(t, pane(), opts)
	if n, ok := tt2.FindRole(semantics.RoleTextField, "Jump to Room"); !ok || n.Value != "w1n2" {
		t.Errorf("Jump to Room after a rebuild: %+v\n%s", n, tt2.Dump())
	}
}

// newColoniesRunner is a local runner on three generated rooms, with idle bots
// Alpha in W1N1 and Beta in W2N1. The caller closes it.
func newColoniesRunner(t *testing.T) *lua.LocalRunner {
	t.Helper()
	w := engine.NewWorld()
	for i, name := range []string{"W1N1", "W2N1", "W1N2"} {
		w.GenerateRoom(name, int64(i+1))
	}
	runner := lua.NewLocalRunner(w, "W1N1")
	idle := fstest.MapFS{"bot/main.lua": &fstest.MapFile{Data: []byte("return function() end")}}
	for _, b := range [][2]string{{"Alpha", "W1N1"}, {"Beta", "W2N1"}} {
		if err := runner.AddEmbeddedBot(b[0], b[1], idle, "bot"); err != nil {
			runner.Close()
			t.Fatal(err)
		}
	}
	return runner
}

// The sector map has the Shipments switch World's minimap has, sharing its setting: on, it draws
// the sector's shipments with their tags; off, none; and it saves the view when turned.
func TestColoniesSectorShipments(t *testing.T) {
	runner := newColoniesRunner(t)
	defer runner.Close()
	w := runner.World()
	w.Lock()
	w.Transactions = append(w.Transactions, engine.Transaction{Time: w.GameTime, From: "W2N1", To: "W1N1", ResourceType: "O", Amount: 500})
	w.Unlock()
	var m coloniesModel
	on, saves := false, 0
	opts := gowakutest.Options{Fonts: testFonts, Width: 1400, Height: 800, Theme: viewerTheme(), Dark: true}
	tt := gowakutest.New(t, coloniesPane{model: &m, runner: runner, room: "W1N1", saved: func() { saves++ }, shipments: &on}, opts)
	if strings.Contains(tt.Dump(), "O 500") {
		t.Fatal("shipments drawn with the layer off")
	}
	tt.Tap("Shipments")
	if !on || saves != 1 {
		t.Fatalf("after the switch: on %v, saves %d; want true, 1", on, saves)
	}
	if !strings.Contains(tt.Dump(), "O 500") {
		t.Errorf("no O 500 tag with the layer on:\n%s", tt.Dump())
	}
	bare := gowakutest.New(t, coloniesPane{model: &m, runner: runner, room: "W1N1"}, opts)
	if _, ok := bare.Find("Shipments"); ok {
		t.Error("a sector map without the setting has a Shipments switch")
	}
}

// The Colonies page starts on the colony World shows, or on the first when World shows none.
func TestColoniesStartOnTheViewedColony(t *testing.T) {
	runner := newColoniesRunner(t)
	defer runner.Close()
	opts := gowakutest.Options{Fonts: testFonts, Width: 1400, Height: 800, Theme: viewerTheme(), Dark: true}
	for room, want := range map[string]string{"W2N1": "W2N1", "W5N5": "W1N1"} {
		var m coloniesModel
		gowakutest.New(t, coloniesPane{model: &m, runner: runner, room: room}, opts)
		if m.selectedColony != want {
			t.Errorf("World on %s: the page starts on %q, want %q", room, m.selectedColony, want)
		}
	}
}
