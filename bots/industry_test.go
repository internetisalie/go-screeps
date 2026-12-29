package bots

import (
	"strings"
	"testing"

	rt "github.com/internetisalie/golua/runtime"
)

// TestHubIsANeed: a room whose storage and terminal stand and that has no hub asks for one as a
// need (mod/industry.lua), so the scoring arbiter spawns it before any want. As a want worth a
// flat value its big body scored below every upgrader a full room wanted, and on the industry
// preset the starter went thousands of ticks without one, its factory idle.
func TestHubIsANeed(t *testing.T) {
	r := newTestLuaRuntime(t)
	seedMockScreepsModule(t, r)
	preload := preloadTable(t, r)
	for _, name := range []string{"colony", "cpu_budget", "planner", "lab_stamp", "defense", "room_scan", "structures", "process", "energy_plan", "source_seats", "roles", "agent", "haulers", "claims", "plans", "goals", "strategic", "remote_rooms", "haul_plan", "build_plan", "builders", "builder_orders", "hub_load", "labs", "power", "hub", "trade", "factory", "hive", "compose", "mod/industry"} {
		data, err := botFile(StarterFS, "starter", name+".lua")
		if err != nil {
			t.Fatal(err)
		}
		fn, err := loadChunk(r, name, data, rt.TableValue(r.GlobalEnv()))
		if err != nil {
			t.Fatal(err)
		}
		preload.Set(rt.StringValue(strings.ReplaceAll(name, "/", ".")), rt.FunctionValue(fn))
	}
	err := doLuaString(r, "hub_need", `
local M = require('mod.industry')
local function hubRequests(counts)
	local c = { memory = { desiredRoles = { hub = 1 } }, counts = counts }
	local out = {}
	for _, req in ipairs(M.requests(c, 300, 5300)) do
		if req.role == "hub" then out[#out + 1] = req end
	end
	return out
end
local got = hubRequests({})
assert(#got == 1, "one hub request without a hub, got " .. #got)
assert(got[1].kind == "need", "the hub is a need, got " .. tostring(got[1].kind))
assert((got[1].loss or 0) > 0 and (got[1].from or 0) <= 0, "a due need with a loss")
assert(#hubRequests({ hub = 1 }) == 0, "no request with a hub")
`)
	if err != nil {
		t.Fatal(err)
	}
}

// TestHaulerStockedStorageFirst: with spawns and extensions under half full and a stocked storage,
// a hauler refills them from the storage before it collects dropped piles (haulers.lua hauler).
// Piles first sent the haulers across the room for part-loads while the spawns waited on a
// party's creeps. Over half full, the piles come first, as before.
func TestHaulerStockedStorageFirst(t *testing.T) {
	r := newTestLuaRuntime(t)
	seedMockScreepsModule(t, r)
	preloadStarter(t, r)
	err := doLuaString(r, "hauler_storage", `
local sc = require('screeps')
local A = require('roles')
local Hive = require('hive')
local acted
Hive.act = function(_, action, target) acted = action .. ' ' .. tostring(target.id) return true end
Hive.resume = function() return false end
local storage = { id = 'storage', store = { getUsedCapacity = function() return 20000 end } }
local pile = { id = 'pile' }
local critical = true
A.roomNeedsCriticalEnergy = function() return critical end
A.findRoomStorage = function() return storage end
local room = { name = 'W1N1', energyAvailable = 100, energyCapacityAvailable = 12900, find = function() return {} end }
local agent = setmetatable({ creep = { name = 'hauler', room = room }, room = room, memory = { working = false } }, { __index = A })
agent.updateWorkingState = function() end
agent.findDroppedEnergy = function() return pile end
agent:hauler()
assert(acted == 'withdraw storage', 'spawns short: the stocked storage first, got ' .. tostring(acted))
room.energyAvailable, acted = 6450, nil
agent.memory.working = false
agent:hauler()
assert(acted == 'pickup pile', 'half full: the pile, got ' .. tostring(acted))
critical, acted = false, nil
agent.memory.working = false
agent:hauler()
assert(acted == 'pickup pile', 'spawns full: the pile, got ' .. tostring(acted))
`)
	if err != nil {
		t.Fatal(err)
	}
}
