package ui

import (
	"slices"
	"testing"

	"go-screeps/internal/screeps"
)

func TestDetailsKeepEmptyCreepComponents(t *testing.T) {
	obj := screeps.RoomObject{Type: "creep", Raw: map[string]any{"body": []any{map[string]any{"type": "carry"}}, "ageTime": float64(110)}}
	d := describeEntity(obj, 100)
	if d.creep == nil || d.creep.fatigue != 0 || d.creep.ttl != 10 || d.store == nil || d.store.capacity != 50 || d.store.contents != "Empty" {
		t.Fatalf("empty carrier: %+v", d)
	}
	d = describeEntity(screeps.RoomObject{Type: "road"}, 100)
	if d.creep != nil || d.store != nil {
		t.Fatalf("road gained creep or store component: %+v", d)
	}
}

func TestDetailsSiteProgressAndCooldowns(t *testing.T) {
	site := describeEntity(screeps.RoomObject{Type: "constructionSite", Raw: map[string]any{
		"structureType": "extension", "progress": float64(1200), "progressTotal": float64(3000),
	}}, 100)
	if s := site.site; s == nil || s.structureType != "extension" || s.progress != 1200 || s.total != 3000 {
		t.Fatalf("site: %+v", site.site)
	}
	link := describeEntity(screeps.RoomObject{Type: "link", Raw: map[string]any{"cooldown": float64(12)}}, 100)
	if c := link.cooldown; c == nil || c.remaining != 12 || c.full != 49 {
		t.Fatalf("link cooldown: %+v", link.cooldown)
	}
	ready := describeEntity(screeps.RoomObject{Type: "extractor", Raw: map[string]any{}}, 100)
	if c := ready.cooldown; c == nil || c.remaining != 0 || c.full != 5 {
		t.Fatalf("ready extractor: %+v", ready.cooldown)
	}
	if tower := describeEntity(screeps.RoomObject{Type: "tower"}, 100); tower.cooldown != nil || tower.site != nil {
		t.Fatalf("tower gained a cooldown or site: %+v", tower)
	}
	ctrl := describeEntity(screeps.RoomObject{Type: "controller", Raw: map[string]any{"safeModeCooldown": float64(600)}}, 100)
	if ctrl.controller.safeModeCooldown != 500 {
		t.Fatalf("safe mode cooldown: %d", ctrl.controller.safeModeCooldown)
	}
}

func TestTileCost(t *testing.T) {
	users := map[string]string{"u1": "Alpha"}
	cases := []struct {
		terrain string
		objs    []screeps.RoomObject
		path    string
		fatigue string
	}{
		{"plain", nil, "Path cost: 1", "Terrain: plain • Fatigue 2 per part"},
		{"swamp", []screeps.RoomObject{{Type: "road"}}, "Path cost: 1 (road)", "Terrain: swamp • Fatigue 1 per part"},
		{"swamp", nil, "Path cost: 5", "Terrain: swamp • Fatigue 10 per part"},
		{"wall", []screeps.RoomObject{{Type: "road"}}, "Path cost: 1 (road)", "Terrain: wall • Fatigue 1 per part"},
		{"wall", nil, "Path cost: 255 (wall)", "Terrain: wall"},
		{"plain", []screeps.RoomObject{{Type: "spawn", User: "u1"}, {Type: "rampart", User: "u1"}}, "Path cost: 255 (spawn)", "Terrain: plain"},
		{"swamp", []screeps.RoomObject{{Type: "rampart", User: "u1"}, {Type: "creep"}}, "Path cost: 255 (rampart) • 5 for Alpha • creep here", "Terrain: swamp • Fatigue 10 per part"},
		{"plain", []screeps.RoomObject{{Type: "rampart", User: "u1", Raw: map[string]any{"isPublic": true}}}, "Path cost: 1", "Terrain: plain • Fatigue 2 per part"},
		{"plain", []screeps.RoomObject{{Type: "constructionSite", User: "u1", Raw: map[string]any{"structureType": "extension"}}}, "Path cost: 1 • 255 for Alpha (extension site)", "Terrain: plain • Fatigue 2 per part"},
		{"plain", []screeps.RoomObject{{Type: "constructionSite", User: "u1", Raw: map[string]any{"structureType": "road"}}}, "Path cost: 1", "Terrain: plain • Fatigue 2 per part"},
	}
	for _, c := range cases {
		got := tileCostOf(c.terrain, c.objs, users)
		if got.pathLine() != c.path || got.terrainLine(c.terrain) != c.fatigue {
			t.Errorf("%s %+v: got %q / %q, want %q / %q", c.terrain, c.objs, got.pathLine(), got.terrainLine(c.terrain), c.path, c.fatigue)
		}
	}
}

// boostEffects names each part and action a compound boosts with its multiplier.
func TestBoostEffects(t *testing.T) {
	cases := map[string][]string{
		"KH":    {"carry capacity ×2"},
		"XGH2O": {"work upgrade ×2"},
		"GO":    {"tough damage ×0.7"},
		"K":     nil,
	}
	for res, want := range cases {
		if got := boostEffects(res); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", res, got, want)
		}
	}
}
