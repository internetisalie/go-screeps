package engine

import (
	"fmt"
	"strings"
)

// bodyPartHits is BODYPART_HITS.
const bodyPartHits = 100

// Fixture builders for scenario tests (lua.Scenario): rooms and objects placed directly
// between ticks, without going through intents.

// FixtureRoom lays out a room for AddFixtureRoom.
type FixtureRoom struct {
	// Rows gives the terrain one string per row, top to bottom: '#' wall, '~' swamp, any other
	// character plain. Missing rows and columns are plain, so every edge tile that is not a
	// wall is an exit. The four corner tiles are always walls, as in every Screeps room.
	Rows []string
	// Controller places an unowned controller at {x, y}; nil places none.
	Controller *[2]int
	// Sources places a full source at each {x, y}.
	Sources [][2]int
	// Minerals places a mineral deposit at each At.
	Minerals []FixtureMineral
}

// FixtureMineral is a mineral deposit of Type (hydrogen when empty) holding Amount; zero
// Amount is a depleted deposit.
type FixtureMineral struct {
	At     [2]int
	Type   string
	Amount int
}

// AddFixtureRoom adds a room built from f. The room must not exist yet.
func (w *World) AddFixtureRoom(name string, f FixtureRoom) (*Room, error) {
	name = strings.ToUpper(strings.TrimSpace(name))
	if _, _, ok := ParseRoomCoords(name); !ok {
		return nil, fmt.Errorf("invalid room name %q", name)
	}
	if len(f.Rows) > RoomSize {
		return nil, fmt.Errorf("room %s: %d terrain rows, want at most %d", name, len(f.Rows), RoomSize)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if _, exists := w.Rooms[name]; exists {
		return nil, fmt.Errorf("room %s already exists", name)
	}
	room := &Room{Name: name, Entities: make(map[string]*Entity)}
	if err := fixtureTerrain(room, f.Rows); err != nil {
		return nil, err
	}
	place := func(what string, p [2]int) error {
		if !InBounds(p[0], p[1]) || room.Terrain[p[1]*RoomSize+p[0]] == TerrainMaskWall {
			return fmt.Errorf("room %s: %s at %d,%d is off the map or on a wall", name, what, p[0], p[1])
		}
		return nil
	}
	if f.Controller != nil {
		if err := place("controller", *f.Controller); err != nil {
			return nil, err
		}
		id := w.nextEntityID("ctrl")
		room.Entities[id] = &Entity{ID: id, Type: StructureController, Room: name, X: f.Controller[0], Y: f.Controller[1]}
	}
	for _, s := range f.Sources {
		if err := place("source", s); err != nil {
			return nil, err
		}
		id := w.nextEntityID("src")
		room.Entities[id] = &Entity{
			ID: id, Type: TypeSource, Room: name, X: s[0], Y: s[1],
			Energy: SourceEnergyCapacity, EnergyCapacity: SourceEnergyCapacity,
		}
	}
	for _, m := range f.Minerals {
		if err := place("mineral", m.At); err != nil {
			return nil, err
		}
		mt := m.Type
		if mt == "" {
			mt = ResourceHydrogen
		}
		id := w.nextEntityID("min")
		room.Entities[id] = &Entity{
			ID: id, Type: TypeMineral, Room: name, X: m.At[0], Y: m.At[1],
			MineralType: mt, Density: DensityModerate, MineralAmount: m.Amount,
		}
	}
	w.Rooms[name] = room
	return room, nil
}

// AddFixtureStructure places a finished structure of type st at x, y in room, as
// construction would leave it, owned by user (a name; the user is made if new). It skips
// the construction rules: a test sets up the room it needs.
func (w *World) AddFixtureStructure(user, roomName, st string, x, y int) (string, error) {
	userID := w.EnsureUser(user)
	w.mu.Lock()
	defer w.mu.Unlock()
	room := w.Rooms[roomName]
	if room == nil {
		return "", fmt.Errorf("no room %s", roomName)
	}
	if _, ok := StructureHits[st]; !ok {
		return "", fmt.Errorf("unknown structure type %q", st)
	}
	if !InBounds(x, y) || room.Terrain[y*RoomSize+x] == TerrainMaskWall {
		return "", fmt.Errorf("room %s: %s at %d,%d is off the map or on a wall", roomName, st, x, y)
	}
	e := newBuiltStructure(w, room, userID, st, x, y)
	room.Entities[e.ID] = e
	return e.ID, nil
}

// AddFixturePowerBank places a power bank holding power on (x, y), with hits hits and its full
// decay time ahead, and returns its id.
func (w *World) AddFixturePowerBank(roomName string, x, y, power, hits int) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	room := w.Rooms[roomName]
	if room == nil {
		return "", fmt.Errorf("no room %s", roomName)
	}
	if !InBounds(x, y) || power <= 0 || hits <= 0 || hits > PowerBankHits {
		return "", fmt.Errorf("room %s: power bank at %d,%d with %d power and %d hits is not possible", roomName, x, y, power, hits)
	}
	id := w.addPowerBank(room, x, y, power, w.GameTime-1+PowerBankDecay)
	room.Entities[id].Hits = hits
	return id, nil
}

// AddFixtureDeposit places a deposit of the highway room's type on (x, y), harvested times
// over already (which sets its lastCooldown), and returns its id.
func (w *World) AddFixtureDeposit(roomName string, x, y, harvested int) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	room := w.Rooms[roomName]
	if room == nil {
		return "", fmt.Errorf("no room %s", roomName)
	}
	kind := RoomDepositType(roomName)
	if kind == "" {
		return "", fmt.Errorf("room %s is not a highway room", roomName)
	}
	if !InBounds(x, y) || room.Terrain[y*RoomSize+x] == TerrainMaskWall {
		return "", fmt.Errorf("room %s: deposit at %d,%d is off the map or on a wall", roomName, x, y)
	}
	id := w.nextEntityID("deposit")
	room.Entities[id] = &Entity{
		ID: id, Type: TypeDeposit, Room: roomName, X: x, Y: y, DepositType: kind,
		Harvested: harvested, DecayTime: DepositDecayTime + w.GameTime,
	}
	return id, nil
}

// AddFixtureOrder places an NPC order of typ (OrderBuy or OrderSell) for amount of res at price
// millicredits in roomName, which keeps its price, and returns its id.
func (w *World) AddFixtureOrder(typ, res string, price int64, amount int, roomName string) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if typ != OrderBuy && typ != OrderSell || !IsResource(res) || price <= 0 || amount <= 0 || roomName == "" {
		return "", fmt.Errorf("order %s %s: want buy or sell, a resource, a price, an amount and a room", typ, res)
	}
	id := w.nextEntityID("fixture-order")
	if w.orders == nil {
		w.orders = map[string]*Order{}
	}
	w.orders[id] = &Order{
		ID: id, Created: w.GameTime, Type: typ, ResourceType: res, Price: price,
		TotalAmount: amount, RemainingAmount: amount, Amount: amount, RoomName: roomName, Active: true,
	}
	return id, nil
}

// AddFixtureResource drops amount of energy on (x, y) in roomName, merged with a pile already
// there, and returns the pile's id.
func (w *World) AddFixtureResource(roomName string, x, y, amount int) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	room := w.Rooms[roomName]
	if room == nil {
		return "", fmt.Errorf("no room %s", roomName)
	}
	if !InBounds(x, y) || room.Terrain[y*RoomSize+x] == TerrainMaskWall || amount <= 0 {
		return "", fmt.Errorf("room %s: %d energy at %d,%d is off the map, on a wall or none", roomName, amount, x, y)
	}
	dropResource(w, room, x, y, ResourceEnergy, amount)
	for _, e := range room.Entities {
		if e.Type == TypeResource && e.X == x && e.Y == y {
			return e.ID, nil
		}
	}
	return "", fmt.Errorf("room %s: no pile at %d,%d (a container took it)", roomName, x, y)
}

// MoveFixtureSpawn moves user's spawn in roomName to (x, y), for a scenario that needs a
// room's real spawn tile rather than the one SpawnBot picks.
func (w *World) MoveFixtureSpawn(user, roomName string, x, y int) error {
	userID := w.EnsureUser(user)
	w.mu.Lock()
	defer w.mu.Unlock()
	room := w.Rooms[roomName]
	if room == nil {
		return fmt.Errorf("no room %s", roomName)
	}
	if !InBounds(x, y) || room.Terrain[y*RoomSize+x] == TerrainMaskWall {
		return fmt.Errorf("room %s: spawn at %d,%d is off the map or on a wall", roomName, x, y)
	}
	for _, e := range room.Entities {
		if e.Type == StructureSpawn && e.User == userID {
			e.X, e.Y = x, y
			return nil
		}
	}
	return fmt.Errorf("room %s: %s has no spawn", roomName, user)
}

// fixtureTerrain fills room.Terrain from FixtureRoom.Rows and walls the corners.
func fixtureTerrain(room *Room, rows []string) error {
	for y, row := range rows {
		if len(row) > RoomSize {
			return fmt.Errorf("room %s row %d: %d tiles, want at most %d", room.Name, y, len(row), RoomSize)
		}
		for x, ch := range []byte(row) {
			switch ch {
			case '#':
				room.Terrain[y*RoomSize+x] = TerrainMaskWall
			case '~':
				room.Terrain[y*RoomSize+x] = TerrainMaskSwamp
			}
		}
	}
	for _, i := range []int{0, RoomSize - 1, (RoomSize - 1) * RoomSize, RoomSize*RoomSize - 1} {
		room.Terrain[i] = TerrainMaskWall
	}
	return nil
}

// PlaceCreep adds a full-health creep owned by username (created when unknown) with a fresh
// lifetime, as if it had just left a spawn.
func (w *World) PlaceCreep(username, roomName, name string, x, y int, parts []string) (*Entity, error) {
	if len(parts) == 0 || len(parts) > MaxCreepSize {
		return nil, fmt.Errorf("creep %s: %d body parts, want 1-%d", name, len(parts), MaxCreepSize)
	}
	body := make([]BodyPart, len(parts))
	carry := 0
	for i, p := range parts {
		if _, ok := BodyPartCost[p]; !ok {
			return nil, fmt.Errorf("creep %s: unknown body part %q", name, p)
		}
		body[i] = BodyPart{Type: p, Hits: bodyPartHits}
		if p == PartCarry {
			carry++
		}
	}
	roomName = strings.ToUpper(strings.TrimSpace(roomName))
	w.mu.Lock()
	defer w.mu.Unlock()
	room := w.Rooms[roomName]
	if room == nil {
		return nil, fmt.Errorf("creep %s: room %q not found", name, roomName)
	}
	if !InBounds(x, y) || room.Terrain[y*RoomSize+x] == TerrainMaskWall {
		return nil, fmt.Errorf("creep %s: %d,%d in %s is off the map or on a wall", name, x, y, roomName)
	}
	for _, e := range room.Entities {
		if e.Type == TypeCreep && e.Name == name {
			return nil, fmt.Errorf("creep %s already exists in %s", name, roomName)
		}
	}
	id := w.nextEntityID("creep")
	c := &Entity{
		ID: id, Type: TypeCreep, Room: roomName, X: x, Y: y,
		User: w.ensureUserLocked(username), Name: name,
		Hits: len(body) * bodyPartHits, HitsMax: len(body) * bodyPartHits,
		Body: body, Store: make(map[string]int), StoreCapacity: carry * CarryCapacity,
		AgeTime: w.GameTime + CreepLifeTime,
	}
	room.Entities[id] = c
	return c, nil
}
