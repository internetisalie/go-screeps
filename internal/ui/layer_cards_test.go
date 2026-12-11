package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/bankai-tensei/gowaku/gowakutest"
)

// One layer card is open at a time: a layer turned on opens its card and
// folds the open one to its header and summary; a header opens its card;
// turning the open card's layer off leaves none open. The open card is saved
// with the view.
func TestLayerCardsAccordion(t *testing.T) {
	sc, _, _ := testScene(t)
	room := reachRoom()
	sc.snap.Room, sc.snap.Terrain, sc.snap.Objects = room.Room, room.Terrain, room.Objects
	tt := gowakutest.New(t, worldHost{model: &worldModel{}, scene: sc}, gowakutest.Options{Width: 1280, Height: 800, Theme: viewerTheme(), Dark: true})
	has := func(want ...string) {
		t.Helper()
		dump := tt.Dump()
		for _, w := range want {
			if !strings.Contains(dump, w) {
				t.Errorf("lacks %q", w)
			}
		}
	}
	lacks := func(gone ...string) {
		t.Helper()
		dump := tt.Dump()
		for _, w := range gone {
			if strings.Contains(dump, w) {
				t.Errorf("still shows %q", w)
			}
		}
	}
	tt.Tap("Reach")
	tt.Settle()
	has("Fold the Reach card", "Exits: top 1")
	tt.Tap("Traffic")
	tt.Settle()
	has("Fold the Traffic card", "Open the Reach card", reachSummary(sc.reach.data))
	lacks("Exits: top 1")
	if sc.openCard != cardTraffic {
		t.Errorf("open card %q", sc.openCard)
	}
	tt.Tap("Open the Reach card")
	tt.Settle()
	has("Fold the Reach card", "Exits: top 1", "Open the Traffic card", "300 ticks · max")
	tt.Tap("Fold the Reach card")
	tt.Settle()
	has("Open the Reach card", "Open the Traffic card")
	lacks("Exits: top 1")
	tt.Tap("Open the Traffic card")
	tt.Settle()
	tt.Tap("Traffic")
	tt.Settle()
	if sc.openCard != "" {
		t.Errorf("open card %q after its layer went off", sc.openCard)
	}
	lacks("Traffic card")
}

// Beam pulses follow the tick rate, capped where they would strobe, and stop while paused.
func TestFlowRate(t *testing.T) {
	sc, _, _ := testScene(t)
	runner := sc.session.localRunner
	runner.SetPaused(false)
	sc.motion.tickPeriod = 250 * time.Millisecond
	if got := sc.flowRate(); got != 0.8 {
		t.Errorf("rate %v at 4 ticks a second, want 0.8", got)
	}
	sc.motion.tickPeriod = 5 * time.Millisecond
	if got := sc.flowRate(); got != flowMaxRate {
		t.Errorf("rate %v at 200 ticks a second, want the cap", got)
	}
	runner.SetPaused(true)
	if got := sc.flowRate(); got != 0 {
		t.Errorf("rate %v while paused", got)
	}
}
