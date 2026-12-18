package bots

import "testing"

// TestThreatLevel covers how a room rates the hostiles in it (defense.lua assessThreat): creeps
// that can attack, heal, dismantle or claim make a threat by their strength, and creeps that can
// do none of these, a scout or an empty hauler, make none, so they draw no defender and hold back
// no raid, expansion or industry.
func TestThreatLevel(t *testing.T) {
	r := newTestLuaRuntime(t)
	seedMockScreepsModule(t, r)
	preloadStarter(t, r)
	err := doLuaString(r, "threat_level", `
local sc=require('screeps')
local function check(got, want, msg) if got~=want then error(msg..': got '..tostring(got)..', want '..tostring(want), 2) end end
package.loaded.room_scan = function(room) return room.hostiles end
package.loaded.structures = setmetatable({}, { __call = function() return {} end })
sc.Memory = { rooms = {} }
sc.Game = { time = 1 }
local D = require('defense')
local function level(...)
	local room = { name = "W1N1", hostiles = {}, energyCapacityAvailable = 300 }
	for _, body in ipairs({ ... }) do room.hostiles[#room.hostiles + 1] = { body = body } end
	local d = D.new(room)
	local lvl = d:assessThreat()
	return lvl, d:desiredDefenders()
end
check(level(), 0, "no hostiles")
check(level({ "move" }), 0, "a scout")
check(level({ "carry", "move" }, { "move" }), 0, "an empty hauler and a scout")
check(level({ "work", "move" }), 1, "a dismantler")
check(level({ "attack", "attack", "attack", "move" }), 2, "three ATTACK")
check(level({ "move" }, { "attack", "move" }), 1, "a scout with a brawler")
local _, defenders = level({ "move" })
check(defenders, 0, "no defender for a scout")
`)
	if err != nil {
		t.Fatal(err)
	}
}

// TestRangedDefenderForKiters: with only kiters in the room (RANGED_ATTACK, no live ATTACK), the
// defender is ranged (defense.lua buildDefenderBody). A melee defender cannot catch a kiter, which
// shoots it down while it chases: on seed 2 without safe mode one skirmisher killed nine in a row
// and then the spawn.
func TestRangedDefenderForKiters(t *testing.T) {
	r := newTestLuaRuntime(t)
	seedMockScreepsModule(t, r)
	preloadStarter(t, r)
	err := doLuaString(r, "ranged_defender", `
local D = require('defense')
local function has(b, p) for _, x in ipairs(b) do if x == p then return true end end return false end
local function count(b, p) local n = 0 for _, x in ipairs(b) do if x == p then n = n + 1 end end return n end
local skirmisher = { body = { { type = "ranged_attack", hits = 100 }, { type = "move", hits = 100 }, { type = "move", hits = 100 } } }
local brawler = { body = { { type = "attack", hits = 100 }, { type = "move", hits = 100 } } }
local spent = { body = { { type = "attack", hits = 0 }, { type = "ranged_attack", hits = 100 } } }
local scout = { body = { { type = "move", hits = 100 } } }
assert(D.kitersOnly({ skirmisher }), "a skirmisher kites")
assert(D.kitersOnly({ skirmisher, spent }), "a dead ATTACK part does not count")
assert(not D.kitersOnly({ skirmisher, brawler }), "a brawler strikes in melee")
assert(not D.kitersOnly({ scout }) and not D.kitersOnly({}), "nothing shoots")

local c = { defense = { hostiles = { skirmisher } } }
local b = D.buildDefenderBody(300, c)
assert(has(b, "ranged_attack") and not has(b, "attack"), "ranged against kiters")
assert(count(b, "move") > count(b, "ranged_attack"), "a MOVE to spare")
local cost = 0 for _, p in ipairs(b) do cost = cost + ({ tough = 10, move = 50, ranged_attack = 150 })[p] end
assert(cost <= 300, "within budget, got " .. cost)
assert(count(D.buildDefenderBody(1300, c), "ranged_attack") == 6, "pairs fill a large budget")
c.defense.hostiles = { skirmisher, brawler }
assert(has(D.buildDefenderBody(300, c), "attack"), "melee while a brawler is in")
assert(has(D.buildDefenderBody(300), "attack"), "melee without a colony")
`)
	if err != nil {
		t.Fatal(err)
	}
}

// TestRangedDefenderKitesMelee: a ranged defender steps away from a melee hostile within 2 while it
// shoots (roles.lua defender, stepAwayFrom). Standing to trade with a brawler lost seed 9 without
// safe mode: the brawler killed the ranged defender and then the spawn.
func TestRangedDefenderKitesMelee(t *testing.T) {
	r := newTestLuaRuntime(t)
	seedMockScreepsModule(t, r)
	preloadStarter(t, r)
	err := doLuaString(r, "ranged_kite", `
local sc = require('screeps')
local A = require('roles')
local Hive = require('hive')
local function pos(x, y)
	local p = { x = x, y = y, roomName = 'W1N1' }
	function p:getRangeTo(o) local q = o.pos or o return math.max(math.abs(self.x - q.x), math.abs(self.y - q.y)) end
	function p:findClosestByRange(list)
		local best, bd = nil, math.huge
		for _, o in ipairs(list) do local d = self:getRangeTo(o) if d < bd then best, bd = o, d end end
		return best
	end
	return p
end
local function body(...) local b = {} for _, t in ipairs({ ... }) do b[#b + 1] = { type = t, hits = 100 } end return b end
local moved, shot
Hive.moveTo = function(_, x, y) moved = { x = x, y = y } return 0 end
local brawler = { id = 'b', pos = pos(26, 25), body = body('attack', 'attack', 'move', 'move') }
local hostiles = { brawler }
local room = { name = 'W1N1', find = function(_, kind) if kind == sc.FIND.HOSTILE_CREEPS then return hostiles end return {} end,
	getTerrain = function() return { get = function() return 0 end } end }
local function defender(parts)
	local creep = { pos = pos(25, 25), body = body(table.unpack(parts)), memory = {} }
	function creep:rangedAttack(t) shot = t.id return 0 end
	function creep:rangedMassAttack() shot = 'mass' return 0 end
	function creep:attack(t) shot = 'melee ' .. t.id return 0 end
	return setmetatable({ creep = creep, room = room, memory = { room = 'W1N1' } }, { __index = A })
end
sc.Game.time = 100

defender({ 'ranged_attack', 'move', 'move' }):defender()
assert(shot ~= nil, 'it shoots')
assert(moved and moved.x == 24, 'steps away from the brawler, got ' .. tostring(moved and moved.x))

moved, shot = nil, nil
brawler.pos = pos(28, 25)
defender({ 'ranged_attack', 'move', 'move' }):defender()
assert(shot == 'b' and moved == nil, 'out of reach at 3: shoots and holds')

moved, shot = nil, nil
brawler.pos = pos(26, 25)
brawler.body = body('ranged_attack', 'move', 'move')
defender({ 'ranged_attack', 'move', 'move' }):defender()
assert(moved == nil, 'a kiter is no reason to back away')

moved, shot = nil, nil
brawler.body = body('attack', 'move')
room.getTerrain = function() return { get = function(_, x) return x == 24 and sc.TERRAIN.WALL or 0 end } end
defender({ 'ranged_attack', 'move', 'move' }):defender()
assert(moved == nil, 'walled in behind: no tile is farther, so it holds and shoots')
`)
	if err != nil {
		t.Fatal(err)
	}
}
