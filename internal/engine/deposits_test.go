package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The reference's default map (server/db.json), W10N10 at the top left to W0N0 at the bottom
// right: B biomass, M metal, S silicon, X mist, . none.
var referenceDepositMap = []string{
	"BBBBBBBBBBB",
	"M.........M",
	"S.........S",
	"X.........X",
	"B.........B",
	"M.........M",
	"S.........S",
	"X.........X",
	"B.........B",
	"M.........M",
	"SBSBSBSBSBS",
}

// Every room of the reference's default map has the deposit type it has there.
func TestRoomDepositTypeIsTheReferenceMap(t *testing.T) {
	code := map[string]byte{ResourceBiomass: 'B', ResourceMetal: 'M', ResourceSilicon: 'S', ResourceMist: 'X', "": '.'}
	for row, line := range referenceDepositMap {
		y := 10 - row
		for col := range line {
			x := 10 - col
			name := fmt.Sprintf("W%dN%d", x, y)
			if got := code[RoomDepositType(name)]; got != line[col] {
				t.Errorf("%s: %c, want %c", name, got, line[col])
			}
		}
	}
	if got := RoomDepositType("E20S0"); got != ResourceSilicon {
		t.Errorf("E20S0 %q: the layout repeats in every quadrant", got)
	}
	if got := RoomDepositType("nowhere"); got != "" {
		t.Errorf("a bad name has deposit %q", got)
	}
}

// depositRoom is a highway room with a deposit d1 at 20,20 that has given harvested, and a creep
// with work WORK parts beside it.
func depositRoom(t *testing.T, harvested, work int) (*World, *Entity, *Entity, string) {
	t.Helper()
	w := NewWorld()
	room := &Room{Name: "W10N5", Entities: map[string]*Entity{}}
	w.Rooms[room.Name] = room
	d := &Entity{ID: "d1", Type: TypeDeposit, Room: room.Name, X: 20, Y: 20, DepositType: ResourceMetal, Harvested: harvested}
	room.Entities[d.ID] = d
	user := w.EnsureUser("Digger")
	parts := []string{PartMove, PartCarry, PartCarry}
	for range work {
		parts = append(parts, PartWork)
	}
	c := addTestCreep(w, room, user, "D1", 21, 20, parts)
	return w, d, c, user
}

// creeps/harvest.js and deposits/tick.js: a harvest takes 1 a WORK part, counts toward the
// deposit's exhaustion, restarts its decay, and over 1 starts a cooldown that ends the bot's
// next harvest with ERR_TIRED until it runs out.
func TestHarvestDeposit(t *testing.T) {
	w, d, c, user := depositRoom(t, 1000, 5)
	mustQueue(t, w.QueueCreepAction(user, HarvestRequest{ActorID: c.ID, TargetID: d.ID}), "harvest")
	w.Step()
	now := w.GameTime - 1
	if c.Store[ResourceMetal] != 5 || d.Harvested != 1005 {
		t.Fatalf("creep holds %d metal, deposit harvested %d; want 5 and 1005", c.Store[ResourceMetal], d.Harvested)
	}
	// ceil(0.001 × 1005^1.2) = 5
	if d.CooldownTime != now+5 || d.DecayTime != now+DepositDecayTime {
		t.Fatalf("cooldownTime %d, decayTime %d; want %d and %d", d.CooldownTime, d.DecayTime, now+5, now+DepositDecayTime)
	}
	if code := w.QueueCreepAction(user, HarvestRequest{ActorID: c.ID, TargetID: d.ID}); code != ErrTired {
		t.Fatalf("harvest during the cooldown: %d, want ERR_TIRED", code)
	}
	for range 3 {
		w.Step()
	}
	if code := w.QueueCreepAction(user, HarvestRequest{ActorID: c.ID, TargetID: d.ID}); code != ErrTired {
		t.Fatalf("harvest with a tick of cooldown left: %d, want ERR_TIRED", code)
	}
	w.Step()
	mustQueue(t, w.QueueCreepAction(user, HarvestRequest{ActorID: c.ID, TargetID: d.ID}), "harvest after the cooldown")
}

// A deposit that has given little takes no cooldown: ceil of under 1 is 1, and only more than 1
// counts.
func TestHarvestFreshDepositHasNoCooldown(t *testing.T) {
	w, d, c, user := depositRoom(t, 0, 5)
	for range 2 {
		mustQueue(t, w.QueueCreepAction(user, HarvestRequest{ActorID: c.ID, TargetID: d.ID}), "harvest")
		w.Step()
	}
	if d.CooldownTime != 0 || c.Store[ResourceMetal] != 10 {
		t.Fatalf("cooldownTime %d, metal %d; want 0 and 10", d.CooldownTime, c.Store[ResourceMetal])
	}
}

// The processor takes nothing from a deposit still cooling down, whatever the bot was told.
func TestHarvestDepositOnCooldownTakesNothing(t *testing.T) {
	w, d, c, _ := depositRoom(t, 1000, 5)
	w.GameTime = 100
	d.CooldownTime = 101 // Go processes tick 101 as the reference's 100, and 101 > 100: still cooling
	w.Lock()
	w.GameTime++
	harvest(w, w.Rooms["W10N5"], c, d)
	w.Unlock()
	if c.Store[ResourceMetal] != 0 || d.Harvested != 1000 {
		t.Fatalf("a deposit on cooldown gave %d", c.Store[ResourceMetal])
	}
}

// A full creep drops what it cannot carry: 3 here, less the 1 a dropped pile decays the tick it
// lands.
func TestHarvestDepositOverflowDrops(t *testing.T) {
	w, d, c, user := depositRoom(t, 0, 5)
	c.Store[ResourceMetal] = c.StoreCapacity - 2
	mustQueue(t, w.QueueCreepAction(user, HarvestRequest{ActorID: c.ID, TargetID: d.ID}), "harvest")
	w.Step()
	dropped := 0
	for _, e := range w.Rooms["W10N5"].Entities {
		if e.Type == TypeResource && e.ResourceType == ResourceMetal {
			dropped += e.Amount
		}
	}
	if c.Store[ResourceMetal] != c.StoreCapacity || dropped != 2 {
		t.Fatalf("creep %d of %d, on the ground %d; want full and 2", c.Store[ResourceMetal], c.StoreCapacity, dropped)
	}
}

// A deposit goes once its decay time has passed, not on it.
func TestDepositDecays(t *testing.T) {
	w, d, _, _ := depositRoom(t, 0, 1)
	w.GameTime = 50
	d.DecayTime = 50 // Step processes tick 51 as the reference's 50: not yet past
	w.Step()
	if w.Rooms["W10N5"].Entities["d1"] == nil {
		t.Fatal("a deposit went at its decay time")
	}
	w.Step()
	if w.Rooms["W10N5"].Entities["d1"] != nil {
		t.Fatal("a deposit outlived its decay time")
	}
}

// sectorWorld is the reference default map's sector, W10N10 to W0N0, generated with highway
// rooms or without.
func sectorWorld(highways bool) *World {
	w := NewWorld()
	w.HighwayRooms, w.KeeperRooms = highways, true
	for x := 0; x <= 10; x++ {
		for y := 0; y <= 10; y++ {
			w.GenerateRoom(fmt.Sprintf("W%dN%d", x, y), 5)
		}
	}
	return w
}

func worldDeposits(w *World) []*Entity {
	var out []*Entity
	for _, name := range w.sortedRoomNamesLocked() {
		for _, e := range w.Rooms[name].Entities {
			if e.Type == TypeDeposit {
				out = append(out, e)
			}
		}
	}
	return out
}

// stepToNextGen steps w through the next genDeposits run.
func stepToNextGen(w *World) {
	w.Step()
	for w.GameTime%DepositGenInterval != 0 {
		w.Step()
	}
}

// genDeposits: every 300 ticks a sector short of deposits gets one in an edge room, on a wall
// with open ground beside it and nothing within 2, of the room's type.
func TestGenDeposits(t *testing.T) {
	w := sectorWorld(true)
	w.GameTime = DepositGenInterval - 1
	w.Step()
	got := worldDeposits(w)
	if len(got) != 1 {
		t.Fatalf("%d deposits after the first run, want 1", len(got))
	}
	d := got[0]
	room := w.Rooms[d.Room]
	if !IsHighwayRoom(d.Room) || d.DepositType != RoomDepositType(d.Room) || d.DecayTime != w.GameTime-1+DepositDecayTime {
		t.Fatalf("deposit in %s of %s decaying at %d", d.Room, d.DepositType, d.DecayTime)
	}
	if room.TerrainAt(d.X, d.Y)&TerrainMaskWall == 0 || d.X < 5 || d.X > 44 || d.Y < 5 || d.Y > 44 {
		t.Errorf("deposit at %d,%d on terrain %d", d.X, d.Y, room.TerrainAt(d.X, d.Y))
	}
	for _, e := range room.Entities {
		if e != d && abs(e.X-d.X) <= 2 && abs(e.Y-d.Y) <= 2 {
			t.Errorf("%s at %d,%d is within 2 of the deposit", e.Type, e.X, e.Y)
		}
	}
}

// One fresh deposit gives the sector enough; an exhausted one does not, and the next goes to
// another room. With no highway rooms there are none.
func TestGenDepositsByThroughput(t *testing.T) {
	w := sectorWorld(true)
	w.GameTime = DepositGenInterval - 1
	w.Step()
	stepToNextGen(w)
	got := worldDeposits(w)
	if len(got) != 1 {
		t.Fatalf("%d deposits with a fresh one giving 20 a tick, want 1", len(got))
	}
	got[0].Harvested = 2000 // 20 / (0.001 × 2000^1.2) is under 2.5
	stepToNextGen(w)
	got = worldDeposits(w)
	if len(got) != 2 || got[0].Room == got[1].Room {
		t.Fatalf("after exhausting the first: %d deposits, want 2 in different rooms", len(got))
	}

	flat := sectorWorld(false)
	flat.GameTime = DepositGenInterval - 1
	flat.Step()
	if n := len(worldDeposits(flat)); n != 0 {
		t.Errorf("%d deposits in a world without highway rooms", n)
	}
}

// genDeposits repeats: the same world at the same tick gets the same deposit.
func TestGenDepositsRepeats(t *testing.T) {
	at := func() string {
		w := sectorWorld(true)
		w.GameTime = DepositGenInterval - 1
		w.Step()
		d := worldDeposits(w)[0]
		return fmt.Sprintf("%s %d,%d", d.Room, d.X, d.Y)
	}
	if a, b := at(), at(); a != b {
		t.Errorf("one run put it at %s, another at %s", a, b)
	}
}

// A db.json deposit imports with what it has given, its cooldown and its decay, and all survive
// a save and load.
func TestDepositImportRoundTrip(t *testing.T) {
	db := `{"collections": [
		{"name": "rooms.terrain", "data": [{"room": "W10N5", "terrain": "` + strings.Repeat("0", RoomSize*RoomSize) + `"}]},
		{"name": "rooms.objects", "data": [
			{"_id": "d1", "room": "W10N5", "type": "deposit", "x": 20, "y": 21, "depositType": "mist",
			 "harvested": 4321, "cooldownTime": 77, "decayTime": 88}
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
		d := w.GetRoom("W10N5").Entities["d1"]
		if d == nil || d.Type != TypeDeposit || d.X != 20 || d.Y != 21 || d.DepositType != ResourceMist ||
			d.Harvested != 4321 || d.CooldownTime != 77 || d.DecayTime != 88 {
			t.Fatalf("%s: deposit %+v", stage, d)
		}
	}
	check("imported", w)
	w2 := NewWorld()
	if err := w2.ImportState(w.ExportState()); err != nil {
		t.Fatal(err)
	}
	check("saved and loaded", w2)
}

// A deposit goes on a wall tile at 5 to 44 with open ground beside it and no object within 2:
// in a room of wall but for plain at 20,20 and 2,2, with an object at 23,20, the only places
// are the five walls beside 20,20 at x 19 or 20.
func TestDepositSpot(t *testing.T) {
	room := &Room{Name: "W10N5", Entities: map[string]*Entity{}}
	for i := range room.Terrain {
		room.Terrain[i] = TerrainMaskWall
	}
	room.Terrain[20*RoomSize+20] = TerrainMaskPlain
	room.Terrain[2*RoomSize+2] = TerrainMaskPlain
	room.Entities["o"] = &Entity{ID: "o", Type: StructureWall, X: 23, Y: 20}
	want := map[[2]int]bool{{19, 19}: true, {19, 20}: true, {19, 21}: true, {20, 19}: true, {20, 21}: true}
	seen := map[[2]int]bool{}
	for tick := range int64(40) {
		x, y, ok := depositSpot(room, &depositRandom{key: "W5N5", tick: tick})
		if !ok {
			continue
		}
		if !want[[2]int{x, y}] {
			t.Fatalf("tick %d: a deposit at %d,%d", tick, x, y)
		}
		seen[[2]int{x, y}] = true
	}
	if len(seen) == 0 {
		t.Fatal("no place found in 40 tries")
	}
}

// inward is a spot in an edge room of the sector round W(10xx+5)N(10yy+5) that counts for that
// sector, within 250 tiles of its centre room's middle: towards the middle on its edge lines.
func inward(name string, xx, yy int) (x, y int) {
	ex, ey, _ := roomNameNumbers(name)
	x, y = 25, 25
	switch ex {
	case 10*xx + 10:
		x = 30
	case 10 * xx:
		x = 20
	}
	switch ey {
	case 10*yy + 10:
		y = 30
	case 10 * yy:
		y = 20
	}
	return x, y
}

// A sector's deposit goes to an edge room holding none: with exhausted deposits in all but one,
// that one gets it; with all of them holding one, no room does.
func TestGenDepositsFreeRoom(t *testing.T) {
	w := sectorWorld(true)
	edges := sectorEdgeRooms('W', 0, 'N', 0)
	var names []string
	for _, name := range w.sortedRoomNamesLocked() {
		if edges[name] {
			names = append(names, name)
		}
	}
	place := func(skip string) {
		for _, name := range names {
			if name != skip {
				id := "old-" + name
				x, y := inward(name, 0, 0)
				w.Rooms[name].Entities[id] = &Entity{ID: id, Type: TypeDeposit, Room: name, X: x, Y: y, DepositType: RoomDepositType(name), Harvested: 100000}
			}
		}
	}
	place("W0N5")
	w.GameTime = DepositGenInterval - 1
	w.Step()
	fresh := 0
	for _, d := range worldDeposits(w) {
		if d.Harvested == 0 {
			fresh++
			if d.Room != "W0N5" {
				t.Errorf("the new deposit went to %s, which held one", d.Room)
			}
		}
	}
	if fresh != 1 {
		t.Fatalf("%d new deposits, want 1", fresh)
	}
	w.Rooms["W0N5"].Entities["old-W0N5"] = &Entity{ID: "old-W0N5", Type: TypeDeposit, Room: "W0N5", X: 20, Y: 25, Harvested: 100000}
	for _, d := range worldDeposits(w) {
		d.Harvested = 100000
	}
	before := len(worldDeposits(w))
	stepToNextGen(w)
	if n := len(worldDeposits(w)); n != before {
		t.Errorf("%d deposits with every edge room holding one, want %d", n, before)
	}
}

// Harvesting a deposit out of reach is ERR_NOT_IN_RANGE.
func TestHarvestDepositOutOfRange(t *testing.T) {
	w, d, c, user := depositRoom(t, 0, 1)
	c.X = 22
	if code := w.QueueCreepAction(user, HarvestRequest{ActorID: c.ID, TargetID: d.ID}); code != ErrNotInRange {
		t.Fatalf("harvest from 2 away: %d, want ERR_NOT_IN_RANGE", code)
	}
}

// As in the reference, a sector with every edge room holding a deposit ends the run: W15N5's
// sector comes first by name, so W5N5's, short of deposits, gets none that run.
func TestGenDepositsFullSectorEndsTheRun(t *testing.T) {
	w := NewWorld()
	w.HighwayRooms, w.KeeperRooms = true, true
	for x := 0; x <= 20; x++ {
		for y := 0; y <= 10; y++ {
			w.GenerateRoom(fmt.Sprintf("W%dN%d", x, y), 5)
		}
	}
	for name := range sectorEdgeRooms('W', 1, 'N', 0) {
		if room := w.Rooms[name]; room != nil {
			id := "old-" + name
			x, y := inward(name, 1, 0)
			room.Entities[id] = &Entity{ID: id, Type: TypeDeposit, Room: name, X: x, Y: y, Harvested: 100000}
		}
	}
	w.GameTime = DepositGenInterval - 1
	w.Step()
	for _, d := range worldDeposits(w) {
		if d.Harvested == 0 {
			t.Fatalf("a deposit appeared in %s after a full sector ended the run", d.Room)
		}
	}
}
