package engine

import (
	"maps"
	"strings"
	"testing"
)

// labRoom is W1N1 owned by Owner at RCL 6 with labs at (20,20), (21,21) and (22,22), holding
// the given stores; (20,20) and (22,22) are 2 apart.
func labRoom(t *testing.T, stores ...map[string]int) (*World, *Room, string, []*Entity) {
	t.Helper()
	w, room, owner := terminalRoom(t, 6)
	var labs []*Entity
	for i, store := range stores {
		lab := newBuiltStructure(w, room, owner, StructureLab, 20+i, 20+i)
		for res, n := range store {
			lab.AddStore(res, n)
		}
		room.Entities[lab.ID] = lab
		labs = append(labs, lab)
	}
	return w, room, owner, labs
}

func reaction(kind string, labs []*Entity, l1, l2 int) LabAction {
	return LabAction{Kind: kind, LabID: labs[0].ID, Lab1: labs[l1].ID, Lab2: labs[l2].ID}
}

// runReaction turns 5 of each reagent into 5 of the product and cools the lab down for the
// product's REACTION_TIME.
func TestRunReaction(t *testing.T) {
	w, _, owner, labs := labRoom(t, nil, map[string]int{"H": 10}, map[string]int{"O": 12})
	start := w.GameTime
	if code := w.QueueLabAction(owner, reaction(LabRunReaction, labs, 1, 2)); code != OK {
		t.Fatalf("runReaction: %d", code)
	}
	w.Step()
	if labs[0].Store["OH"] != 5 || labs[1].Store["H"] != 5 || labs[2].Store["O"] != 7 {
		t.Errorf("stores %v %v %v", labs[0].Store, labs[1].Store, labs[2].Store)
	}
	if labs[0].CooldownTime != start+20 {
		t.Errorf("cooldownTime %d, want %d", labs[0].CooldownTime, start+20)
	}
	// The viewer draws the reaction from both reagent labs.
	want := ActionTarget{X: labs[1].X, Y: labs[1].Y, Pair: true, X2: labs[2].X, Y2: labs[2].Y}
	if got := labs[0].ActionLog[LabRunReaction]; got != want {
		t.Errorf("actionLog %+v, want %+v", got, want)
	}
	if code := w.QueueLabAction(owner, reaction(LabRunReaction, labs, 1, 2)); code != ErrTired {
		t.Errorf("runReaction while cooling down: %d, want ERR_TIRED", code)
	}
	w.GameTime = labs[0].CooldownTime
	if code := w.QueueLabAction(owner, reaction(LabRunReaction, labs, 1, 2)); code != OK {
		t.Errorf("runReaction once cooled down: %d", code)
	}
	w.Step()
	if labs[0].Store["OH"] != 10 || labs[1].Store["H"] != 0 || labs[1].LabMineral() != "" {
		t.Errorf("second reaction: %v %v", labs[0].Store, labs[1].Store)
	}
}

// A tick after a reaction, with nothing logged, the snapshot still carries it, its tick and the
// lab's tile, for a viewer that did not see that tick.
func TestRecentActions(t *testing.T) {
	w, _, owner, labs := labRoom(t, nil, map[string]int{"H": 10}, map[string]int{"O": 12})
	if code := w.QueueLabAction(owner, reaction(LabRunReaction, labs, 1, 2)); code != OK {
		t.Fatalf("runReaction: %d", code)
	}
	w.Step()
	reacted := w.GameTime
	w.Step()
	ra, _ := entityToRoomObject(labs[0], w.GameTime).Raw["recentActions"].(map[string]any)
	if ra == nil || ra["tick"] != float64(reacted) || ra["x"] != float64(labs[0].X) || ra["y"] != float64(labs[0].Y) || ra["log"].(map[string]any)[LabRunReaction] == nil {
		t.Errorf("recentActions %v, want the reaction at tick %d", ra, reacted)
	}
}

// runReaction's and reverseReaction's codes, in the order game/structures.js checks them.
func TestReactionCodes(t *testing.T) {
	h, o, u := map[string]int{"H": 10}, map[string]int{"O": 10}, map[string]int{"U": 10}
	cases := []struct {
		name   string
		stores []map[string]int
		action func(labs []*Entity) LabAction
		want   int
	}{
		{"a reagent lab that is the lab", []map[string]int{nil, h, o}, func(l []*Entity) LabAction { return reaction(LabRunReaction, l, 0, 2) }, ErrInvalidTarget},
		{"a reagent that is no lab", []map[string]int{nil, h, o}, func(l []*Entity) LabAction {
			a := reaction(LabRunReaction, l, 1, 2)
			a.Lab2 = "nothing"
			return a
		}, ErrInvalidTarget},
		{"a full lab", []map[string]int{{"OH": 2996}, h, o}, func(l []*Entity) LabAction { return reaction(LabRunReaction, l, 1, 2) }, ErrFull},
		{"4 of a reagent", []map[string]int{nil, {"H": 4}, o}, func(l []*Entity) LabAction { return reaction(LabRunReaction, l, 1, 2) }, ErrNotEnoughResources},
		{"no reaction", []map[string]int{nil, h, h}, func(l []*Entity) LabAction { return reaction(LabRunReaction, l, 1, 2) }, ErrInvalidArgs},
		{"a lab holding another product", []map[string]int{{"UH": 5}, h, o}, func(l []*Entity) LabAction { return reaction(LabRunReaction, l, 1, 2) }, ErrInvalidArgs},
		{"reverse into one lab", []map[string]int{{"OH": 10}, nil, nil}, func(l []*Entity) LabAction { return reaction(LabReverseReaction, l, 1, 1) }, ErrInvalidArgs},
		{"reverse with 4", []map[string]int{{"OH": 4}, nil, nil}, func(l []*Entity) LabAction { return reaction(LabReverseReaction, l, 1, 2) }, ErrNotEnoughResources},
		{"reverse into a lab holding U", []map[string]int{{"OH": 10}, u, nil}, func(l []*Entity) LabAction { return reaction(LabReverseReaction, l, 1, 2) }, ErrInvalidArgs},
		{"reverse into a full lab", []map[string]int{{"OH": 10}, {"H": 2996}, nil}, func(l []*Entity) LabAction { return reaction(LabReverseReaction, l, 1, 2) }, ErrFull},
	}
	for _, c := range cases {
		w, _, owner, labs := labRoom(t, c.stores...)
		if got := w.QueueLabAction(owner, c.action(labs)); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
	w, room, owner, labs := labRoom(t, nil, h, o, u)
	room.FindController().Level = 7 // a fourth lab is active
	if got := w.QueueLabAction(owner, reaction(LabRunReaction, labs, 1, 3)); got != ErrNotInRange {
		t.Errorf("a reagent lab 3 away: %d, want ERR_NOT_IN_RANGE", got)
	}
	room.FindController().Level = 5
	if got := w.QueueLabAction(owner, reaction(LabRunReaction, labs, 1, 2)); got != ErrRCLNotEnough {
		t.Errorf("at RCL 5: %d, want ERR_RCL_NOT_ENOUGH", got)
	}
	if got := w.QueueLabAction(w.EnsureUser("Other"), reaction(LabRunReaction, labs, 1, 2)); got != ErrNotOwner {
		t.Errorf("another player's lab: %d, want ERR_NOT_OWNER", got)
	}
}

// reverseReaction splits 5 of the compound into its reagents, taking the first of
// REACTIONS' pairs the two labs can hold.
func TestReverseReaction(t *testing.T) {
	w, _, owner, labs := labRoom(t, map[string]int{"OH": 10}, nil, nil)
	start := w.GameTime
	if code := w.QueueLabAction(owner, reaction(LabReverseReaction, labs, 1, 2)); code != OK {
		t.Fatalf("reverseReaction: %d", code)
	}
	w.Step()
	if labs[0].Store["OH"] != 5 || labs[1].Store["H"] != 5 || labs[2].Store["O"] != 5 || labs[0].CooldownTime != start+20 {
		t.Errorf("stores %v %v %v, cooldownTime %d", labs[0].Store, labs[1].Store, labs[2].Store, labs[0].CooldownTime)
	}
	w, _, owner, labs = labRoom(t, map[string]int{"OH": 10}, map[string]int{"O": 5}, nil)
	w.QueueLabAction(owner, reaction(LabReverseReaction, labs, 1, 2))
	w.Step()
	if labs[1].Store["O"] != 10 || labs[2].Store["H"] != 5 {
		t.Errorf("with O in lab1: %v %v", labs[1].Store, labs[2].Store)
	}
}

// A lab runs runReaction and not reverseReaction when both are queued, as labs/intents.js.
func TestRunReactionBeatsReverse(t *testing.T) {
	w, _, owner, labs := labRoom(t, map[string]int{"OH": 10}, map[string]int{"H": 10}, map[string]int{"O": 10})
	w.QueueLabAction(owner, reaction(LabReverseReaction, labs, 1, 2))
	w.QueueLabAction(owner, reaction(LabRunReaction, labs, 1, 2))
	w.Step()
	if labs[0].Store["OH"] != 15 || labs[1].Store["H"] != 5 {
		t.Errorf("stores %v %v", labs[0].Store, labs[1].Store)
	}
}

func labCreep(t *testing.T, w *World, x int, body ...string) *Entity {
	t.Helper()
	c, err := w.PlaceCreep("Owner", "W1N1", "c", x, 20, body)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func boosts(c *Entity) []string {
	out := make([]string, len(c.Body))
	for i, p := range c.Body {
		out[i] = p.Boost
	}
	return out
}

// boostCreep boosts the parts the lab's mineral fits, from the back but TOUGH from the front,
// 30 of the mineral and 20 energy a part, up to bodyPartsCount.
func TestBoostCreep(t *testing.T) {
	w, _, owner, labs := labRoom(t, map[string]int{"KH": 70, "energy": 1000})
	c := labCreep(t, w, 21, PartCarry, PartCarry, PartCarry, PartMove)
	if code := w.QueueLabAction(owner, LabAction{Kind: LabBoostCreep, LabID: labs[0].ID, CreepID: c.ID}); code != OK {
		t.Fatalf("boostCreep: %d", code)
	}
	w.Step()
	if got := boosts(c); got[0] != "" || got[1] != "KH" || got[2] != "KH" || c.StoreCapacity != 250 {
		t.Errorf("boosts %v, capacity %d; want the last two CARRY, 250", got, c.StoreCapacity)
	}
	if labs[0].Store["KH"] != 10 || labs[0].Store["energy"] != 960 {
		t.Errorf("lab %v, want 10 KH and 960 energy", labs[0].Store)
	}

	w, _, owner, labs = labRoom(t, map[string]int{"GO": 300, "energy": 1000})
	c = labCreep(t, w, 21, PartTough, PartTough, PartMove)
	w.QueueLabAction(owner, LabAction{Kind: LabBoostCreep, LabID: labs[0].ID, CreepID: c.ID, BodyParts: 1})
	w.Step()
	if got := boosts(c); got[0] != "GO" || got[1] != "" {
		t.Errorf("TOUGH boosts %v, want the first only", got)
	}
}

func TestBoostCreepCodes(t *testing.T) {
	cases := []struct {
		name  string
		store map[string]int
		x     int
		body  []string
		parts int
		want  int
	}{
		{"out of range", map[string]int{"KH": 30, "energy": 20}, 22, []string{PartCarry}, 0, ErrNotInRange},
		{"19 energy", map[string]int{"KH": 30, "energy": 19}, 21, []string{PartCarry}, 0, ErrNotEnoughResources},
		{"29 of the mineral", map[string]int{"KH": 29, "energy": 20}, 21, []string{PartCarry}, 0, ErrNotEnoughResources},
		{"no part it boosts", map[string]int{"KH": 30, "energy": 20}, 21, []string{PartMove}, 0, ErrNotFound},
		{"more parts than it has", map[string]int{"KH": 90, "energy": 60}, 21, []string{PartCarry, PartCarry}, 3, ErrNotFound},
	}
	for _, c := range cases {
		w, _, owner, labs := labRoom(t, c.store)
		creep := labCreep(t, w, c.x, c.body...)
		if got := w.QueueLabAction(owner, LabAction{Kind: LabBoostCreep, LabID: labs[0].ID, CreepID: creep.ID, BodyParts: c.parts}); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
}

// unboostCreep strips every boost, drops 15 of each compound per part at the creep's feet, and
// cools the lab down for the compounds' reaction times.
func TestUnboostCreep(t *testing.T) {
	w, room, owner, labs := labRoom(t, nil)
	c := labCreep(t, w, 21, PartCarry, PartCarry, PartWork, PartMove)
	c.Body[0].Boost, c.Body[1].Boost, c.Body[2].Boost = "KH", "KH", "XGH2O"
	c.recalcBody()
	if code := w.QueueLabAction(owner, LabAction{Kind: LabUnboostCreep, LabID: labs[0].ID, CreepID: c.ID}); code != OK {
		t.Fatalf("unboostCreep: %d", code)
	}
	start := w.GameTime
	w.Step()
	if creepBoosted(c) || c.StoreCapacity != 100 {
		t.Errorf("boosts %v, capacity %d", boosts(c), c.StoreCapacity)
	}
	dropped := map[string]int{}
	for _, e := range room.Entities {
		if e.Type == TypeResource && e.X == 21 && e.Y == 20 {
			dropped[e.ResourceType] += e.Amount
		}
	}
	// 15 a part, less the 1 a pile decays the tick it drops (energy/tick.js runs on it too).
	if !maps.Equal(dropped, map[string]int{"KH": 29, "XGH2O": 14}) {
		t.Errorf("dropped %v", dropped)
	}
	// 2 KH parts × 10 ticks × 3, and 1 XGH2O part × 140 × 3.
	if want := start + 2*10*3 + 140*3; labs[0].CooldownTime != want {
		t.Errorf("cooldownTime %d, want %d", labs[0].CooldownTime, want)
	}
	if code := w.QueueLabAction(owner, LabAction{Kind: LabUnboostCreep, LabID: labs[0].ID, CreepID: c.ID}); code != ErrTired {
		t.Errorf("unboost while cooling down: %d, want ERR_TIRED", code)
	}
	w.GameTime = labs[0].CooldownTime
	if code := w.QueueLabAction(owner, LabAction{Kind: LabUnboostCreep, LabID: labs[0].ID, CreepID: c.ID}); code != ErrNotFound {
		t.Errorf("unboost a creep with no boosts: %d, want ERR_NOT_FOUND", code)
	}
}

// labEvents are the world's lab events, newest first.
func labEvents(w *World) []WorldEvent {
	var out []WorldEvent
	for _, ev := range w.RecentEvents(0) {
		if ev.Kind == EventLab {
			out = append(out, ev)
		}
	}
	return out
}

// A lab's first reaction of a product is an event, at the lab; the next of the same product is
// not, and one of another product is.
func TestReactionEvents(t *testing.T) {
	w, _, owner, labs := labRoom(t, nil, map[string]int{"H": 20}, map[string]int{"O": 20})
	for range 2 {
		if code := w.QueueLabAction(owner, reaction(LabRunReaction, labs, 1, 2)); code != OK {
			t.Fatalf("runReaction: %d", code)
		}
		w.Step()
		w.GameTime = labs[0].CooldownTime
	}
	evs := labEvents(w)
	if len(evs) != 1 || !strings.Contains(evs[0].Message, "lab began OH from O and H") {
		t.Fatalf("events %+v, want one that the lab began OH from O and H", evs)
	}
	if ev := evs[0]; !ev.HasTile || ev.X != labs[0].X || ev.Y != labs[0].Y {
		t.Errorf("event at %d,%d (tile %v), want the lab's", ev.X, ev.Y, ev.HasTile)
	}
	for i, store := range []map[string]int{{}, {"U": 10}, {"H": 10}} {
		labs[i].Store = store
		labs[i].syncLabStore()
	}
	if code := w.QueueLabAction(owner, reaction(LabRunReaction, labs, 1, 2)); code != OK {
		t.Fatalf("runReaction UH: %d", code)
	}
	w.Step()
	if evs := labEvents(w); len(evs) != 2 || !strings.Contains(evs[0].Message, "began UH from U and H") {
		t.Errorf("events %+v, want UH begun", evs)
	}
}

// A boost is an event at the creep: its parts and the compound.
func TestBoostEvent(t *testing.T) {
	w, _, owner, labs := labRoom(t, map[string]int{"KH": 70, "energy": 1000})
	c := labCreep(t, w, 21, PartCarry, PartCarry, PartCarry, PartMove)
	w.QueueLabAction(owner, LabAction{Kind: LabBoostCreep, LabID: labs[0].ID, CreepID: c.ID})
	w.Step()
	evs := labEvents(w)
	if len(evs) != 1 || !strings.Contains(evs[0].Message, "boosted "+c.Name+": 2 CARRY with KH") || evs[0].X != c.X || evs[0].Y != c.Y {
		t.Errorf("events %+v, want %s boosted: 2 CARRY with KH, at the creep", evs, c.Name)
	}
}
