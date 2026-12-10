package engine

import "testing"

// linkWorld is a level-8 room of Alice's with links at (10,10) holding energy and (11,10)
// holding hub, and a hostile link of Mallory's at (30,30).
func linkWorld(t *testing.T, energy, hub int) (w *World, room *Room, alice string, from, to *Entity) {
	t.Helper()
	w = NewWorld()
	room = &Room{Name: "W2N2", Entities: make(map[string]*Entity)}
	w.Rooms[room.Name] = room
	alice = w.EnsureUser("Alice")
	claimTestController(room, alice, 8)
	from = addTestLink(room, "from", alice, 10, 10, energy)
	to = addTestLink(room, "to", alice, 11, 10, hub)
	addTestLink(room, "hostile", w.EnsureUser("Mallory"), 30, 30, 0)
	return w, room, alice, from, to
}

func addTestLink(room *Room, id, user string, x, y, energy int) *Entity {
	e := &Entity{
		ID: id, Type: StructureLink, Room: room.Name, X: x, Y: y, User: user,
		Hits: 1000, HitsMax: 1000,
		Store:                 map[string]int{ResourceEnergy: energy},
		StoreCapacityResource: map[string]int{ResourceEnergy: LinkCapacity},
	}
	room.Entities[id] = e
	return e
}

// transferEnergy returns the codes of game/structures.js in its order: the amount, the
// target, cooldown, controller level, energy, the target's room, then the other room.
func TestLinkTransferCodes(t *testing.T) {
	w, room, alice, from, to := linkWorld(t, 500, 0)
	other := &Room{Name: "W3N2", Entities: make(map[string]*Entity)}
	w.Rooms[other.Name] = other
	claimTestController(other, alice, 8)
	addTestLink(other, "far", alice, 10, 10, 0)

	cases := []struct {
		name   string
		setup  func()
		target string
		amount int
		want   int
	}{
		{"negative amount", nil, "to", -1, ErrInvalidArgs},
		{"a tired link with a bad target", func() { from.Cooldown = 3 }, "nothing", 0, ErrInvalidTarget},
		{"itself", nil, "from", 0, ErrInvalidTarget},
		{"a tired link with a hostile target", func() { from.Cooldown = 3 }, "hostile", 0, ErrNotOwner},
		{"tired", func() { from.Cooldown = 3 }, "to", 0, ErrTired},
		{"empty", func() { from.Store[ResourceEnergy] = 0 }, "to", 0, ErrNotEnoughResources},
		{"more than it holds", nil, "to", 501, ErrNotEnoughResources},
		{"more than the target has room for", func() { to.Store[ResourceEnergy] = 400 }, "to", 401, ErrFull},
		{"a full target, no amount", func() { to.Store[ResourceEnergy] = LinkCapacity }, "to", 0, OK},
		{"another room", nil, "far", 0, ErrNotInRange},
		{"ok", nil, "to", 100, OK},
	}
	for _, c := range cases {
		from.Cooldown, from.Store[ResourceEnergy], to.Store[ResourceEnergy] = 0, 500, 0
		if c.setup != nil {
			c.setup()
		}
		if got := w.QueueLinkTransfer(alice, LinkTransferRequest{ActorID: from.ID, TargetID: c.target, Amount: c.amount}); got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
		w.pending = nil
	}

	// Below RCL 5 a level 8 room's links are not active.
	room.FindController().Level = 4
	if got := w.QueueLinkTransfer(alice, LinkTransferRequest{ActorID: from.ID, TargetID: "to"}); got != ErrRCLNotEnough {
		t.Errorf("inactive link: got %d, want %d", got, ErrRCLNotEnough)
	}
}

// A full target with no amount given is OK and sends nothing: no cooldown, no loss.
func TestLinkTransferToFullTarget(t *testing.T) {
	w, _, alice, from, to := linkWorld(t, 500, LinkCapacity)
	if code := w.QueueLinkTransfer(alice, LinkTransferRequest{ActorID: from.ID, TargetID: to.ID}); code != OK {
		t.Fatalf("transfer: %d", code)
	}
	w.Step()
	if from.UsedCapacity(ResourceEnergy) != 500 || from.Cooldown != 0 {
		t.Fatalf("sent %d, cooldown %d", 500-from.UsedCapacity(ResourceEnergy), from.Cooldown)
	}
}

// The call fixes the amount: a link that lost energy before its turn sends nothing
// (links/transfer.js), while one that kept it sends what was asked.
func TestLinkTransferAfterWithdraw(t *testing.T) {
	for _, linkFirst := range []bool{false, true} {
		w, room, alice, from, to := linkWorld(t, 100, 0)
		hauler := addTestCreep(w, room, alice, "Hauler", 10, 11, []string{PartCarry, PartMove})
		withdraw := func() {
			if code := w.QueueCreepAction(alice, WithdrawRequest{ActorID: hauler.ID, TargetID: from.ID, ResourceType: ResourceEnergy, Amount: 50}); code != OK {
				t.Fatalf("withdraw: %d", code)
			}
		}
		send := func() {
			if code := w.QueueLinkTransfer(alice, LinkTransferRequest{ActorID: from.ID, TargetID: to.ID}); code != OK {
				t.Fatalf("transfer: %d", code)
			}
		}
		if linkFirst {
			send()
			withdraw()
		} else {
			withdraw()
			send()
		}
		w.Step()
		switch got := to.UsedCapacity(ResourceEnergy); {
		case linkFirst && got != 97:
			t.Errorf("link first: the hub got %d, want 97", got)
		case !linkFirst && got != 0:
			t.Errorf("withdraw first: the hub got %d, want 0", got)
		}
	}
}

// Links run among the creep intents in the order the bot gave them: a creep can take out of a
// hub link the energy another link sent it earlier in the same tick.
func TestLinkTransferBeforeCreepWithdraw(t *testing.T) {
	w, room, alice, from, to := linkWorld(t, 100, 0)
	hauler := addTestCreep(w, room, alice, "Hauler", 11, 11, []string{PartCarry, PartMove})
	if code := w.QueueLinkTransfer(alice, LinkTransferRequest{ActorID: from.ID, TargetID: to.ID}); code != OK {
		t.Fatalf("transfer: %d", code)
	}
	// The hub is empty when the bot calls withdraw, so it queues with an amount the link
	// will only hold once the transfer has run.
	to.Store[ResourceEnergy] = 50
	if code := w.QueueCreepAction(alice, WithdrawRequest{ActorID: hauler.ID, TargetID: to.ID, ResourceType: ResourceEnergy, Amount: 50}); code != OK {
		t.Fatalf("withdraw: %d", code)
	}
	to.Store[ResourceEnergy] = 0
	w.Step()
	if got := hauler.UsedCapacity(ResourceEnergy); got != 50 {
		t.Fatalf("the hauler took %d, want 50", got)
	}
}

// A second call on the same link in a tick replaces the first, and both return OK.
func TestLinkTransferLastCallWins(t *testing.T) {
	w, room, alice, from, to := linkWorld(t, 500, 0)
	far := addTestLink(room, "far", alice, 20, 10, 0)
	for _, target := range []string{to.ID, far.ID} {
		if code := w.QueueLinkTransfer(alice, LinkTransferRequest{ActorID: from.ID, TargetID: target, Amount: 100}); code != OK {
			t.Fatalf("transfer to %s: %d", target, code)
		}
	}
	w.Step()
	if to.UsedCapacity(ResourceEnergy) != 0 || far.UsedCapacity(ResourceEnergy) != 97 || from.Cooldown != 9 {
		t.Fatalf("to %d, far %d, cooldown %d; want 0, 97, 9", to.UsedCapacity(ResourceEnergy), far.UsedCapacity(ResourceEnergy), from.Cooldown)
	}
}
