package ui

import (
	"strings"
	"testing"

	"github.com/bankai-tensei/gowaku/gowakutest"

	"go-screeps/internal/iso"
	"go-screeps/internal/lua"
	"go-screeps/internal/screeps"
)

// tile is a tile's index in a room's grid.
func tile(x, y int) int { return y*iso.GridSize + x }

// testSearch is a search from (5, 5) in W1N1 over plain ground, with a swamp at (7, 7), where
// the grid made (6, 5) a road and blocked (5, 6), and its costCallback blocked (6, 6) too.
func testSearch(tick int64) lua.PathSearch {
	ps := lua.PathSearch{
		Tick: tick, Room: "W1N1", X: 5, Y: 5, DestRoom: "W1N1", DestX: 9, DestY: 5, Range: 1,
		Steps: 4, Ops: 30, Cost: 9, Callback: "main.lua:8", PlainCost: 2, SwampCost: 10,
	}
	for i := range ps.Terrain {
		ps.Terrain[i] = 2
	}
	ps.Terrain[tile(7, 7)] = 10
	ps.Costs = ps.Terrain
	ps.Costs[tile(6, 5)] = 1
	ps.Costs[tile(5, 6)] = 255
	base := ps.Costs
	ps.Base = &base
	ps.Costs[tile(6, 6)] = 255
	return ps
}

// The tally counts the tiles off their terrain, and the layer tints them by how, outlining
// those the callback changed; the full matrix tints the rest by their own cost.
func TestPathCostLayer(t *testing.T) {
	ps := testSearch(1)
	if got := tallySearch(&ps); got != (searchTally{cheaper: 1, blocked: 2, byCallback: 1}) {
		t.Errorf("tally %+v", got)
	}
	pc := defaultViewerStyle.PathCost
	var l iso.TileTints
	pathCostLayer(&ps, false, defaultViewerStyle, &l)
	if l.Tint[tile(6, 5)].A == 0 || l.Tint[tile(5, 6)].A == 0 || l.Tint[tile(7, 7)].A != 0 || l.Tint[tile(9, 9)].A != 0 {
		t.Errorf("changes only: road %v, blocked %v, swamp %v, plain %v", l.Tint[tile(6, 5)], l.Tint[tile(5, 6)], l.Tint[tile(7, 7)], l.Tint[tile(9, 9)])
	}
	if l.Outline[tile(6, 6)] != pc.Callback || l.Outline[tile(5, 6)] != pc.Blocked || l.Outline[tile(6, 5)] != pc.Cheaper {
		t.Errorf("outlines: by callback %v, blocked %v, road %v", l.Outline[tile(6, 6)], l.Outline[tile(5, 6)], l.Outline[tile(6, 5)])
	}
	pathCostLayer(&ps, true, defaultViewerStyle, &l)
	if l.Tint[tile(7, 7)].A == 0 || l.Tint[tile(9, 9)].A == 0 || l.Outline[tile(7, 7)].A != 0 {
		t.Errorf("full matrix: swamp %v, plain %v, swamp outline %v", l.Tint[tile(7, 7)], l.Tint[tile(9, 9)], l.Outline[tile(7, 7)])
	}
}

// The route button in a creep's card opens its last path search in place of the card, and
// the map tints that search's costs until the search is closed.
func TestPathSearchCard(t *testing.T) {
	sc, _, _ := testScene(t)
	alpha := ""
	for id, name := range sc.snap.Users {
		if name == "Alpha" {
			alpha = id
		}
	}
	sc.snap.Objects = append(sc.snap.Objects, screeps.RoomObject{ID: "c1", Type: "creep", Name: "x", User: alpha, X: 5, Y: 5, Hits: 100, HitsMax: 100})
	sc.cam.SelectedX, sc.cam.SelectedY = 5, 5
	m := worldModel{creepMem: creepMemoryRead{who: "Alpha\x00x", tick: sc.snap.GameTime, mem: map[string]any{}, search: testSearch(sc.snap.GameTime), searchOK: true}}
	m.creepMem.search.Room = sc.snap.Room
	tt := gowakutest.New(t, worldHost{model: &m, scene: sc}, gowakutest.Options{Fonts: testFonts, Width: 1280, Height: 800, Theme: viewerTheme(), Dark: true})
	if sc.painter.PathCosts != nil {
		t.Fatal("the map tints costs before the search is open")
	}
	tt.Tap("Last path search")
	tt.Settle()
	dump := tt.Dump()
	for _, want := range []string{
		"Goal:", "(9, 5) range 1", "Result:", "4 steps · cost 9 · 30 ops", "costCallback (main.lua:8)",
		"3 tiles off terrain: 1 cheaper, 0 dearer, 2 blocked", "costCallback changed 1 of them", "by callback",
	} {
		if !strings.Contains(dump, want) {
			t.Errorf("search card lacks %q:\n%s", want, dump)
		}
	}
	if strings.Contains(dump, "Follow creep") {
		t.Errorf("the creep's card is still shown")
	}
	l := sc.painter.PathCosts
	if l == nil || l.Tint[tile(5, 6)].A == 0 || l.Tint[tile(7, 7)].A != 0 {
		t.Fatalf("map layer %v", l != nil)
	}
	tt.Tap("Show full matrix")
	tt.Settle()
	if l := sc.painter.PathCosts; l == nil || l.Tint[tile(7, 7)].A == 0 {
		t.Errorf("full matrix leaves the swamp untinted")
	}
	tt.Tap("Close path search")
	tt.Settle()
	if _, ok := tt.Find("Follow creep"); !ok || sc.painter.PathCosts != nil {
		t.Errorf("closing kept the search: card back %v, layer %v", ok, sc.painter.PathCosts != nil)
	}
}
