package ui

import (
	"slices"
	"testing"

	"go-screeps/internal/engine"
	"go-screeps/internal/lua"
)

// TestEmbeddedScenesBuild builds every scene of bots/scenarios, as the Scenes tab does when one
// is picked: each must build, attach a bot and open the camera on a room of its world.
func TestEmbeddedScenesBuild(t *testing.T) {
	scenes := embeddedScenes()
	if len(scenes) == 0 {
		t.Fatal("no scenes in bots/scenarios")
	}
	for _, e := range scenes {
		t.Run(e.Func, func(t *testing.T) {
			t.Parallel()
			b := buildScene(e)
			if b.err != nil {
				t.Fatal(b.err)
			}
			if len(b.bots) == 0 {
				t.Error("no bots")
			}
			if b.world.GetRoom(b.room) == nil {
				t.Errorf("the camera opens on %q, which the world has not", b.room)
			}
			if e.Blurb == "" || e.Topic == "Other" {
				t.Errorf("%s has no description or topic in its comment", e.Func)
			}
		})
	}
}

func TestScenesSortByTopicThenTitle(t *testing.T) {
	var got []string
	for _, e := range embeddedScenes() {
		got = append(got, e.Topic+"/"+e.Title)
	}
	sorted := slices.SortedStableFunc(slices.Values(embeddedScenes()), func(a, b sceneEntry) int {
		if r := sceneTopicRank(a.Topic) - sceneTopicRank(b.Topic); r != 0 {
			return r
		}
		return compareStrings(a.Title, b.Title)
	})
	for i, e := range sorted {
		if got[i] != e.Topic+"/"+e.Title {
			t.Fatalf("scenes in order %v", got)
		}
	}
	if got[0] != "Industry/Deposit in reach" {
		t.Errorf("first scene %q, want Industry's first by title", got[0])
	}
}

func compareStrings(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func TestSceneFilter(t *testing.T) {
	e := sceneEntry{}
	e.Title, e.Topic, e.About = "Running factory", "Industry", "Makes wire."
	for _, c := range []struct {
		filter string
		want   bool
	}{{"", true}, {" FACTORY ", true}, {"industry", true}, {"wire", true}, {"labs", false}} {
		if got := sceneMatches(e, c.filter); got != c.want {
			t.Errorf("sceneMatches(%q) = %v, want %v", c.filter, got, c.want)
		}
	}
}

func TestFindScene(t *testing.T) {
	if e, err := findScene("scene_running_factory"); err != nil || e.path != "bots/scenarios/factory.lua" {
		t.Errorf("findScene = %+v, %v", e.Scene, err)
	}
	if _, err := findScene("scene_nope"); err == nil {
		t.Error("found scene_nope")
	}
	if e, err := findScene("../../bots/scenarios/labs.lua:scene_labs_reacting"); err != nil || e.Title != "Labs reacting" {
		t.Errorf("findScene from a file = %+v, %v", e.Scene, err)
	}
	if _, err := findScene("../../bots/scenarios/labs.lua:scene_nope"); err == nil {
		t.Error("found scene_nope in labs.lua")
	}
}

func TestSceneSummaryAndCamera(t *testing.T) {
	e, err := findScene("scene_market_rivalry")
	if err != nil {
		t.Fatal(err)
	}
	b := buildScene(e)
	got := sceneSummary(b)
	want := []string{plural(b.rooms, "room"), "2 bots · Merchant, Starter", "Invaders off"}
	if !slices.Equal(got, want) || b.rooms < 2 {
		t.Errorf("summary %v, want %v", got, want)
	}
	e.Room = ""
	if room, x, y := sceneCamera(e.Scene, b.bots, b.world); room != b.bots[0].Room || x != 25 || y != 25 {
		t.Errorf("camera with no Camera line = %s (%d, %d), want the first bot's room", room, x, y)
	}
}

// Every embedded scene names an icon the viewer has; one it has not falls back to its topic's.
func TestSceneIcons(t *testing.T) {
	for _, e := range embeddedScenes() {
		if sceneIcons[e.Icon] == nil {
			t.Errorf("%s names icon %q, which the viewer has not", e.Func, e.Icon)
		}
	}
	e := sceneEntry{Scene: lua.Scene{Icon: "flask", Topic: "Industry"}}
	if sceneIcon(e) != sceneIcons["flask"] {
		t.Error("a scene's own icon is not used")
	}
	e.Icon = "nonesuch"
	if sceneIcon(e) != sceneTopicIcon("Industry") {
		t.Error("an unknown icon does not fall back to the topic's")
	}
}

// "Camera: ROOM TYPE" opens on the structure of that type, or the room's middle when it has none.
func TestSceneCameraOnAStructure(t *testing.T) {
	e, err := findScene("scene_running_factory")
	if err != nil {
		t.Fatal(err)
	}
	b := buildScene(e)
	if b.err != nil {
		t.Fatal(b.err)
	}
	var factory *engine.Entity
	for _, en := range b.world.GetRoom("W9N7").Entities {
		if en.Type == engine.StructureFactory {
			factory = en
		}
	}
	if factory == nil || b.room != "W9N7" || b.x != factory.X || b.y != factory.Y {
		t.Fatalf("camera %s (%d, %d), want on the factory %+v", b.room, b.x, b.y, factory)
	}
	sc := lua.Scene{Room: "W9N7", Target: "nuker", X: 25, Y: 25}
	if room, x, y := sceneCamera(sc, b.bots, b.world); room != "W9N7" || x != 25 || y != 25 {
		t.Errorf("camera on a missing type = %s (%d, %d), want W9N7 (25, 25)", room, x, y)
	}
}
