package ui

import (
	"testing"
	"testing/fstest"
	"time"

	"go-screeps/internal/engine"
	"go-screeps/internal/iso"
	"go-screeps/internal/lua"
	"go-screeps/internal/screeps"

	"github.com/bankai-tensei/gowaku/geom"
)

// testScene is a worldScene on a local world of two rooms, W1N1 and W2N1,
// counting the redraws and saves it asks for.
func testScene(t *testing.T) (sc *worldScene, updates, saves *int) {
	t.Helper()
	w := engine.NewWorld()
	w.GenerateRoom("W1N1", 1)
	w.GenerateRoom("W2N1", 2)
	runner := lua.NewLocalRunner(w, "W1N1")
	t.Cleanup(runner.Close)
	idle := fstest.MapFS{"bot/main.lua": &fstest.MapFile{Data: []byte("return function() end")}}
	if err := runner.AddEmbeddedBot("Alpha", "W1N1", idle, "bot"); err != nil {
		t.Fatal(err)
	}
	sc = &worldScene{cam: iso.NewCamera(), motion: newCreepMotion(100 * time.Millisecond), localConfig: &localLaunch{seed: 1}}
	sc.painter = &iso.Painter{Snap: &sc.snap, Cam: &sc.cam, CreepPos: sc.motion.creepPos}
	sc.session.localRunner, sc.session.provider = runner, runner
	updates, saves = new(int), new(int)
	sc.update = func(fn func()) { *updates++; fn() }
	sc.persist = func() { *saves++ }
	sc.applySnapshot(runner.Snapshot())
	return sc, updates, saves
}

// Switching rooms drops the selection and the follow, shows the new room,
// redraws and saves.
func TestSceneSwitchRoom(t *testing.T) {
	sc, updates, saves := testScene(t)
	if sc.snap.Room != "W1N1" {
		t.Fatalf("first room %q", sc.snap.Room)
	}
	*saves = 0
	sc.cam.SelectedX, sc.cam.SelectedY, sc.cam.FollowID = 4, 5, "c1"
	sc.switchRoom(" w2n1 ")
	if sc.snap.Room != "W2N1" || sc.cam.SelectedX != -1 || sc.cam.SelectedY != -1 || sc.cam.FollowID != "" {
		t.Errorf("room %q, selected (%d, %d), follow %q", sc.snap.Room, sc.cam.SelectedX, sc.cam.SelectedY, sc.cam.FollowID)
	}
	if *updates != 1 || *saves == 0 {
		t.Errorf("%d redraws, %d saves", *updates, *saves)
	}
	sc.switchRoom("  ")
	if sc.snap.Room != "W2N1" || *updates != 1 {
		t.Errorf("a blank room moved the view: %q, %d redraws", sc.snap.Room, *updates)
	}
}

// Zoom holds the point under the pointer still and stays within 0.4–4.
func TestSceneZoomAt(t *testing.T) {
	sc, _, _ := testScene(t)
	sc.painter.LastSize = geom.Size{W: 800, H: 600}
	anchor := geom.Offset{X: 600, Y: 150}
	offset := func() geom.Offset {
		return geom.Offset{X: anchor.X - (400 + sc.cam.PanX), Y: anchor.Y - (300 + sc.cam.PanY)}
	}
	before, zoom := offset(), sc.cam.Zoom
	sc.zoomAt(1.5, anchor)
	after := offset()
	if sc.cam.Zoom != zoom*1.5 || abs32(after.X-before.X*1.5) > 1e-3 || abs32(after.Y-before.Y*1.5) > 1e-3 {
		t.Errorf("zoom %v; anchor offset %v -> %v", sc.cam.Zoom, before, after)
	}
	sc.zoomAt(100, anchor)
	if sc.cam.Zoom != 4 {
		t.Errorf("zoom in past the limit: %v", sc.cam.Zoom)
	}
	sc.zoomAt(0.001, anchor)
	if sc.cam.Zoom != 0.4 {
		t.Errorf("zoom out past the limit: %v", sc.cam.Zoom)
	}
}

func abs32(v float32) float32 { return max(v, -v) }

// A followed creep stays selected as snapshots arrive; once it is gone from
// the world, the follow ends.
func TestSceneFollow(t *testing.T) {
	sc, _, _ := testScene(t)
	sc.cam.FollowID, sc.followCam = "c1", true
	creep := screeps.RoomSnapshot{Room: "W1N1", Objects: []screeps.RoomObject{{ID: "c1", Type: "creep", X: 10, Y: 12}}}
	sc.applySnapshot(creep)
	if sc.cam.SelectedX != 10 || sc.cam.SelectedY != 12 || !sc.followCam {
		t.Errorf("following: selected (%d, %d), follow %v", sc.cam.SelectedX, sc.cam.SelectedY, sc.followCam)
	}
	sc.applySnapshot(screeps.RoomSnapshot{Room: "W1N1"})
	if sc.cam.FollowID != "" || sc.followCam {
		t.Errorf("gone: follow %q, %v", sc.cam.FollowID, sc.followCam)
	}
}

// Entering the room beside the one in view, as clicking one of its tiles
// does, leaves everything on screen where it was.
func TestSceneEnterRoomHoldsView(t *testing.T) {
	sc, _, _ := testScene(t)
	sz := geom.Size{W: 800, H: 600}
	sc.cam.SetYaw(0.7)
	sc.cam.PanX, sc.cam.PanY = 120, -40
	// W2N1 is west of W1N1: its tile (25, 25) is (-25, 25) from W1N1's origin.
	before := sc.cam.TileToScreen(-25, 25, sz)
	sc.enterRoom("W2N1")
	after := sc.cam.TileToScreen(25, 25, sz)
	if sc.snap.Room != "W2N1" || abs32(after.X-before.X) > 1e-2 || abs32(after.Y-before.Y) > 1e-2 {
		t.Errorf("room %q; the tile moved on screen %v -> %v", sc.snap.Room, before, after)
	}
}

// boundedScene is testScene with the world bounded to W2N2–W1N1, the room in view (W1N1) in its
// south-east corner.
func boundedScene(t *testing.T) *worldScene {
	t.Helper()
	sc, _, _ := testScene(t)
	w := sc.session.localRunner.World()
	w.GenerateRoom("W1N2", 3)
	w.GenerateRoom("W2N2", 4)
	b, err := engine.BoundsOf("W2N2", "W1N1")
	if err != nil {
		t.Fatal(err)
	}
	w.Bounds = &b
	return sc
}

// The view never adds rooms: a switch inside the world shows the room, and one outside it is
// refused, leaving the room in view.
func TestSwitchRoomStaysInTheWorld(t *testing.T) {
	sc := boundedScene(t)
	w := sc.session.localRunner.World()
	rooms := len(w.RoomNames())
	if !sc.switchRoom("W2N1") || sc.snap.Room != "W2N1" {
		t.Fatalf("a room in the world was refused; in view %q", sc.snap.Room)
	}
	for _, out := range []string{"W3N1", "W2N3", "W0N1", "nowhere"} {
		if sc.switchRoom(out) || sc.snap.Room != "W2N1" {
			t.Errorf("switch to %s: in view %q, want W2N1", out, sc.snap.Room)
		}
	}
	panX, panY := sc.cam.PanX, sc.cam.PanY
	sc.enterRoom("W3N1")
	if sc.snap.Room != "W2N1" || sc.cam.PanX != panX || sc.cam.PanY != panY {
		t.Errorf("entering a room outside the world showed %q and moved the camera", sc.snap.Room)
	}
	if n := len(w.RoomNames()); n != rooms {
		t.Errorf("switching made %d rooms, want none", n-rooms)
	}
}

// A pan past the world's edge keeps the room in view inside the world, recentring along the axis
// that stays in it.
func TestPanStopsAtTheWorldEdge(t *testing.T) {
	sc := boundedScene(t)
	sc.cam.ShiftByRooms(-1, 0) // the view's centre now lies one room east, outside
	sc.recenterOnPan()
	if sc.snap.Room != "W1N1" {
		t.Errorf("a pan east of the edge recentred on %q", sc.snap.Room)
	}
	sc.cam.ShiftByRooms(0, 1) // and one room north as well: north stays inside
	sc.recenterOnPan()
	if sc.snap.Room != "W1N2" {
		t.Errorf("a pan north-east recentred on %q, want W1N2", sc.snap.Room)
	}
}
