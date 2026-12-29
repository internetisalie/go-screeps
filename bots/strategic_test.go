package bots

import "testing"

// The plan across rooms: checked every 10 ticks, when a room that serves is kept and one lost is
// replaced; chosen anew at an epoch; reviewed at once when a colony is won, lost or grown. A lost
// colony's orders go with it, and all lapse once the checks stop.
func TestStrategicReview(t *testing.T) {
	r := newTestLuaRuntime(t)
	seedMockScreepsModule(t, r)
	preloadStarter(t, r)
	err := doLuaString(r, "strategic", `
local sc = require('screeps')
local Strategic = require('strategic')
sc.Memory, sc.Game = {}, { time = 1000 }
local function colony(name, rcl) return { room = { name = name, energyCapacityAvailable = 300 }, rcl = rcl } end
local a, b = colony('W1N1', 1), colony('W2N1', 1)
local seen, best = {}, 'X'
local module = { name = 'm', orders = function(c, _, fresh)
  seen[#seen + 1] = c.room.name .. (fresh and '!' or '')
  Strategic.set(c.room.name, 'g', best)
end }
local function review(...)
  seen = {}
  Strategic.review({ ... }, { module, { name = 'none' } })
  return table.concat(seen, ' ')
end
local function check(got, want, why) assert(got == want, why .. ': ' .. tostring(got)) end
check(review(b, a), 'W1N1! W2N1!', 'the first review chooses every room, in order')
check(Strategic.target('W2N1', 'g'), 'X', 'ordered')
local goals = Strategic.goals('W2N1')
assert(#goals == 1 and goals[1].name == 'g' and goals[1].target == 'X' and goals[1].by == 'strategy', 'its goals')
sc.Game.time = 1001
check(review(a, b), '', 'not due')
b.rcl = 2
check(review(a, b), 'W1N1 W2N1', 'a colony grew')
sc.Game.time = 1030
check(review(a, b), 'W1N1 W2N1', 'a check')
sc.Game.time = 1500
check(review(a, b), 'W1N1! W2N1!', 'the next epoch')
assert(#Strategic.goals('W2N1') == 1, 'its orders stand')
sc.Game.time = 1530
assert(#Strategic.goals('W2N1') == 0, 'not without checks')
sc.Game.time = 1501
check(review(a), 'W1N1', 'a colony lost')
check(Strategic.target('W2N1', 'g'), nil, 'its orders are gone')
local made = sc.Memory.plans.strategy.made
check(made.epoch, 2, 'epochs counted')
check(made.order, 2, 'orders counted once')
`)
	if err != nil {
		t.Fatal(err)
	}
}

// The claim goes to the room that opens the most sources, its neighbours' that nobody owns or mines
// included, and a colony next to none of the best ones sends no claimer of its own.
func TestClaimsTheRoomThatOpensMost(t *testing.T) {
	r := newTestLuaRuntime(t)
	seedMockScreepsModule(t, r)
	preloadStarter(t, r)
	err := doLuaString(r, "claims", `
local sc = require('screeps')
local Colony, Strategic = require('colony'), require('strategic')
local function own(name)
  return { name = name, controller = { my = true, level = 4 }, energyCapacityAvailable = 1300,
    find = function(_, kind) return kind == sc.FIND.MY_SPAWNS and { {} } or {} end }
end
-- A row of rooms, two of them ours: C0 - C1 - O1 - O2 - C2 - C3, and C4 above C2.
local exits = { C0 = { 'C1' }, C1 = { 'C0', 'O1' }, O1 = { 'C1', 'O2' }, O2 = { 'O1', 'C2' }, C2 = { 'O2', 'C3', 'C4' } }
local mine = { owner = 'Me', sources = 2 }
sc.Memory = { cpuAvg = 0.1, rooms = {}, roomIntel = { O1 = mine, O2 = mine, C0 = { sources = 0 },
  C1 = { sources = 2 }, C2 = { sources = 2 }, C3 = { sources = 2 }, C4 = { sources = 1 } } }
sc.Game = { time = 1, gcl = { level = 3 }, rooms = { O1 = own('O1'), O2 = own('O2') }, cpu = { limit = 20, bucket = 900 },
  map = { describeExits = function(name) return exits[name] or {} end } }
local function claims(want1, want2, why)
  local a, b = Colony.new(sc.Game.rooms.O1):chooseExpandRoom(), Colony.new(sc.Game.rooms.O2):chooseExpandRoom()
  assert(a == want1 and b == want2, why .. ': ' .. tostring(a) .. ', ' .. tostring(b))
end
claims(nil, 'C2', 'one claim left: the room with more open around it')
sc.Game.gcl.level = 4
claims('C1', 'C2', 'two left: both rooms')
sc.Game.gcl.level = 3
Strategic.set('O2', 'remote', 'C3')
Strategic.set('O2', 'remote2', 'C4')
claims('C1', 'C2', 'as good: nothing is left open around either')
sc.Memory.roomIntel.C0.sources = 2
claims('C1', nil, 'more open around the other')
sc.Memory.roomIntel.C0.owner = 'Rival'
claims('C1', 'C2', 'a rival holds it')
sc.Memory.roomIntel.C0.owner = nil
sc.Game.rooms.O1.controller.level = 2
claims('C1', 'C2', 'O1 cannot claim yet, so O2 does not wait for it')
`)
	if err != nil {
		t.Fatal(err)
	}
}
