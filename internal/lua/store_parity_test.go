package lua

import (
	"testing"
	"testing/fstest"

	"go-screeps/internal/engine"
)

// storeWorld is W1N1, owned by Porter at RCL 2, with creeps around 10,10:
//
//	A  (carry, move) 10,10 holding 50 energy
//	E  (carry, move) 11,10 empty
//	F  (carry, move) 9,10  full of energy
//	U  (carry, move) 10,11 still spawning
//
// and next to them a container "cont" (30 energy) at 11,11, a nearly full container "tight"
// (1990 energy) at 9,11, a road at 9,9 and the controller at 10,9.
func storeWorld(t *testing.T) (*engine.World, map[string]*engine.Entity) {
	t.Helper()
	w := engine.NewWorld()
	ctrlAt := [2]int{10, 9}
	room, err := w.AddFixtureRoom("W1N1", engine.FixtureRoom{Controller: &ctrlAt})
	if err != nil {
		t.Fatal(err)
	}
	c := map[string]*engine.Entity{}
	for _, p := range []struct {
		name string
		x, y int
	}{{"A", 10, 10}, {"E", 11, 10}, {"F", 9, 10}, {"U", 10, 11}} {
		e, err := w.PlaceCreep("Porter", "W1N1", p.name, p.x, p.y, []string{engine.PartCarry, engine.PartMove})
		if err != nil {
			t.Fatal(err)
		}
		c[p.name] = e
	}
	c["A"].Store[engine.ResourceEnergy] = 50
	c["F"].Store[engine.ResourceEnergy] = 50
	c["U"].Spawning = true
	ctrl := room.FindController()
	ctrl.User, ctrl.Level = c["A"].User, 2
	c["ctrl"] = ctrl
	add := func(id, typ string, x, y, energy int) {
		e := &engine.Entity{ID: id, Type: typ, Room: "W1N1", X: x, Y: y, Hits: 1000, HitsMax: 1000}
		if typ == engine.StructureContainer {
			e.Store, e.StoreCapacity = map[string]int{engine.ResourceEnergy: energy}, engine.ContainerCapacity
		}
		room.Entities[id] = e
		c[id] = e
	}
	add("cont", engine.StructureContainer, 11, 11, 30)
	add("tight", engine.StructureContainer, 9, 11, engine.ContainerCapacity-10)
	add("road", engine.StructureRoad, 9, 9, 0)
	return w, c
}

// Transfer, withdraw and drop answer as game/creeps.js does, and a store gives 0 for a
// resource it holds none of: run from Lua in one turn, then checked after the tick.
func TestStoreTransferParity(t *testing.T) {
	w, c := storeWorld(t)
	vm := NewBotVM("Porter", c["A"].User)
	t.Cleanup(vm.Close)
	src := `
local screeps <const> = require("screeps")
local OK, ERR, RES = screeps.OK, screeps.ERR, screeps.RESOURCE
local function is(got, want, msg) if got ~= want then error(msg .. ": got " .. tostring(got) .. ", want " .. tostring(want), 2) end end
return function(Game)
    local A, E, F, U = Game.creeps.A, Game.creeps.E, Game.creeps.F, Game.creeps.U
    local cont, tight, road = Game.getObjectById("cont"), Game.getObjectById("tight"), Game.getObjectById("road")
    local ctrl = Game.rooms.W1N1.controller

    -- store
    is(cont.store.H, 0, "a known resource the store lacks")
    is(cont.store[RES.ENERGY], 30, "energy held")
    is(cont.store.nonsense, nil, "an unknown key")
    is(cont.store:getUsedCapacity(), 30, "methods still resolve")
    local keys = 0
    for k in pairs(cont.store) do keys = keys + 1; is(k, RES.ENERGY, "pairs lists only what is held") end
    is(keys, 1, "pairs count")

    -- transfer
    is(A:transfer(cont), ERR.INVALID_ARGS, "transfer without a resource type")
    is(A:transfer(cont, "nonsense"), ERR.INVALID_ARGS, "transfer of an unknown resource")
    is(A:transfer(cont, RES.ENERGY, -1), ERR.INVALID_ARGS, "transfer of a negative amount")
    is(A:transfer(U, RES.ENERGY), ERR.INVALID_TARGET, "transfer to a spawning creep")
    is(A:transfer(cont, RES.ENERGY, 60), ERR.NOT_ENOUGH_RESOURCES, "transfer of more than held")
    is(A:transfer(tight, RES.ENERGY, 20), ERR.FULL, "transfer of more than fits")
    is(E:transfer(cont, RES.ENERGY), ERR.NOT_ENOUGH_RESOURCES, "transfer from an empty creep")
    is(F:transfer(ctrl, RES.ENERGY), ERR.NO_BODYPART, "transfer of energy to the controller is upgradeController")

    -- withdraw
    is(E:withdraw(cont), ERR.INVALID_ARGS, "withdraw without a resource type")
    is(E:withdraw(cont, RES.ENERGY, -1), ERR.INVALID_ARGS, "withdraw of a negative amount")
    is(E:withdraw(road, RES.ENERGY), ERR.INVALID_TARGET, "withdraw from a storeless structure")
    is(F:withdraw(tight, RES.ENERGY), ERR.FULL, "withdraw into a full creep")
    is(E:withdraw(cont, RES.ENERGY, 60), ERR.FULL, "withdraw of more than the creep has room for")
    is(E:withdraw(cont, RES.ENERGY, 40), ERR.NOT_ENOUGH_RESOURCES, "withdraw of more than held")
    is(E:withdraw(cont, RES.ENERGY, 20), OK, "withdraw of an amount that fits")

    -- drop
    is(A:drop(), ERR.INVALID_ARGS, "drop without a resource type")
    is(A:drop(RES.ENERGY, 60), ERR.NOT_ENOUGH_RESOURCES, "drop of more than held")
    is(A:drop(RES.ENERGY, -5), OK, "drop of a negative amount is accepted")
end
`
	if err := vm.LoadFS(fstest.MapFS{"bot/main.lua": &fstest.MapFile{Data: []byte(src)}}, "bot"); err != nil {
		t.Fatalf("LoadFS: %v", err)
	}
	if err := vm.RunTick(w); err != nil {
		t.Fatalf("RunTick: %v", err)
	}
	w.Step()
	if got := c["A"].Store[engine.ResourceEnergy]; got != 50 {
		t.Errorf("A holds %d after dropping a negative amount, want 50", got)
	}
	if got := c["E"].Store[engine.ResourceEnergy]; got != 20 {
		t.Errorf("E holds %d after withdrawing 20, want 20", got)
	}
}

// Game.map.getRoomLinearDistance and the structure tables, against @screeps/common.
func TestMapDistanceAndConstants(t *testing.T) {
	w, c := storeWorld(t)
	vm := NewBotVM("Porter", c["A"].User)
	t.Cleanup(vm.Close)
	src := `
local screeps <const> = require("screeps")
local function is(got, want, msg) if got ~= want then error(msg .. ": got " .. tostring(got) .. ", want " .. tostring(want), 2) end end
return function(Game)
    local d = Game.map.getRoomLinearDistance
    is(d("W1N1", "W1N1"), 0, "same room")
    is(d("W0N0", "E0N0"), 1, "across the W/E seam")
    is(d("W0N0", "W0S0"), 1, "across the N/S seam")
    is(d("W2N3", "E1S1"), 5, "the larger of the steps")
    is(d("w1n1", "E2N1"), 4, "lower case")
    is(d("W1N1", "E3S2", true), 5, "continuous changes nothing")
    is(d("W1N1", "nowhere"), nil, "not a room")

    local S = screeps.STRUCTURE
    is(screeps.CONTROLLER_STRUCTURES[S.STORAGE][4], 1, "a storage at RCL 4")
    is(screeps.CONTROLLER_STRUCTURES[S.STORAGE][3], 0, "no storage at RCL 3")
    is(screeps.CONTROLLER_STRUCTURES[S.EXTENSION][8], 60, "extensions at RCL 8")
    is(screeps.CONTROLLER_STRUCTURES[S.SPAWN][7], 2, "spawns at RCL 7")
    is(screeps.CONSTRUCTION_COST[S.STORAGE], 30000, "storage cost")
    is(screeps.CONSTRUCTION_COST[S.EXTENSION], 3000, "extension cost")
end
`
	if err := vm.LoadFS(fstest.MapFS{"bot/main.lua": &fstest.MapFile{Data: []byte(src)}}, "bot"); err != nil {
		t.Fatalf("LoadFS: %v", err)
	}
	if err := vm.RunTick(w); err != nil {
		t.Fatalf("RunTick: %v", err)
	}
}

// room.terminal, its store and cooldown, and the terminal's constants, from Lua.
func TestTerminalBinding(t *testing.T) {
	w, c := storeWorld(t)
	room := w.GetRoom("W1N1")
	room.FindController().Level = 6
	room.Entities["term"] = &engine.Entity{
		ID: "term", Type: engine.StructureTerminal, Room: "W1N1", X: 30, Y: 30, User: c["A"].User,
		Hits: engine.TerminalHits, HitsMax: engine.TerminalHits, StoreCapacity: engine.TerminalCapacity,
		Store: map[string]int{engine.ResourceEnergy: 1000, engine.ResourceOxygen: 300}, CooldownTime: w.GameTime + 4,
	}
	lab := &engine.Entity{
		ID: "lab", Type: engine.StructureLab, Room: "W1N1", X: 34, Y: 30, User: c["A"].User,
		Hits: engine.LabHits, HitsMax: engine.LabHits, Store: map[string]int{}, CooldownTime: w.GameTime + 3,
		StoreCapacity:         engine.LabEnergyCapacity + engine.LabMineralCapacity,
		StoreCapacityResource: map[string]int{engine.ResourceEnergy: engine.LabEnergyCapacity},
	}
	lab.AddStore(engine.ResourceEnergy, 500)
	lab.AddStore(engine.ResourceHydrogen, 1000)
	room.Entities["lab"] = lab
	for id, store := range map[string]map[string]int{"labO": {engine.ResourceOxygen: 100}, "labOut": nil} {
		x := map[string]int{"labO": 35, "labOut": 33}[id]
		l := &engine.Entity{
			ID: id, Type: engine.StructureLab, Room: "W1N1", X: x, Y: 31, User: c["A"].User,
			Hits: engine.LabHits, HitsMax: engine.LabHits, Store: map[string]int{},
			StoreCapacity:         engine.LabEnergyCapacity + engine.LabMineralCapacity,
			StoreCapacityResource: map[string]int{engine.ResourceEnergy: engine.LabEnergyCapacity},
		}
		for res, n := range store {
			l.AddStore(res, n)
		}
		room.Entities[id] = l
	}
	room.Entities["spawn"] = &engine.Entity{
		ID: "spawn", Type: engine.StructureSpawn, Room: "W1N1", X: 32, Y: 30, User: c["A"].User, Name: "Spawn1",
		Hits: 5000, HitsMax: 5000, Store: map[string]int{engine.ResourceEnergy: 100},
		StoreCapacityResource: map[string]int{engine.ResourceEnergy: engine.SpawnEnergyCapacity},
	}
	vm := NewBotVM("Porter", c["A"].User)
	t.Cleanup(vm.Close)
	src := `
local screeps <const> = require("screeps")
local S, K = screeps.STRUCTURE, screeps.TERMINAL
local function is(got, want, msg) if got ~= want then error(msg .. ": got " .. tostring(got) .. ", want " .. tostring(want), 2) end end
return function(Game)
    local term = Game.rooms.W1N1.terminal
    is(term and term.id, "term", "room.terminal")
    is(term.structureType, S.TERMINAL, "structureType")
    is(S.TERMINAL, "terminal", "STRUCTURE.TERMINAL")
    is(term.my, true, "my")
    is(term.cooldown, 4, "cooldown counts down to cooldownTime")
    is(term.store.O, 300, "store holds oxygen")
    is(term.store.H, 0, "store reads 0 for hydrogen")
    is(term.store:getFreeCapacity(), 300000 - 1300, "free capacity")
    is(term.store:getCapacity("H"), 300000, "any resource fits a terminal")
    local spawn = Game.getObjectById("spawn")
    is(spawn.store:getCapacity(), nil, "a spawn has no capacity but per resource")
    is(spawn.store:getFreeCapacity("H"), nil, "a spawn holds no hydrogen")
    is(spawn.store:getFreeCapacity("energy"), 200, "a spawn's room for energy")
    local lab = Game.getObjectById("lab")
    is(lab.structureType, S.LAB, "STRUCTURE.LAB")
    is(lab.mineralType, "H", "lab mineralType")
    is(lab.mineralAmount, 1000, "lab mineralAmount")
    is(lab.mineralCapacity, 3000, "lab mineralCapacity")
    is(lab.energy, 500, "lab energy")
    is(lab.energyCapacity, 2000, "lab energyCapacity")
    is(lab.cooldown, 3, "lab cooldown")
    is(lab.store:getCapacity(), nil, "a lab's store has no total")
    is(lab.store:getFreeCapacity("H"), 2000, "lab room for its mineral")
    is(lab.store:getFreeCapacity("O"), nil, "a lab holding H takes no O")
    is(screeps.CONTROLLER_STRUCTURES[S.LAB][8], 10, "ten labs at RCL 8")
    is(screeps.CONSTRUCTION_COST[S.LAB], 50000, "lab cost")
    local out, labO = Game.getObjectById("labOut"), Game.getObjectById("labO")
    is(out:runReaction(lab, labO), screeps.OK, "runReaction")
    is(out:runReaction(lab, nil), screeps.ERR.INVALID_TARGET, "runReaction with no second lab")
    is(out:reverseReaction(lab, labO), screeps.ERR.NOT_ENOUGH_RESOURCES, "reverseReaction on an empty lab")
    is(lab:boostCreep(Game.creeps.A), screeps.ERR.NOT_IN_RANGE, "boostCreep from afar")
    is(lab:unboostCreep(Game.creeps.A), screeps.ERR.TIRED, "unboostCreep while cooling down")
    is(term.hitsMax, 3000, "hitsMax")
    is(term:isActive(), true, "a structure's methods")
    local RES, ERR = screeps.RESOURCE, screeps.ERR
    is(term:send(RES.OXYGEN, 301, "W2N1"), ERR.NOT_ENOUGH_RESOURCES, "send of more than held")
    is(term:send(RES.OXYGEN, 100, "W2N1", 5), ERR.INVALID_ARGS, "send with a description that is no string")
    is(term:send(RES.OXYGEN, 100, "w2n1"), ERR.INVALID_ARGS, "send to a lower-case room")
    is(term:send(RES.OXYGEN, 100, "W2N1", "ore"), ERR.TIRED, "send while cooling down")
    is(K.CAPACITY, 300000, "TERMINAL.CAPACITY")
    is(K.HITS, 3000, "TERMINAL.HITS")
    is(K.SEND_COST, 0.1, "TERMINAL.SEND_COST")
    is(K.MIN_SEND, 100, "TERMINAL.MIN_SEND")
    is(K.COOLDOWN, 10, "TERMINAL.COOLDOWN")
    is(screeps.CONTROLLER_STRUCTURES[S.TERMINAL][6], 1, "a terminal at RCL 6")
    is(screeps.CONTROLLER_STRUCTURES[S.TERMINAL][5], 0, "no terminal at RCL 5")
    is(screeps.CONSTRUCTION_COST[S.TERMINAL], 100000, "terminal cost")
end
`
	if err := vm.LoadFS(fstest.MapFS{"bot/main.lua": &fstest.MapFile{Data: []byte(src)}}, "bot"); err != nil {
		t.Fatalf("LoadFS: %v", err)
	}
	if err := vm.RunTick(w); err != nil {
		t.Fatalf("RunTick: %v", err)
	}
}
