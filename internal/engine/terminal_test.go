package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// terminalRoom is W1N1 owned by Owner at the given RCL.
func terminalRoom(t *testing.T, level int) (*World, *Room, string) {
	t.Helper()
	w := NewWorld()
	ctrlAt := [2]int{40, 40}
	room, err := w.AddFixtureRoom("W1N1", FixtureRoom{Controller: &ctrlAt})
	if err != nil {
		t.Fatal(err)
	}
	owner := w.EnsureUser("Owner")
	ctrl := room.FindController()
	ctrl.User, ctrl.Level = owner, level
	return w, room, owner
}

// A terminal can be placed from RCL 6, one per room, as CONTROLLER_STRUCTURES has it.
func TestTerminalSiteNeedsRCL6(t *testing.T) {
	w, _, owner := terminalRoom(t, 5)
	if _, code := w.CreateConstructionSite(owner, "W1N1", 20, 20, StructureTerminal); code != ErrRCLNotEnough {
		t.Errorf("terminal site at RCL 5: %d, want ERR_RCL_NOT_ENOUGH", code)
	}
	w.GetRoom("W1N1").FindController().Level = 6
	if _, code := w.CreateConstructionSite(owner, "W1N1", 20, 20, StructureTerminal); code != OK {
		t.Errorf("terminal site at RCL 6: %d, want OK", code)
	}
	if _, code := w.CreateConstructionSite(owner, "W1N1", 22, 20, StructureTerminal); code != ErrRCLNotEnough {
		t.Errorf("second terminal site at RCL 6: %d, want ERR_RCL_NOT_ENOUGH", code)
	}
	site := &Entity{Type: TypeConstructionSite, User: owner, StructureType: StructureTerminal}
	if !site.IsObstacle(owner) {
		t.Error("its owner's terminal site does not block its creeps")
	}
	if ConstructionCost[StructureTerminal] != 100000 {
		t.Errorf("terminal cost %d, want 100000", ConstructionCost[StructureTerminal])
	}
}

// A built terminal has TERMINAL_HITS and holds TERMINAL_CAPACITY of any mix of resources
// while its owner holds the room at RCL 6+; below that it keeps what it has and takes nothing.
func TestTerminalStore(t *testing.T) {
	w, room, owner := terminalRoom(t, 6)
	term := newBuiltStructure(w, room, owner, StructureTerminal, 20, 20)
	room.Entities[term.ID] = term
	if term.Hits != 3000 || term.HitsMax != 3000 || term.StoreCapacity != 300000 {
		t.Fatalf("built terminal: hits %d/%d, capacity %d; want 3000/3000, 300000", term.Hits, term.HitsMax, term.StoreCapacity)
	}
	if cost := npcCostMatrix(room, "", NPCPathOpts{}).Get(20, 20); cost != 255 {
		t.Errorf("an NPC path costs the terminal's tile %d, want 255", cost)
	}
	term.AddStore(ResourceEnergy, 200000)
	term.AddStore(ResourceHydrogen, 90000)
	if got := term.FreeCapacity(ResourceUtrium); got != 10000 {
		t.Errorf("free for U with 290,000 of energy and H: %d, want 10000", got)
	}
	ctrl := room.FindController()
	ctrl.Level = 5
	w.Step()
	if term.StoreCapacity != 0 || term.Store[ResourceHydrogen] != 90000 {
		t.Errorf("at RCL 5: capacity %d, H %d; want 0, 90000 kept", term.StoreCapacity, term.Store[ResourceHydrogen])
	}
	ctrl.Level = 6
	w.Step()
	if term.StoreCapacity != TerminalCapacity {
		t.Errorf("back at RCL 6: capacity %d, want %d", term.StoreCapacity, TerminalCapacity)
	}
}

// A db.json terminal imports with its store and cooldownTime, and both survive a save and load.
func TestTerminalImportRoundTrip(t *testing.T) {
	terrain := make([]byte, RoomSize*RoomSize)
	for i := range terrain {
		terrain[i] = '0'
	}
	db := `{"collections": [
		{"name": "rooms.terrain", "data": [{"room": "W9N7", "terrain": "` + string(terrain) + `"}]},
		{"name": "rooms.objects", "data": [
			{"_id": "c1", "room": "W9N7", "type": "controller", "x": 30, "y": 30, "level": 6, "user": "u1"},
			{"_id": "t1", "room": "W9N7", "type": "terminal", "x": 20, "y": 20, "user": "u1",
			 "store": {"energy": 5000, "O": 700}, "cooldownTime": 1234}
		]}
	]}`
	path := filepath.Join(t.TempDir(), "db.json")
	if err := os.WriteFile(path, []byte(db), 0o644); err != nil {
		t.Fatal(err)
	}
	w := NewWorld()
	if err := w.ImportFullDBJSON(path); err != nil {
		t.Fatal(err)
	}
	check := func(stage string, w *World) {
		t.Helper()
		term := w.GetRoom("W9N7").Entities["t1"]
		if term == nil || term.Type != StructureTerminal {
			t.Fatalf("%s: no terminal t1", stage)
		}
		if term.HitsMax != TerminalHits || term.StoreCapacity != TerminalCapacity || term.Store[ResourceOxygen] != 700 ||
			term.Store[ResourceEnergy] != 5000 || term.CooldownTime != 1234 {
			t.Errorf("%s: hitsMax %d, capacity %d, store %v, cooldownTime %d", stage, term.HitsMax, term.StoreCapacity, term.Store, term.CooldownTime)
		}
		if !term.IsStructure() {
			t.Errorf("%s: terminal is not a structure", stage)
		}
	}
	check("imported", w)
	w2 := NewWorld()
	if err := w2.ImportState(w.ExportState()); err != nil {
		t.Fatal(err)
	}
	check("saved and loaded", w2)
}

// utils.js calcTerminalEnergyCost and calcRoomsDistance.
func TestTerminalEnergyCost(t *testing.T) {
	for _, c := range []struct{ amount, dist, want int }{
		{1000, 0, 0}, {1000, 1, 33}, {1000, 10, 284}, {100, 2, 7}, {50000, 30, 31607},
	} {
		if got := TerminalEnergyCost(c.amount, c.dist); got != c.want {
			t.Errorf("cost of %d over %d rooms: %d, want %d", c.amount, c.dist, got, c.want)
		}
	}
	for _, c := range []struct {
		a, b string
		want int
	}{{"W0N0", "E0N0", 1}, {"W0N0", "W0S0", 1}, {"W2N3", "E1S1", 5}, {"W1N1", "W1N1", 0}} {
		if got, ok := RoomLinearDistance(c.a, c.b); !ok || got != c.want {
			t.Errorf("distance %s to %s: %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

// sendWorld is W1N1 and W3N1 (two rooms apart), each held at RCL 6 by its own player with a
// terminal: A's holds 10,000 energy and 5,000 H, B's 10,000 energy.
func sendWorld(t *testing.T) (w *World, a, b *Entity) {
	t.Helper()
	w = NewWorld()
	for i, name := range []string{"W1N1", "W3N1"} {
		ctrlAt := [2]int{40, 40}
		room, err := w.AddFixtureRoom(name, FixtureRoom{Controller: &ctrlAt})
		if err != nil {
			t.Fatal(err)
		}
		user := w.EnsureUser([]string{"Alice", "Bob"}[i])
		ctrl := room.FindController()
		ctrl.User, ctrl.Level = user, 6
		term := newBuiltStructure(w, room, user, StructureTerminal, 20, 20)
		term.AddStore(ResourceEnergy, 10000)
		room.Entities[term.ID] = term
		if i == 0 {
			term.AddStore(ResourceHydrogen, 5000)
			a = term
		} else {
			b = term
		}
	}
	return w, a, b
}

// StructureTerminal.send's codes, in game/structures.js's order.
func TestTerminalSendCodes(t *testing.T) {
	w, a, _ := sendWorld(t)
	send := func(res string, amount int, to, desc string) int {
		return w.QueueTerminalSend(a.User, TerminalSendRequest{ActorID: a.ID, ResourceType: res, Amount: amount, TargetRoom: to, Description: desc})
	}
	long := strings.Repeat("x", 101)
	for _, c := range []struct {
		name string
		code int
		want int
	}{
		{"a lower-case room", send(ResourceHydrogen, 100, "w3n1", ""), ErrInvalidArgs},
		{"an unknown resource", send("nonsense", 100, "W3N1", ""), ErrInvalidArgs},
		{"more than held", send(ResourceHydrogen, 5001, "W3N1", ""), ErrNotEnoughResources},
		{"energy and its cost", send(ResourceEnergy, 9900, "W3N1", ""), ErrNotEnoughResources},
		{"a long description", send(ResourceHydrogen, 100, "W3N1", long), ErrInvalidArgs},
		{"a valid send", send(ResourceHydrogen, 100, "W3N1", ""), OK},
		{"by another player", w.QueueTerminalSend(w.EnsureUser("Bob"), TerminalSendRequest{ActorID: a.ID, ResourceType: ResourceHydrogen, Amount: 1, TargetRoom: "W3N1"}), ErrNotOwner},
	} {
		if c.code != c.want {
			t.Errorf("%s: %d, want %d", c.name, c.code, c.want)
		}
	}
	a.CooldownTime = w.GameTime + 1
	if code := send(ResourceHydrogen, 100, "W3N1", ""); code != ErrTired {
		t.Errorf("cooling down: %d, want ERR_TIRED", code)
	}
	a.CooldownTime = 0
	w.GetRoom("W1N1").FindController().Level = 5
	if code := send(ResourceHydrogen, 100, "W3N1", ""); code != ErrRCLNotEnough {
		t.Errorf("at RCL 5: %d, want ERR_RCL_NOT_ENOUGH", code)
	}
}

// A send lands at the end of its tick: the receiver gains it, the sender pays the amount and
// the energy cost, cools down for TERMINAL_COOLDOWN and a transaction records it. Sends both
// ways in one tick land whichever room comes first, and the last call on a terminal wins.
func TestTerminalSendLands(t *testing.T) {
	w, a, b := sendWorld(t)
	botTime := w.GameTime
	w.QueueTerminalSend(a.User, TerminalSendRequest{ActorID: a.ID, ResourceType: ResourceHydrogen, Amount: 999, TargetRoom: "W3N1"})
	w.QueueTerminalSend(a.User, TerminalSendRequest{ActorID: a.ID, ResourceType: ResourceHydrogen, Amount: 1000, TargetRoom: "W3N1", Description: "<ore>"})
	w.QueueTerminalSend(b.User, TerminalSendRequest{ActorID: b.ID, ResourceType: ResourceEnergy, Amount: 2000, TargetRoom: "W1N1"})
	w.Step()
	cost1000, cost2000 := TerminalEnergyCost(1000, 2), TerminalEnergyCost(2000, 2)
	if b.Store[ResourceHydrogen] != 1000 || a.Store[ResourceHydrogen] != 4000 {
		t.Errorf("H: A %d, B %d; want 4000, 1000", a.Store[ResourceHydrogen], b.Store[ResourceHydrogen])
	}
	if a.Store[ResourceEnergy] != 10000-cost1000+2000 || b.Store[ResourceEnergy] != 10000-2000-cost2000 {
		t.Errorf("energy: A %d, B %d; want %d, %d", a.Store[ResourceEnergy], b.Store[ResourceEnergy], 10000-cost1000+2000, 10000-2000-cost2000)
	}
	if a.CooldownTime != botTime+TerminalCooldown || b.CooldownTime != botTime+TerminalCooldown {
		t.Errorf("cooldownTime: A %d, B %d; want %d", a.CooldownTime, b.CooldownTime, botTime+TerminalCooldown)
	}
	out := w.UserTransactions(a.User, true, 100)
	if len(out) != 1 || out[0] != (Transaction{ID: out[0].ID, Time: botTime, Sender: a.User, Recipient: b.User, ResourceType: ResourceHydrogen, Amount: 1000, From: "W1N1", To: "W3N1", Description: "&lt;ore>"}) {
		t.Errorf("A's outgoing: %+v", out)
	}
	if in := w.UserTransactions(a.User, false, 100); len(in) != 1 || in[0].Amount != 2000 || in[0].Sender != b.User {
		t.Errorf("A's incoming: %+v", in)
	}
	checkSendCooldownAndReload(t, w, a, b, botTime)
}

// A receiving terminal takes only what fits, and the cost is on what it took; a room with no
// terminal, or an unowned one, takes nothing and the sender does not cool down.
func TestTerminalSendLimits(t *testing.T) {
	w, a, b := sendWorld(t)
	b.AddStore(ResourceOxygen, TerminalCapacity-10000-300) // room for 300
	w.QueueTerminalSend(a.User, TerminalSendRequest{ActorID: a.ID, ResourceType: ResourceHydrogen, Amount: 1000, TargetRoom: "W3N1"})
	w.Step()
	if b.Store[ResourceHydrogen] != 300 || a.Store[ResourceHydrogen] != 4700 || a.Store[ResourceEnergy] != 10000-TerminalEnergyCost(300, 2) {
		t.Errorf("into a nearly full terminal: B got %d H, A has %d H and %d energy", b.Store[ResourceHydrogen], a.Store[ResourceHydrogen], a.Store[ResourceEnergy])
	}
	a.CooldownTime = 0
	b.User = "" // in a room with no controller, so it keeps its capacity, and with room again
	delete(b.Store, ResourceOxygen)
	room3 := w.GetRoom("W3N1")
	delete(room3.Entities, room3.FindController().ID)
	for _, to := range []string{"W3N1", "W5N1"} {
		if code := w.QueueTerminalSend(a.User, TerminalSendRequest{ActorID: a.ID, ResourceType: ResourceHydrogen, Amount: 100, TargetRoom: to}); code != OK {
			t.Fatalf("send to %s: %d, want OK", to, code)
		}
		w.Step()
	}
	if a.Store[ResourceHydrogen] != 4700 || a.CooldownTime != 0 {
		t.Errorf("to an unowned terminal or none: A has %d H, cooldownTime %d; want 4700, 0", a.Store[ResourceHydrogen], a.CooldownTime)
	}
	if n := len(w.Transactions); n != 1 {
		t.Errorf("%d transactions, want 1", n)
	}
}

// The global phase checks the cooldown again: a send staged on a terminal that is cooling
// down by then does not go.
func TestTerminalSendCooldownAtGlobalPhase(t *testing.T) {
	w, a, b := sendWorld(t)
	w.GameTime++ // as Step has it: the bots sent at GameTime-1
	a.send = &TerminalSendRequest{ActorID: a.ID, ResourceType: ResourceHydrogen, Amount: 100, TargetRoom: "W3N1"}
	a.CooldownTime = w.GameTime
	byRoom, senders := terminalsByRoom(w, []string{"W1N1", "W3N1"})
	processTerminalSends(w, byRoom, senders)
	if b.Store[ResourceHydrogen] != 0 || a.send != nil {
		t.Errorf("cooling down: B got %d H, send left staged %v", b.Store[ResourceHydrogen], a.send != nil)
	}
	a.send = &TerminalSendRequest{ActorID: a.ID, ResourceType: ResourceHydrogen, Amount: 100, TargetRoom: "W3N1"}
	a.CooldownTime = w.GameTime - 1
	byRoom, senders = terminalsByRoom(w, []string{"W1N1", "W3N1"})
	processTerminalSends(w, byRoom, senders)
	if b.Store[ResourceHydrogen] != 100 {
		t.Errorf("cooled down: B got %d H, want 100", b.Store[ResourceHydrogen])
	}
}

// checkSendCooldownAndReload follows a send by a at botTime: refused at the bot's next turns
// until cooldownTime, and the transactions and cooldown survive a save and load.
func checkSendCooldownAndReload(t *testing.T, w *World, a, b *Entity, botTime int64) {
	t.Helper()
	if code := w.QueueTerminalSend(a.User, TerminalSendRequest{ActorID: a.ID, ResourceType: ResourceHydrogen, Amount: 1, TargetRoom: "W3N1"}); code != ErrTired {
		t.Errorf("next tick: %d, want ERR_TIRED", code)
	}
	for w.GameTime < botTime+TerminalCooldown {
		w.Step()
	}
	if code := w.QueueTerminalSend(a.User, TerminalSendRequest{ActorID: a.ID, ResourceType: ResourceHydrogen, Amount: 1, TargetRoom: "W3N1"}); code != OK {
		t.Errorf("at cooldownTime: %d, want OK", code)
	}
	// Saved and loaded, the transactions and cooldowns stay.
	w2 := NewWorld()
	if err := w2.ImportState(w.ExportState()); err != nil {
		t.Fatal(err)
	}
	if got := w2.UserTransactions(b.User, true, 100); len(got) != 1 || got[0].Amount != 2000 {
		t.Errorf("B's outgoing after a reload: %+v", got)
	}
	if got := w2.GetRoom("W1N1").Entities[a.ID].CooldownTime; got != a.CooldownTime {
		t.Errorf("cooldownTime after a reload: %d, want %d", got, a.CooldownTime)
	}
}
