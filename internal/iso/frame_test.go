package iso

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/bankai-tensei/gowaku/geom"

	"go-screeps/internal/screeps"
)

var plainTerrain = strings.Repeat("0", GridSize*GridSize)

// preparedFrame is the frame the painter draws of snap and its neighbours at sz, prepared but
// not drawn.
func preparedFrame(t *testing.T, cam Camera, sz geom.Size, snap *screeps.RoomSnapshot, neighbors ...*screeps.RoomSnapshot) *renderFrame {
	t.Helper()
	f := &renderFrame{p: &Painter{Snap: snap, Neighbors: neighbors, Cam: &cam}, sz: sz}
	if !f.prepare() {
		t.Fatal("nothing to draw")
	}
	return f
}

// drawOrder names the frame's items in the order they are drawn: a creep by its id, a tile by
// its objects' ids.
func drawOrder(f *renderFrame) []string {
	var order []string
	for _, it := range f.items {
		if it.isCreep {
			order = append(order, it.creep.obj.ID)
			continue
		}
		for _, obj := range it.r.byTile[it.y*GridSize+it.x] {
			order = append(order, obj.ID)
		}
	}
	return order
}

// Objects are drawn back to front at any yaw, so a nearer one covers a farther one; on one tile a
// creep is drawn after the container it stands on, and the container after the road under it.
func TestDrawOrder(t *testing.T) {
	obj := func(id, typ string, x, y int) screeps.RoomObject {
		return screeps.RoomObject{ID: id, Type: typ, X: x, Y: y}
	}
	snap := &screeps.RoomSnapshot{Room: "W1N1", Terrain: plainTerrain, Objects: []screeps.RoomObject{
		obj("tower", "tower", 20, 20),
		obj("far", "creep", 19, 19),
		obj("near", "creep", 21, 21),
		obj("ext", "extension", 20, 21),
		obj("road", "road", 25, 25),
		obj("rider", "creep", 25, 25),
		obj("box", "container", 25, 25),
	}}
	cases := []struct {
		yaw  float32
		want []string
	}{
		{0, []string{"far", "tower", "ext", "near", "road", "box", "rider"}},
		{math.Pi, []string{"road", "box", "rider", "near", "ext", "tower", "far"}},
		// At 90° depth runs along x−y: the extension, one further down y, is behind the rest, which
		// stand level; of those, tiles come before creeps.
		{math.Pi / 2, []string{"ext", "tower", "road", "box", "far", "near", "rider"}},
	}
	for _, c := range cases {
		cam := NewCamera()
		cam.Zoom = 1
		cam.SetYaw(c.yaw)
		cam.CenterOnTile(22, 22)
		got := drawOrder(preparedFrame(t, cam, geom.Size{W: 1600, H: 1200}, snap))
		if !slices.Equal(got, c.want) {
			t.Errorf("yaw %.2f: drawn %v, want %v", c.yaw, got, c.want)
		}
	}
}

// A neighbouring room is prepared only when it is in view, and its objects are drawn in their own
// room's place: a camera on the middle of a room leaves its neighbour out, one on the border
// between them takes both.
func TestRoomsInView(t *testing.T) {
	center := &screeps.RoomSnapshot{Room: "W9N7", Terrain: plainTerrain, Objects: []screeps.RoomObject{
		{ID: "home", Type: "spawn", X: 48, Y: 25},
	}}
	east := &screeps.RoomSnapshot{Room: "W8N7", Terrain: plainTerrain, Objects: []screeps.RoomObject{
		{ID: "visitor", Type: "creep", X: 1, Y: 25},
	}}
	sz := geom.Size{W: 800, H: 600}
	inView := func(f *renderFrame) []string {
		var rooms []string
		for _, r := range f.visRooms {
			rooms = append(rooms, r.snap.Room)
		}
		slices.Sort(rooms)
		return rooms
	}
	for _, yaw := range []float32{0, math.Pi / 2, math.Pi} {
		cam := NewCamera()
		cam.Zoom = 4
		cam.SetYaw(yaw)
		cam.CenterOnTile(10, 25)
		f := preparedFrame(t, cam, sz, center, center, east)
		if got := inView(f); !slices.Equal(got, []string{"W9N7"}) {
			t.Errorf("yaw %.2f, camera on W9N7 10,25: rooms %v, want only W9N7", yaw, got)
		}
		if got := drawOrder(f); len(got) != 0 {
			t.Errorf("yaw %.2f, camera on W9N7 10,25: drew %v, want nothing", yaw, got)
		}

		cam.CenterOnTile(49, 25)
		f = preparedFrame(t, cam, sz, center, center, east)
		if got := inView(f); !slices.Equal(got, []string{"W8N7", "W9N7"}) {
			t.Errorf("yaw %.2f, camera on the border: rooms %v, want W8N7 and W9N7", yaw, got)
		}
		var visitor *drawItem
		for i := range f.items {
			if f.items[i].isCreep && f.items[i].creep.obj.ID == "visitor" {
				visitor = &f.items[i]
			}
		}
		if visitor == nil {
			t.Fatalf("yaw %.2f: the creep in W8N7 is not drawn; drawn %v", yaw, drawOrder(f))
		}
		want := cam.TileToScreen(GridSize+1, 25, sz)
		if d := math.Hypot(float64(visitor.cx-want.X), float64(visitor.cy-want.Y)); visitor.creep.room.snap.Room != "W8N7" || d > 0.01 {
			t.Errorf("yaw %.2f: the creep in W8N7 is drawn in %s at (%.1f, %.1f), want W8N7 at (%.1f, %.1f)",
				yaw, visitor.creep.room.snap.Room, visitor.cx, visitor.cy, want.X, want.Y)
		}
	}
}
