package engine

import "testing"

// chaser walks each of its creeps toward (goalX, goalY) with MoveTo and attacks any
// adjacent hostile, logging the rooms it was asked about.
type chaser struct {
	user         string
	goalX, goalY int
	rooms        []string
}

func (c *chaser) User() string { return c.user }

func (c *chaser) Tick(v *NPCView) {
	c.rooms = append(c.rooms, v.Room())
	for _, cr := range v.Creeps() {
		for _, o := range v.Objects() {
			if o.Type == TypeCreep && !IsNPC(o.User) && ChebyshevDist(cr.X, cr.Y, o.X, o.Y) <= 1 {
				v.Do(AttackRequest{ActorID: cr.ID, TargetID: o.ID})
			}
		}
		if dir := v.MoveTo(cr.ID, c.goalX, c.goalY, NPCMoveOpts{}); dir != 0 {
			v.Move(cr.ID, dir)
		}
	}
}

func npcWorld(t *testing.T) (*World, *Room) {
	t.Helper()
	w := NewWorld()
	room, err := w.AddFixtureRoom("W1N1", FixtureRoom{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.AddFixtureRoom("W2N1", FixtureRoom{}); err != nil {
		t.Fatal(err)
	}
	return w, room
}

func placeNPC(t *testing.T, w *World, user, room, name string, x, y int, body ...string) *Entity {
	t.Helper()
	c, err := w.PlaceCreep("npc-"+user, room, name, x, y, body)
	if err != nil {
		t.Fatal(err)
	}
	c.User = user
	return c
}

func TestIsNPC(t *testing.T) {
	for user, want := range map[string]bool{InvaderUserID: true, KeeperUserID: true, "u1": false, "": false} {
		if IsNPC(user) != want {
			t.Errorf("IsNPC(%q) = %v", user, !want)
		}
	}
}

// The controller runs once per room holding its finished creeps, its intents land like a
// player's, and MoveTo keeps its path in the creep's memory for ReusePath ticks.
func TestNPCControllerDrivesCreeps(t *testing.T) {
	w, room := npcWorld(t)
	inv := placeNPC(t, w, InvaderUserID, "W1N1", "inv", 10, 10, PartAttack, PartMove)
	unborn := placeNPC(t, w, KeeperUserID, "W2N1", "k", 10, 10, PartMove)
	unborn.Spawning = true
	victim, err := w.PlaceCreep("Bob", "W1N1", "V", 11, 11, []string{PartMove})
	if err != nil {
		t.Fatal(err)
	}
	ctl := &chaser{user: InvaderUserID, goalX: 10, goalY: 20}
	keeper := &chaser{user: KeeperUserID, goalX: 10, goalY: 20}
	w.SetNPCController(InvaderUserID, ctl)
	w.SetNPCController(KeeperUserID, keeper)
	if w.Users[InvaderUserID] != InvaderUsername {
		t.Errorf("invader user named %q", w.Users[InvaderUserID])
	}

	w.Step()
	if victim.Hits != victim.HitsMax-AttackPower {
		t.Errorf("victim hits %d, want an invader's attack", victim.Hits)
	}
	if inv.X != 10 || inv.Y != 11 {
		t.Fatalf("invader at %d,%d, want 10,11", inv.X, inv.Y)
	}
	if len(ctl.rooms) != 1 || ctl.rooms[0] != "W1N1" || len(keeper.rooms) != 0 {
		t.Errorf("controller rooms %v / %v, want [W1N1] / [] (the keeper is still spawning)", ctl.rooms, keeper.rooms)
	}
	mem := inv.NPC
	if mem == nil || mem.Move == nil || mem.Move.Time != w.GameTime || mem.Move.Dest != 20*RoomSize+10 {
		t.Fatalf("move memory %+v", mem)
	}

	checkPathReuse(t, w, room, inv)
}

// checkPathReuse steps three more ticks on the path found last tick, then changes its
// destination.
func checkPathReuse(t *testing.T, w *World, room *Room, inv *Entity) {
	t.Helper()
	found := inv.NPC.Move.Time
	for range 3 {
		w.Step()
	}
	if inv.Y != 14 || inv.NPC.Move.Time != found || inv.NPC.Move.LastMove != w.GameTime {
		t.Errorf("after 4 ticks at y=%d, path found at %d (want %d), last move %d", inv.Y, inv.NPC.Move.Time, found, inv.NPC.Move.LastMove)
	}

	room.Entities[inv.ID].NPC.Move.Dest = 0 // a new destination finds a new path
	w.Step()
	if inv.NPC.Move.Time != w.GameTime {
		t.Error("changed destination kept the old path")
	}
}

// An NPC creep's memory survives a save and load, as a copy.
func TestNPCMemoryPersists(t *testing.T) {
	inv := &Entity{ID: "inv", Type: TypeCreep, NPC: &NPCMemory{SourceID: "s1", Move: &NPCMoveMemory{Dest: 7, Path: []int{1, 2}, Time: 3}}}
	mem := inv.NPC
	st := entityToState(inv)
	back := stateToEntity(st)
	if back.NPC == nil || back.NPC.Move.Dest != mem.Move.Dest || len(back.NPC.Move.Path) != len(inv.NPC.Move.Path) {
		t.Errorf("memory after round trip %+v", back.NPC)
	}
	back.NPC.Move.Path[0] = -1
	if inv.NPC.Move.Path[0] == -1 {
		t.Error("state shares the path slice with the entity")
	}

	if back.NPC.SourceID != "s1" {
		t.Errorf("source id %q", back.NPC.SourceID)
	}
}

// A controller only commands its own creeps.
func TestNPCViewOwnCreepsOnly(t *testing.T) {
	w, _ := npcWorld(t)
	placeNPC(t, w, InvaderUserID, "W1N1", "inv", 10, 10, PartMove)
	other, err := w.PlaceCreep("Bob", "W1N1", "B", 30, 30, []string{PartMove})
	if err != nil {
		t.Fatal(err)
	}
	var codes []int
	w.SetNPCController(InvaderUserID, npcFunc{InvaderUserID, func(v *NPCView) {
		codes = append(codes, v.Move(other.ID, Top), v.Do(SuicideRequest{ActorID: other.ID}))
		if v.Memory(other.ID) != nil {
			t.Error("memory of another user's creep")
		}
		if v.MoveTo(other.ID, 30, 20, NPCMoveOpts{}) != 0 {
			t.Error("MoveTo for another user's creep")
		}
	}})
	w.Step()
	if len(codes) != 2 || codes[0] != ErrNotOwner || codes[1] != ErrNotOwner || other.Y != 30 {
		t.Errorf("codes %v, Bob at y=%d", codes, other.Y)
	}
}

type npcFunc struct {
	user string
	tick func(*NPCView)
}

func (f npcFunc) User() string    { return f.user }
func (f npcFunc) Tick(v *NPCView) { f.tick(v) }

func TestNPCPathHelpers(t *testing.T) {
	w, room := npcWorld(t)
	inv := placeNPC(t, w, InvaderUserID, "W1N1", "inv", 25, 25, PartMove)
	near := &Entity{ID: "near", Type: TypeSource, Room: "W1N1", X: 25, Y: 30}
	far := &Entity{ID: "far", Type: TypeSource, Room: "W1N1", X: 25, Y: 40}
	twin := &Entity{ID: "twin", Type: TypeSource, Room: "W1N1", X: 26, Y: 30}
	room.Entities[near.ID], room.Entities[far.ID], room.Entities[twin.ID] = near, far, twin
	hostile, err := w.PlaceCreep("Bob", "W1N1", "B", 25, 27, []string{PartAttack})
	if err != nil {
		t.Fatal(err)
	}
	w.SetNPCController(InvaderUserID, npcFunc{InvaderUserID, func(v *NPCView) {
		me, _ := v.Object(inv.ID)
		n, _ := v.Object("near")
		f, _ := v.Object("far")
		if got, ok := v.FindClosestByPath(me.X, me.Y, []Entity{f, n}, NPCPathOpts{IgnoreCreeps: true}); !ok || got.ID != "near" {
			t.Errorf("closest by path %q", got.ID)
		}
		if got, ok := v.FindClosestByPath(f.X, f.Y, []Entity{n, f}, NPCPathOpts{}); !ok || got.ID != "far" {
			t.Errorf("object on the start tile not returned first, got %q", got.ID)
		}
		tw, _ := v.Object("twin")
		if got, _ := v.FindClosestByPath(me.X, me.Y, []Entity{n, tw}, NPCPathOpts{IgnoreCreeps: true}); got.ID != "twin" {
			t.Errorf("of two objects beside the path's end, got %q, want the last listed", got.ID)
		}
		if _, ok := v.FindClosestByPath(me.X, me.Y, nil, NPCPathOpts{}); ok {
			t.Error("found something among nothing")
		}
		h, _ := v.Object(hostile.ID)
		dir := v.Flee(me, []Entity{h}, 3)
		if dir == 0 || me.Y+DirDY[dir] >= me.Y {
			t.Errorf("flee direction %d does not lead away from the hostile", dir)
		}
		if !HasActiveBodyparts(h, PartAttack) || HasActiveBodyparts(h, PartHeal) {
			t.Error("HasActiveBodyparts")
		}
	}})
	w.Step()
}
