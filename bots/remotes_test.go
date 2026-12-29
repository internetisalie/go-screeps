package bots

import "testing"

// The first remote hauler of a remote room is asked for only once a harvester has been there: the
// cheaper of the two, it was spawned first, and waited by the source for hundreds of ticks. Later
// ones are asked for between harvesters too.
func TestFirstRemoteHaulerWaitsForAHarvester(t *testing.T) {
	r := newTestLuaRuntime(t)
	seedMockScreepsModule(t, r)
	preloadStarter(t, r)
	err := doLuaString(r, "remotes", `
local sc = require('screeps')
local M = require('mod.remotes')
sc.Game = { time = 1, rooms = {} }
sc.Memory = { roomIntel = { W2N1 = { sources = 2 }, W1N2 = { sources = 2 } } }
local c = { rcl = 2, memory = { goals = { remote = { target = 'W2N1', since = 0, expires = 100 } }, desiredRoles = { remoteHarvester = 2, remoteHauler = 2 } }, counts = {} }
local function haulers(harvesters)
  c.counts.remoteHarvester = harvesters
  local n = 0
  for _, r in ipairs(M.requests(c)) do if r.role == 'remoteHauler' then n = n + 1 end end
  return n
end
assert(haulers(0) == 0, 'no harvester yet')
assert(haulers(1) == 2, 'one harvester')
assert(haulers(0) == 2, 'between harvesters')
c.memory.goals.remote.target = 'W1N2'
assert(haulers(0) == 0, 'a new remote room waits for its own')
`)
	if err != nil {
		t.Fatal(err)
	}
}

// A colony mines more neighbours, up to three, once CPU leaves room for them, never one another
// colony of ours mines or any is claiming, and keeps each while it stays fit.
func TestMoreRemoteRooms(t *testing.T) {
	r := newTestLuaRuntime(t)
	seedMockScreepsModule(t, r)
	preloadStarter(t, r)
	err := doLuaString(r, "more-remotes", `
local sc = require('screeps')
local Colony, Strategic, Remotes = require('colony'), require('strategic'), require('mod.remotes')
local home = { name = 'W5N5', controller = { my = true, level = 2 } }
sc.Memory = { cpuAvg = 0.1, rooms = {}, roomIntel = {
  W4N5 = { sources = 2 }, W6N5 = { sources = 1 }, W5N6 = { sources = 2 }, W5N4 = { sources = 0 } } }
sc.Game = { time = 1, rooms = { W5N5 = home }, creeps = {}, cpu = { limit = 2, bucket = 900 },
  map = { describeExits = function() return { ['1'] = 'W5N6', ['3'] = 'W4N5', ['5'] = 'W5N4', ['7'] = 'W6N5' } end } }
local function check(want1, want2, want3, why, fresh)
  Remotes.orders(Colony.new(home), 0, fresh or false)
  local a, b, d = Strategic.target('W5N5', 'remote'), Strategic.target('W5N5', 'remote2'), Strategic.target('W5N5', 'remote3')
  assert(a == want1 and b == want2 and d == want3, why .. ': ' .. tostring(a) .. ', ' .. tostring(b) .. ', ' .. tostring(d))
end
sc.Memory.cpuAvg = 1.9
check(nil, nil, nil, 'no headroom')
sc.Memory.cpuAvg = 0.9
check('W4N5', nil, nil, 'headroom for one')
sc.Memory.cpuAvg = 0.1
check('W4N5', 'W5N6', 'W6N5', 'the next most sources')
sc.Memory.cpuAvg = 1.9
check('W4N5', 'W5N6', 'W6N5', 'kept without headroom')
sc.Memory.roomIntel.W5N4.sources = 1
sc.Memory.roomIntel.W5N6.hostiles = 1
check('W4N5', 'W5N4', 'W6N5', 'moves off hostiles')
sc.Memory.roomIntel.W5N6.hostiles = 0
check('W4N5', 'W5N4', 'W6N5', 'keeps its room though a better one is back')
check('W4N5', 'W5N6', 'W6N5', 'chosen anew, the better one', true)
sc.Memory.roomIntel.W5N6.sources = 1
Strategic.set('W5N5', 'remote2', 'W5N4')
check('W4N5', 'W5N4', 'W6N5', 'chosen anew, no better one', true)
Strategic.set('W7N5', 'remote', 'W5N4')
check('W4N5', 'W5N6', 'W6N5', 'another colony mines it')
Strategic.set('W7N5', 'remote', nil)
Strategic.set('W7N5', 'expand', 'W5N6')
check('W4N5', 'W5N4', 'W6N5', 'another colony claims it')
`)
	if err != nil {
		t.Fatal(err)
	}
}

// Each remote creep keeps its room while the colony mines it; a new one goes where its role is
// shortest for the sources, not counting creeps about to die.
func TestRemoteCreepsAreShared(t *testing.T) {
	r := newTestLuaRuntime(t)
	seedMockScreepsModule(t, r)
	preloadStarter(t, r)
	err := doLuaString(r, "remote-share", `
local sc = require('screeps')
local RemoteRooms = require('remote_rooms')
local goal = function(room) return { target = room, since = 0, expires = 100 } end
local memory = { goals = { remote = goal('A'), remote2 = goal('B') } }
sc.Memory = { roomIntel = { A = { sources = 2 }, B = { sources = 1 } } }
sc.Game = { time = 1, creeps = {} }
local function creep(role, room, ttl)
  local c = { memory = { role = role, room = 'H', targetRoom = room }, ticksToLive = ttl }
  sc.Game.creeps[#sc.Game.creeps + 1] = c
  return c
end
local function pick(c) return RemoteRooms.assign(memory, 'H', 'remoteHauler', c) end
assert(pick() == 'A', 'the first room first')
creep('remoteHauler', 'A')
creep('remoteHarvester', 'B')
assert(pick() == 'B', 'none of its role is in B')
local b = creep('remoteHauler', 'B')
assert(pick() == 'A', 'A has two sources')
creep('remoteHauler', 'A')
assert(pick(b) == 'B', 'keeps its room')
b.ticksToLive = 100
assert(pick() == 'B', 'replaces the one about to die')
memory.goals.remote2 = goal('C')
assert(pick(b) == 'C', 'its room is no longer mined')
memory.goals.remote2 = nil
assert(pick(b) == 'A', 'one room left')
memory.goals.remote = nil
assert(pick(b) == nil, 'none')
`)
	if err != nil {
		t.Fatal(err)
	}
}
