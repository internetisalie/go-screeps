package iso

import (
	"math"
	"testing"

	"github.com/bankai-tensei/gowaku/geom"

	"go-screeps/internal/iso/shaders"
	"go-screeps/internal/screeps"
)

// pickAt is the tile a click at pos picks with cam looking at snap.
func pickAt(t *testing.T, cam Camera, sz geom.Size, snap *screeps.RoomSnapshot, pos geom.Offset) [2]int {
	t.Helper()
	_, x, y, ok := cam.ScreenToWorldTile(pos, sz, snap, nil)
	if !ok {
		t.Fatalf("no tile at %v", pos)
	}
	return [2]int{x, y}
}

// A lone wall tile is picked up to the top the terrain shader draws it at, its per-tile jitter
// included, and not above.
func TestPickWallTop(t *testing.T) {
	sz := geom.Size{W: 800, H: 600}
	for _, tile := range [][2]int{{12, 30}, {31, 17}, {40, 8}} {
		x, y := tile[0], tile[1]
		terrain := []byte(plainTerrain)
		terrain[y*GridSize+x] = '1'
		snap := &screeps.RoomSnapshot{Room: "W1N1", Terrain: string(terrain)}
		cam := NewCamera()
		cam.Zoom = 4
		cam.CenterOnTile(x, y)
		c := cam.TileToScreen(float32(x), float32(y), sz)
		top := c.Y - wallTopPx(snap.Terrain, x, y, cam.Zoom) - (BaseH/2)*cam.Zoom
		if got := pickAt(t, cam, sz, snap, geom.Offset{X: c.X, Y: top + 0.5}); got != tile {
			t.Errorf("wall %v, just under its drawn top: picked %v", tile, got)
		}
		if got := pickAt(t, cam, sz, snap, geom.Offset{X: c.X, Y: top - 0.5}); got == tile {
			t.Errorf("wall %v, just over its drawn top: picked it", tile)
		}
	}
}

// Every model is in the table with a box inside the quad the shader draws it in, and the box's
// top is the drawn model's.
func TestObjectModels(t *testing.T) {
	kinds := map[float32]bool{}
	for typ, m := range objectModels {
		kinds[m.kind] = true
		if m.height <= 0 || m.width <= 0 || m.height > m.top || m.width > m.x {
			t.Errorf("%s: box %.2f high, %.2f wide, outside its quad (%.2f high, %.2f wide)", typ, m.height, m.width, m.top, m.x)
		}
		const z = 3
		h, sc := objectBoxMetrics(typ, z)
		if top := h + sc*(BaseH/2)*z; math.Abs(float64(top-m.height*(BaseW/2)*z)) > 1e-3 {
			t.Errorf("%s: box top %.2f px, drawn top %.2f px", typ, top, m.height*(BaseW/2)*z)
		}
	}
	kinds[ruinedTowerModel.kind] = true
	for k := 1; k <= shaders.ObjectKinds; k++ {
		if !kinds[float32(k)] {
			t.Errorf("model kind %d has no type in objectModels", k)
		}
	}
}

// A creep on a container is picked up to the creep's drawn top, raised as the drawing raises it,
// and not above: a click just over it picks what is behind.
func TestPickStackAsDrawn(t *testing.T) {
	sz := geom.Size{W: 800, H: 600}
	snap := &screeps.RoomSnapshot{Room: "W1N1", Terrain: plainTerrain, Objects: []screeps.RoomObject{
		{ID: "rider", Type: "creep", X: 25, Y: 25},
		{ID: "box", Type: "container", X: 25, Y: 25},
	}}
	cam := NewCamera()
	cam.Zoom = 4
	cam.CenterOnTile(25, 25)
	hw, hh := (BaseW/2)*cam.Zoom, (BaseH/2)*cam.Zoom
	box, rider := objectModels["container"], objectModels["creep"]
	lift := stackStep * (box.height*hw - box.width*hh)
	c := cam.TileToScreen(25, 25, sz)
	top := c.Y - lift - rider.height*hw
	if got := pickAt(t, cam, sz, snap, geom.Offset{X: c.X, Y: top + 0.5}); got != [2]int{25, 25} {
		t.Errorf("just under the creep's drawn top: picked %v", got)
	}
	if got := pickAt(t, cam, sz, snap, geom.Offset{X: c.X, Y: top - 0.5}); got == [2]int{25, 25} {
		t.Error("just over the creep's drawn top: picked its tile")
	}
	for _, it := range preparedFrame(t, cam, sz, snap).items {
		if it.isCreep && math.Abs(float64(it.cy-(c.Y-lift))) > 1e-3 {
			t.Errorf("the creep is drawn at y %.2f, want %.2f, raised onto the container", it.cy, c.Y-lift)
		}
	}
}
