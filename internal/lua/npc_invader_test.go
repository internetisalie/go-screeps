package lua

import (
	"encoding/json"
	"io/fs"
	"testing"

	"go-screeps/bots"
	"go-screeps/internal/engine"
)

func invaderScript(t *testing.T) *NPCScript {
	t.Helper()
	sub, err := fs.Sub(bots.NPCFS, "npc/invader")
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewNPCScript(engine.InvaderUserID, sub)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func repeat(pairs ...any) []string {
	var out []string
	for i := 0; i < len(pairs); i += 2 {
		for range pairs[i+1].(int) {
			out = append(out, pairs[i].(string))
		}
	}
	return out
}

// The engine's small raid bodies (invaders.go invaderBodies).
var (
	smallMelee  = repeat(engine.PartTough, 2, engine.PartMove, 4, engine.PartRangedAttack, 1, engine.PartWork, 1, engine.PartAttack, 1, engine.PartMove, 1)
	smallRanged = repeat(engine.PartTough, 2, engine.PartMove, 4, engine.PartRangedAttack, 3, engine.PartMove, 1)
	smallHealer = repeat(engine.PartMove, 4, engine.PartHeal, 5, engine.PartMove, 1)
)

type invaderCase struct {
	ticks int
	// fort walls the spawn in: ramparts on one side, walls on the others.
	fort bool
	// players are Bob's creeps as {x offset from the spawn, y offset}; strays are more of them
	// at {x, y}.
	players, strays [][2]int
	// invaders are {x, y, body (0 melee, 1 ranged, 2 healer), hits lost}.
	invaders [][4]int
}

// invaderRaid plays c under Go's invaders or script's and returns the world as saved.
func invaderRaid(t *testing.T, script *NPCScript, c invaderCase) (string, *engine.World) {
	t.Helper()
	w := engine.NewWorld()
	room, err := w.AddFixtureRoom("W5N4", engine.FixtureRoom{Controller: &[2]int{40, 40}})
	if err != nil {
		t.Fatal(err)
	}
	spawn, err := w.SpawnBot("Bob", "W5N4")
	if err != nil {
		t.Fatal(err)
	}
	// A raid tests the invaders, not a starting room's safe mode, which would stop them.
	room.FindController().SafeMode = 0
	if c.fort {
		buildFort(room, spawn, w.UserByName["Bob"])
	}
	placeRaidCreeps(t, w, spawn, c)
	if script != nil {
		w.SetNPCController(engine.InvaderUserID, script)
	}
	for range c.ticks {
		w.Step()
	}
	st, err := json.Marshal(w.ExportState())
	if err != nil {
		t.Fatal(err)
	}
	return string(st), w
}

// buildFort rings spawn at range 2: ramparts on the west, walls on the other sides, and an
// extension in the middle of the west side, the short way in through something not a
// fortification.
func buildFort(room *engine.Room, spawn *engine.Entity, owner string) {
	n := 0
	for dy := -2; dy <= 2; dy++ {
		for dx := -2; dx <= 2; dx++ {
			if max(abs(dx), abs(dy)) != 2 {
				continue
			}
			e := &engine.Entity{ID: "fort" + string(rune('a'+n)), Room: room.Name, X: spawn.X + dx, Y: spawn.Y + dy, Hits: 3000, HitsMax: 300000}
			switch {
			case dx == -2 && dy == 0:
				e.Type, e.User = engine.StructureExtension, owner
			case dx == -2:
				e.Type, e.User = engine.StructureRampart, owner
			default:
				e.Type = engine.StructureWall
			}
			room.Entities[e.ID] = e
			n++
		}
	}
}

func placeRaidCreeps(t *testing.T, w *engine.World, spawn *engine.Entity, c invaderCase) {
	t.Helper()
	place := func(user, name string, x, y int, body []string) *engine.Entity {
		e, err := w.PlaceCreep(user, "W5N4", name, x, y, body)
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	player := []string{engine.PartTough, engine.PartMove}
	for i, p := range c.players {
		place("Bob", "bob"+string(rune('a'+i)), spawn.X+p[0], spawn.Y+p[1], player)
	}
	for i, p := range c.strays {
		place("Bob", "stray"+string(rune('a'+i)), p[0], p[1], player)
	}
	bodies := [][]string{smallMelee, smallRanged, smallHealer}
	for i, inv := range c.invaders {
		place("Invader", "inv"+string(rune('a'+i)), inv[0], inv[1], bodies[inv[2]]).Hits -= inv[3]
	}
}

// The Lua invaders play as the Go ones: closing in and fighting, breaking through a fort by
// ramparts and walls, healers mending the hurt and fleeing when hurt themselves, ranged
// creeps stepping back, and suicide with nothing left to do.
func TestNPCScriptInvaderMatchesGo(t *testing.T) {
	cases := map[string]invaderCase{
		"raid": {
			ticks:    120,
			players:  [][2]int{{3, 0}, {-3, 1}, {0, 4}},
			invaders: [][4]int{{5, 5, 0, 0}, {6, 5, 0, 200}, {5, 6, 1, 0}, {6, 6, 2, 0}, {7, 6, 2, 400}},
		},
		"fort": {
			ticks: 300, fort: true,
			players:  [][2]int{{1, 0}, {0, 1}},
			invaders: [][4]int{{5, 25, 0, 0}, {5, 26, 0, 0}, {6, 25, 1, 0}, {6, 26, 2, 0}},
		},
		// Hostiles exactly at a ranged creep's flee range, tied for weakest, and one at a hurt
		// healer's.
		"edge of flee range": {
			ticks:    3,
			strays:   [][2]int{{10, 13}, {13, 13}, {30, 14}},
			invaders: [][4]int{{10, 10, 1, 0}, {30, 10, 2, 300}},
		},
		// A hurt ranged creep with nothing near falls back on a healer.
		"hurt ranged retreats": {
			ticks:    8,
			strays:   [][2]int{{10, 42}},
			invaders: [][4]int{{10, 30, 1, 600}, {20, 30, 2, 0}},
		},
		"nothing to fight": {
			ticks:    30,
			invaders: [][4]int{{5, 5, 0, 0}, {6, 6, 1, 0}, {7, 7, 2, 0}},
		},
	}
	script := invaderScript(t)
	for name, c := range cases {
		want, gw := invaderRaid(t, nil, c)
		got, _ := invaderRaid(t, script, c)
		if msg := script.LastError(); msg != "" {
			t.Fatalf("%s: script error: %s", name, msg)
		}
		if got != want {
			t.Errorf("%s: Lua invaders diverge from Go:\n%s", name, firstDiff(want, got))
		}
		checkInvaderOutcome(t, name, gw)
	}
}

// checkInvaderOutcome checks the case did what it is there for, so a match is not two AIs
// standing still.
func checkInvaderOutcome(t *testing.T, name string, w *engine.World) {
	t.Helper()
	room := w.Rooms["W5N4"]
	players, invaders, forts := 0, 0, 0
	for _, e := range room.Entities {
		switch {
		case e.Type == engine.TypeCreep && e.User == engine.InvaderUserID:
			invaders++
		case e.Type == engine.TypeCreep:
			players++
		case e.Type == engine.StructureRampart || e.Type == engine.StructureWall:
			forts++
		}
	}
	switch name {
	case "raid":
		if players == 3 {
			t.Errorf("raid: no player creep killed")
		}
	case "fort":
		if forts == 15 && players == 2 {
			t.Errorf("fort: the invaders neither broke in nor killed anyone")
		}
	case "nothing to fight":
		if invaders != 0 {
			t.Errorf("nothing to fight: %d invaders still alive, want suicide", invaders)
		}
	}
}
