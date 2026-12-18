package ui

import (
	"strings"
	"testing"

	"go-screeps/internal/engine"
	"go-screeps/internal/lua"
	"go-screeps/internal/screeps"

	"github.com/bankai-tensei/gowaku/gowakutest"
)

// selectedCard is the dump of the world view with the object at obj's tile selected among
// the test scene's objects and extra.
func selectedCard(t *testing.T, obj screeps.RoomObject, extra ...screeps.RoomObject) string {
	t.Helper()
	sc, _, _ := testScene(t)
	return selectedIn(t, sc, obj, extra...)
}

// selectedIn is selectedCard in sc.
func selectedIn(t *testing.T, sc *worldScene, obj screeps.RoomObject, extra ...screeps.RoomObject) string {
	t.Helper()
	sc.snap.Objects = append(append(sc.snap.Objects, obj), extra...)
	sc.cam.SelectedX, sc.cam.SelectedY = obj.X, obj.Y
	var m worldModel
	return gowakutest.New(t, worldHost{model: &m, scene: sc}, gowakutest.Options{Fonts: testFonts, Width: 1280, Height: 800, Theme: viewerTheme(), Dark: true}).Dump()
}

func wantDump(t *testing.T, dump string, want, unwanted []string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(dump, w) {
			t.Errorf("no %q:\n%s", w, dump)
		}
	}
	for _, w := range unwanted {
		if strings.Contains(dump, w) {
			t.Errorf("shows %q:\n%s", w, dump)
		}
	}
}

// A power spawn's card says whether it is processing, shows its energy and power against
// their capacities, its owner's GPL and what it has processed; its store is not repeated.
func TestSelectionCardPowerSpawn(t *testing.T) {
	ps := func(raw map[string]any) screeps.RoomObject {
		return screeps.RoomObject{
			ID: "ps", Type: "powerSpawn", User: "u1", X: 5, Y: 5, Hits: 5000, HitsMax: 5000,
			Store: map[string]any{"energy": 2800.0, "power": 96.0}, Raw: raw,
		}
	}
	dump := selectedCard(t, ps(map[string]any{
		"processed": 104.0, "ownerPower": 4104.0, "actionLog": map[string]any{"processPower": map[string]any{"x": 5.0, "y": 5.0}},
	}))
	wantDump(t, dump, []string{
		"Processing", "1 power + 50 energy a tick", "2,800 / 5,000", "96 / 100", "GPL 2",
		"104 / 5,000 power to GPL 3", "Processed here", "104",
	}, []string{"Idle", "Store"})
	dump = selectedCard(t, ps(map[string]any{"ownerPower": 999.0}))
	wantDump(t, dump, []string{"Idle", "GPL 0", "999 / 1,000 power to GPL 1"}, []string{"Processing"})
}

// A power bank's card shows its power and decay, each player whose creeps beside it attack it
// with the damage of their live ATTACK parts, and when it breaks at that rate.
func TestSelectionCardPowerBank(t *testing.T) {
	bank := screeps.RoomObject{
		ID: "pb", Type: "powerBank", X: 10, Y: 10, Hits: 100000, HitsMax: engine.PowerBankHits,
		Store: map[string]any{"power": 3000.0}, Raw: map[string]any{"ticksToDecay": 4677.0},
	}
	part := func(typ string, hits float64) map[string]any { return map[string]any{"type": typ, "hits": hits} }
	creep := func(id, user string, x, y int, body ...any) screeps.RoomObject {
		return screeps.RoomObject{ID: id, Type: "creep", User: user, X: x, Y: y, Raw: map[string]any{"body": body}}
	}
	dump := selectedCard(t, bank)
	wantDump(t, dump, []string{"3,000 power", "4,677", "No creeps attacking it", "Returns half its damage"}, []string{"Attacked by"})

	dump = selectedCard(t, bank,
		creep("a1", "u1", 11, 11, part("attack", 100), part("attack", 100), part("attack", 0), part("move", 100)),
		creep("a2", "u1", 9, 10, part("attack", 100)),
		creep("far", "u1", 12, 10, part("attack", 100)), // two tiles off: not attacking
		creep("h1", "u2", 10, 9, part("heal", 100)),     // no ATTACK parts
	)
	// 3 live ATTACK parts beside it: 90 hits a tick, 100,000 hits in 1,112 ticks.
	wantDump(t, dump, []string{"Attacked by u1", "90 hits a tick", "~1,112 ticks"}, []string{"u2", "No creeps attacking"})
}

// A power creep's card shows its level and class, its life left, its ops, each power with
// its cooldown, and whether its room has powers enabled.
func TestSelectionCardPowerCreep(t *testing.T) {
	pc := func(enabled bool) string {
		sc, _, _ := testScene(t)
		for i, o := range sc.snap.Objects {
			if o.Type == "controller" {
				sc.snap.Objects[i].Raw = map[string]any{"isPowerEnabled": enabled}
			}
		}
		return selectedIn(t, sc, screeps.RoomObject{
			ID: "pc", Type: "powerCreep", Name: "operator_1", User: "u1", X: 5, Y: 5, Hits: 2000, HitsMax: 2000,
			Store: map[string]any{"ops": 7.0},
			Raw: map[string]any{
				"className": "operator", "level": 1.0, "ageTime": float64(sc.snap.GameTime + 4648), "storeCapacity": 200.0,
				"powers": map[string]any{
					"GENERATE_OPS":  map[string]any{"level": 1.0, "cooldown": 18.0, "cooldownMax": 50.0, "effect": 1.0},
					"OPERATE_SPAWN": map[string]any{"level": 1.0, "cooldown": 0.0, "cooldownMax": 300.0},
				},
			},
		})
	}
	dump := pc(true)
	wantDump(t, dump, []string{
		"Level 1", "Operator", "TTL", "7 / 200", "Generate ops", "+1 ops", "18", "Operate spawn", "Ready",
		"Room powers enabled",
	}, []string{"Body (", "Store", "not enabled"})
	wantDump(t, pc(false), []string{"Room powers not enabled"}, nil)
}

// An observer's card names the room it observes this tick, or the room it last observed and how
// long ago, or says it is idle.
func TestSelectionCardObserver(t *testing.T) {
	obs := func(raw map[string]any) screeps.RoomObject {
		return screeps.RoomObject{ID: "ob", Type: "observer", User: "u1", X: 5, Y: 5, Hits: 500, HitsMax: 500, Raw: raw}
	}
	wantDump(t, selectedCard(t, obs(map[string]any{"observeRoom": "W10N7"})), []string{"Observing W10N7", "Range 10 rooms"}, []string{"Idle"})
	wantDump(t, selectedCard(t, obs(map[string]any{"lastObserved": "W8N7", "lastObservedAgo": 240.0})),
		[]string{"Observed W8N7", "240 ticks ago", "Range 10 rooms"}, []string{"Idle", "Observing"})
	wantDump(t, selectedCard(t, obs(map[string]any{"observeRoom": "W10N7", "lastObserved": "W10N7", "lastObservedAgo": 1.0})),
		[]string{"Observing W10N7"}, []string{"ago"})
	wantDump(t, selectedCard(t, obs(nil)), []string{"Idle", "Range 10 rooms"}, []string{"Observ"})
}

// The Bots rail lists a bot's power creeps: level, and life and ops once spawned.
func TestColonyCardPowerCreeps(t *testing.T) {
	bs := lua.BotSummary{Username: "Starter", HomeRoom: "W9N7", RCL: 8, PowerCreeps: []engine.PowerCreepStatus{
		{Name: "op_a", Level: 3, Spawned: true, Room: "W9N7", TTL: 4894, Ops: 2},
		{Name: "op_b", Level: 1},
	}}
	dump := gowakutest.New(t, colonyCard{summary: bs, th: viewerTheme().Dark}, gowakutest.Options{Fonts: testFonts, Width: 280, Height: 200, Theme: viewerTheme(), Dark: true}).Dump()
	wantDump(t, dump, []string{"op_a", "Op 3", "TTL 4,894", "2 ops", "op_b", "Op 1", "not spawned"}, nil)
}

// The top bar shows the GPL once the bot has processed power.
func TestGPLGauge(t *testing.T) {
	if gplGauge(lua.EmpireStats{GPLTotal: 1000}, gclGaugeWidth, viewerTheme().Dark) != nil {
		t.Error("a GPL gauge before any power is processed")
	}
	g := gplGauge(lua.EmpireStats{GPLLevel: 2, GPLProgress: 104, GPLTotal: 5000}, gclGaugeWidth, viewerTheme().Dark)
	if g == nil {
		t.Fatal("no GPL gauge at GPL 2")
	}
	dump := gowakutest.New(t, g, gowakutest.Options{Fonts: testFonts, Width: 200, Height: 40, Theme: viewerTheme(), Dark: true}).Dump()
	wantDump(t, dump, []string{"GPL 2"}, nil)
}

func TestPowerName(t *testing.T) {
	for in, want := range map[string]string{"GENERATE_OPS": "Generate ops", "OPERATE_SPAWN": "Operate spawn", "": ""} {
		if got := powerName(in); got != want {
			t.Errorf("powerName(%q) = %q, want %q", in, got, want)
		}
	}
}
