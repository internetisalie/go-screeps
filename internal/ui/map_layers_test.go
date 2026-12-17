package ui

import (
	"testing"
	"time"

	"go-screeps/internal/engine"

	"github.com/bankai-tensei/gowaku/gowakutest"
)

// Only events after the last one seen ping, and only those with a tile in the
// room in view; nothing pings until the layer has seen the events once, and a
// reset world primes it again.
func TestNewEventsPing(t *testing.T) {
	ev := func(id uint64, room string, tile bool) engine.WorldEvent {
		return engine.WorldEvent{ID: id, Room: room, HasTile: tile}
	}
	old := []engine.WorldEvent{ev(2, "W1N1", true), ev(1, "W1N1", true)}
	picked, last, primed := newEvents(old, 0, false, "W1N1")
	if len(picked) != 0 || last != 2 || !primed {
		t.Fatalf("first read: %v, last %d, primed %v", picked, last, primed)
	}
	later := append([]engine.WorldEvent{ev(5, "W2N1", true), ev(4, "W1N1", false), ev(3, "W1N1", true)}, old...)
	picked, last, _ = newEvents(later, last, true, "W1N1")
	if len(picked) != 1 || picked[0].ID != 3 || last != 5 {
		t.Errorf("later read: %v, last %d", picked, last)
	}
	picked, last, primed = newEvents([]engine.WorldEvent{ev(1, "W1N1", true)}, last, true, "W1N1")
	if len(picked) != 0 || last != 1 || !primed {
		t.Errorf("after a reset: %v, last %d, primed %v", picked, last, primed)
	}
}

// The Traffic pill shows the layer and its legend, whose window segments set
// the window and save it; Event Pings toggles and saves too.
func TestTrafficLayer(t *testing.T) {
	sc, _, saves := testScene(t)
	var m worldModel
	opts := gowakutest.Options{Fonts: testFonts, Width: 1280, Height: 800, Theme: viewerTheme(), Dark: true}
	tt := gowakutest.New(t, worldHost{model: &m, scene: sc}, opts)
	if _, ok := tt.Find("1,000 ticks"); ok {
		t.Fatal("legend shown with the layer off")
	}
	*saves = 0
	tt.Tap("Traffic")
	if !sc.layers.traffic || *saves == 0 || sc.painter.Traffic.Counts == nil {
		t.Fatalf("Traffic: on %v, %d saves, painter %+v", sc.layers.traffic, *saves, sc.painter.Traffic)
	}
	if sc.layers.ticks() != defaultTrafficTicks {
		t.Errorf("window %d", sc.layers.ticks())
	}
	tt.Tap("100")
	if sc.layers.trafficTicks != 100 {
		t.Errorf("tapping 100 left the window at %d\n%s", sc.layers.ticks(), tt.Dump())
	}
	tt.Tap("Traffic")
	if _, ok := tt.Find("1,000 ticks"); ok || sc.painter.Traffic.Counts != nil {
		t.Error("legend or tint left with the layer off")
	}
	tt.Tap("Event Pings")
	if !sc.layers.pings {
		t.Error("Event Pings did not turn on")
	}
}

// Opening an event pings it again from the start, once however often it is
// pressed, paused or not.
func TestOpenEventPingsAgain(t *testing.T) {
	sc, _, _ := testScene(t)
	sc.session.localRunner.SetPaused(true)
	t0 := time.Now()
	ev := engine.WorldEvent{ID: 7, Room: sc.snap.Room, X: 10, Y: 12, HasTile: true, Kind: "spawn"}
	woke := 0
	sc.wake = func() { woke++ }
	sc.pingEvent(ev, t0.Add(time.Second))
	sc.pingEvent(ev, t0.Add(2*time.Second))
	if len(sc.layers.fresh) != 1 || !sc.layers.fresh[0].born.Equal(t0.Add(2*time.Second)) || woke != 2 {
		t.Fatalf("pressed twice: %+v, woke %d", sc.layers.fresh, woke)
	}
	now := t0.Add(time.Minute)
	sc.pingEvent(engine.WorldEvent{ID: 8, Room: sc.snap.Room}, now)
	if len(sc.layers.fresh) != 1 {
		t.Errorf("an event with no tile pinged")
	}
}

// At 1280 px wide, a local simulation's Layers bar keeps every pill on one
// row.
func TestLayersStripOneRow(t *testing.T) {
	sc, _, _ := testScene(t)
	var m worldModel
	tt := gowakutest.New(t, worldHost{model: &m, scene: sc}, gowakutest.Options{Fonts: testFonts, Width: 1280, Height: 800, Theme: viewerTheme(), Dark: true})
	first, ok := tt.Find("Tower DPS")
	if !ok {
		t.Fatal("no Tower DPS pill")
	}
	for _, label := range []string{"Reach", "Traffic", "Event Pings", "Resources"} {
		if n, ok := tt.Find(label); !ok || n.Rect.Y != first.Rect.Y {
			t.Errorf("%s pill not on the first row: %+v", label, n)
		}
	}
}

// A restored save brings its event feed back; none of its events pings, though
// they are numbered past the newest the layer saw.
func TestRestoredEventsDoNotPing(t *testing.T) {
	sc, _, _ := testScene(t)
	sc.session.localRunner.SetPaused(true)
	sc.layers.pings = true
	now := time.Now()
	sc.refreshLayers(now)
	w := sc.session.localRunner.World()
	st := w.ExportState()
	st.Events = append(st.Events, engine.WorldEvent{ID: 1000, Tick: st.GameTime, Room: sc.snap.Room, X: 10, Y: 12, HasTile: true, Kind: "spawn"})
	if err := w.ImportState(st); err != nil {
		t.Fatal(err)
	}
	sc.refreshLayers(now.Add(time.Second))
	if len(sc.layers.fresh) != 0 {
		t.Errorf("restored events pinged: %+v", sc.layers.fresh)
	}
	if len(w.RecentEvents(0)) == 0 {
		t.Error("the restored feed is empty")
	}
}
