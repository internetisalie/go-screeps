package ui

import (
	"strings"
	"testing"

	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/gowakutest"
	"github.com/bankai-tensei/gowaku/widgets/basic"

	"go-screeps/internal/iso"
	"go-screeps/internal/screeps"
)

// reachRoom is W9N7 walled all round but for three exit runs: top x 5–9, right
// y 20–22, and left y 30–31, which a wall built across it closes. Inside, a
// ring of walls round (31–33, 31–33) seals off nine tiles; a private rampart
// stands at (10, 10) and a spawn at (12, 12).
func reachRoom() screeps.RoomSnapshot {
	t := []byte(strings.Repeat("0", roomTiles))
	for i := range iso.GridSize {
		for side := exitTop; side <= exitLeft; side++ {
			t[side.edgeTile(i)] = '1'
		}
	}
	for x := 5; x <= 9; x++ {
		t[tile(x, 0)] = '0'
	}
	t[tile(10, 0)] = '3' // a swampy wall ends the run as well
	for y := 20; y <= 22; y++ {
		t[tile(49, y)] = '0'
	}
	for y := 30; y <= 31; y++ {
		t[tile(0, y)] = '0'
	}
	for i := 30; i <= 34; i++ {
		t[tile(i, 30)], t[tile(i, 34)], t[tile(30, i)], t[tile(34, i)] = '1', '1', '1', '1'
	}
	return screeps.RoomSnapshot{Room: "W9N7", Terrain: string(t), Objects: []screeps.RoomObject{
		{ID: "w1", Type: "constructedWall", X: 0, Y: 30},
		{ID: "w2", Type: "constructedWall", X: 0, Y: 31},
		{ID: "r1", Type: "rampart", User: "u1", X: 10, Y: 10, Raw: map[string]any{"isPublic": false}},
		{ID: "s1", Type: "spawn", User: "u1", X: 12, Y: 12},
	}}
}

// The room divides into its main basin, reaching two exits, and the sealed
// pocket; the walled-off exit reaches neither, and each exit leads to the
// room across its edge.
func TestReachOf(t *testing.T) {
	snap := reachRoom()
	open := walkable(&snap)
	if !open[tile(10, 10)] || open[tile(12, 12)] || open[tile(0, 30)] || open[tile(30, 30)] {
		t.Errorf("walkable: rampart %v, spawn %v, built wall %v, wall %v", open[tile(10, 10)], open[tile(12, 12)], open[tile(0, 30)], open[tile(30, 30)])
	}
	r := reachOf(&snap)
	// 48×48 inside, less the 25-tile ring block and the spawn, plus five and
	// three exit tiles.
	main := 48*48 - 25 - 1 + 5 + 3
	if len(r.basins) != 2 || r.basins[0] != (reachBasin{tiles: main, exits: 2, centre: r.basins[0].centre}) || r.basins[1] != (reachBasin{tiles: 9, centre: tile(32, 32)}) {
		t.Fatalf("basins %+v", r.basins)
	}
	if r.basin[tile(32, 32)] != 2 || r.basin[tile(20, 20)] != 1 || r.basin[tile(12, 12)] != 0 {
		t.Errorf("basin of pocket %d, floor %d, spawn %d", r.basin[tile(32, 32)], r.basin[tile(20, 20)], r.basin[tile(12, 12)])
	}
	checkExits(t, r.exits)
	if got := exitSummary(r.exits); got != "Exits: top 1 · right 1 · left 1 · 1 blocked" {
		t.Errorf("summary %q", got)
	}
	if got := basinText(2, r.basins[1]); got != "Basin 2 · 9 tiles · sealed" {
		t.Errorf("pocket %q", got)
	}
	if got := exitText(r.exits[2]); got != "→ W10N7 · 2 tiles · blocked" {
		t.Errorf("blocked exit %q", got)
	}
}

// checkExits checks reachRoom's exits: each run, the room across its edge,
// and the basin it reaches.
func checkExits(t *testing.T, exits []reachExit) {
	t.Helper()
	want := []reachExit{
		{side: exitTop, from: 5, to: 9, room: "W9N8", basin: 1, tiles: 5, mid: tile(7, 0)},
		{side: exitRight, from: 20, to: 22, room: "W8N7", basin: 1, tiles: 3, mid: tile(49, 21)},
		{side: exitLeft, from: 30, to: 31, room: "W10N7", basin: 0, tiles: 2, mid: tile(0, 30)},
	}
	if len(exits) != len(want) {
		t.Fatalf("exits %+v", exits)
	}
	for i := range want {
		if exits[i] != want[i] {
			t.Errorf("exit %d: got %+v, want %+v", i, exits[i], want[i])
		}
	}
}

// The tints colour each basin its own way and mark the exits, blocked or not.
func TestReachTints(t *testing.T) {
	snap := reachRoom()
	sty := defaultViewerStyle
	var l iso.TileTints
	reachTints(reachOf(&snap), sty, &l)
	if l.Tint[tile(20, 20)] == l.Tint[tile(32, 32)] || l.Tint[tile(20, 20)].A == 0 || l.Tint[tile(12, 12)].A != 0 {
		t.Errorf("basin tints: floor %v, pocket %v, spawn %v", l.Tint[tile(20, 20)], l.Tint[tile(32, 32)], l.Tint[tile(12, 12)])
	}
	if l.Outline[tile(7, 0)] != sty.Reach.Exit || l.Outline[tile(0, 31)] != sty.Reach.Blocked || l.Outline[tile(20, 20)].A != 0 {
		t.Errorf("exit outlines: open %v, blocked %v, floor %v", l.Outline[tile(7, 0)], l.Outline[tile(0, 31)], l.Outline[tile(20, 20)])
	}
}

// Each placement puts the label's box where it says: beside the point from its
// left edge, centred on it, or above it with the stem's dot on the point.
func TestMapLabelPlaces(t *testing.T) {
	th := viewerTheme().Dark
	p := geom.Offset{X: 400, Y: 300}
	for _, c := range []struct {
		place     labelPlace
		left, top float32
	}{
		{labelBeside, 400, 300 - labelBoxH/2},
		{labelCentred, 400 - labelBoxW/2, 300 - labelBoxH/2},
		{labelAbove, 400 - labelBoxW/2, 300 + labelDot/2 - labelBoxH},
	} {
		got, ok := mapLabel{at: p, text: "x", place: c.place}.positioned(th, p).(basic.Positioned)
		if !ok || got.Left != c.left || got.Top != c.top {
			t.Errorf("place %d: got %+v, want left %v top %v", c.place, got, c.left, c.top)
		}
	}
}

// Labels off the map are left out, and with none left there is no layer.
func TestMapLabelLayer(t *testing.T) {
	th := viewerTheme().Dark
	view := geom.Size{W: 800, H: 600}
	far := mapLabel{at: geom.Offset{X: 2000, Y: 300}, text: "far"}
	if mapLabelLayer(th, view, []mapLabel{far}) != nil {
		t.Error("a layer for a label off the map")
	}
	if mapLabelLayer(th, view, []mapLabel{far, {at: geom.Offset{X: 400, Y: 300}, text: "near", place: labelAbove}}) == nil {
		t.Error("no layer for a label on the map")
	}
}

// The Reach pill tints the room, names its exits and pocket on the map and
// keys them top right; pressed again, it clears them. Either way it saves.
func TestReachLayer(t *testing.T) {
	sc, _, saves := testScene(t)
	room := reachRoom()
	sc.snap.Room, sc.snap.Terrain, sc.snap.Objects = room.Room, room.Terrain, room.Objects
	tt := gowakutest.New(t, worldHost{model: &worldModel{}, scene: sc}, gowakutest.Options{Fonts: testFonts, Width: 1280, Height: 800, Theme: viewerTheme(), Dark: true})
	before := *saves
	tt.Tap("Reach")
	tt.Settle()
	dump := tt.Dump()
	for _, want := range []string{"→ W9N8 · 5 tiles", "→ W10N7 · 2 tiles · blocked", "Basin 2 · 9 tiles · sealed", "Exits: top 1 · right 1 · left 1 · 1 blocked"} {
		if !strings.Contains(dump, want) {
			t.Errorf("lacks %q:\n%s", want, dump)
		}
	}
	// The pocket is named on the map and in the legend; the main basin only
	// in the legend.
	if n, m := strings.Count(dump, "Basin 2 · 9 tiles"), strings.Count(dump, "Basin 1 ·"); n != 2 || m != 1 {
		t.Errorf("pocket named %d times, main basin %d", n, m)
	}
	if sc.painter.Reach == nil || sc.painter.Reach.Tint[tile(32, 32)].A == 0 || *saves == before {
		t.Fatalf("layer %v, saves %d", sc.painter.Reach != nil, *saves-before)
	}
	tt.Tap("Reach")
	tt.Settle()
	if sc.painter.Reach != nil || strings.Contains(tt.Dump(), "Basin 2") {
		t.Error("the layer stays after it is turned off")
	}
}
