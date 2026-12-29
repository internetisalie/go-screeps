package bots

import "testing"

// TestPowerBankRules covers the starter's power bank rules that the scenarios (bots/scenarios/
// powerbanks.lua) do not pin: the bodies, the party plan's limits, the attackers' hold on the
// last blow, when the haulers set out, what a stalled party loses once the bank is hit, and that a
// threat at home does not end a party under way.
func TestPowerBankRules(t *testing.T) {
	r := newTestLuaRuntime(t)
	seedMockScreepsModule(t, r)
	preloadStarter(t, r)
	err := doLuaString(r, "powerbank_rules", `
local sc=require('screeps'); local P=require('powerbanks'); local cost=require('arbiter').bodyCost
local function check(got, want, msg) if got~=want then error(msg..': got '..tostring(got)..', want '..tostring(want), 2) end end

-- A healer heals 12 a HEAL part; the bank returns 15 an ATTACK part: 25 HEAL keep 20 ATTACK.
check(P.healParts(2999), 0, "under 10 HEAL")
check(P.healParts(3000), 10, "10 HEAL at 3,000")
check(P.healParts(12900), 25, "at most 25 HEAL")
check(P.attackParts(3000), 8, "10 HEAL keep 8 ATTACK")
check(P.attackParts(12900), 20, "25 HEAL keep 20 ATTACK")
check(P.attackParts(2999), 0, "no healer, no attacker")
check(#P.healerBody(12900), 50, "25 HEAL, 25 MOVE")
check(cost(P.healerBody(12900)), 7500, "healer cost")
check(cost(P.attackerBody(12900)), 2600, "attacker cost")
check(P.attackerBody(2999), nil, "no attacker body")

-- plan(hits, power, ticksLeft, travel, free, energyCap, spawns) at RCL 8: 600 a pair a tick.
local p = P.plan(300000, 2000, 5000, 50, 8, 12900, 3)
check(p.duos, 1, "one pair cracks 300,000 in 500 ticks")
check(p.haulers, 3, "2,000 power in 800-unit loads")
check(p.dps, 600, "600 a pair")
p = P.plan(2000000, 3000, 5000, 50, 8, 12900, 3)
check(p.duos, 1, "one pair cracks 2,000,000 in 3,333 ticks")
check(p.cost, 3 * 10100 + 4 * 1600, "three generations of one pair, four haulers")
check(P.plan(2000000, 3000, 3000, 50, 8, 12900, 3).duos, 2, "3,000 ticks left: two pairs")
p = P.plan(2000000, 3000, 2000, 50, 8, 12900, 3)
check(p.duos, 3, "2,000 ticks left: three pairs")
check(p.cost, 3 * 10100 + 4 * 1600, "one generation of three pairs, four haulers")
check(P.plan(2000000, 3000, 2000, 50, 2, 12900, 3), nil, "two open tiles: two pairs are too slow")
check(P.plan(2000000, 3000, 1500, 50, 8, 12900, 3), nil, "too little time before it decays")
check(P.plan(2000000, 3000, 3000, 50, 8, 12900, 1).duos, 2, "one spawn: slower to send, still in time")
check(P.plan(2000000, 3000, 2000, 50, 8, 12900, 1), nil, "one spawn takes too long for 2,000 ticks")
check(P.plan(2000000, 600, 2000, 50, 8, 12900, 3), nil, "600 power is worth less than the party")
check(P.plan(300000, 2000, 5000, 50, 8, 2999, 3), nil, "no healer at this capacity")
check(P.plan(300000, 9000, 5000, 50, 8, 12900, 3).haulers, 6, "at most six haulers")

-- The attackers hold the last blow until the haulers in the room can carry the power.
local function creep(role, attack, space) local body = {} for i = 1, attack do body[i] = { type = sc.PART.ATTACK, hits = 100 } end
    return { memory = { role = role, bank = "b" }, body = body, store = { getFreeCapacity = function() return space end } } end
local here = { creep("bankAttacker", 20, 0) }
local room = { find = function() return here end }
check(P.hold(room, { id = "b", hits = 601, power = 1000 }), false, "one more blow leaves it standing")
check(P.hold(room, { id = "b", hits = 600, power = 1000 }), true, "the next blow breaks it, no hauler")
check(P.hold(room, { id = "b", hits = 600, power = 1000, ticksToDecay = 5 }), true, "about to decay, but no hauler to take it")
here[2] = creep("bankHauler", 0, 800)
check(P.hold(room, { id = "b", hits = 600, power = 1000 }), true, "800 of room for 1,000 power")
check(P.hold(room, { id = "b", hits = 600, power = 1000, ticksToDecay = 21 }), true, "21 ticks before the bank decays")
check(P.hold(room, { id = "b", hits = 600, power = 1000, ticksToDecay = 20 }), false, "20 ticks before: take the 800")
here[3] = creep("bankHauler", 0, 200)
check(P.hold(room, { id = "b", hits = 600, power = 1000 }), false, "room for all of it")
here[3].pos = { getRangeTo = function() return 4 end }
check(P.hold(room, { id = "b", hits = 600, power = 1000 }), true, "a hauler still on its way")
here[3].pos = nil
here[3].memory.bank = "other"
check(P.hold(room, { id = "b", hits = 600, power = 1000 }), true, "a hauler of another bank")

-- The party: pairs while the bank stands; haulers too once an attacker is out, due when a hauler
-- sent then (32 parts, 50 travel: 196 ticks) arrives as the bank breaks or decays, and the pairs
-- no more from then. Two pairs of 20 ATTACK take 1,200 a tick, so 235,200 hits is the turn. Once
-- the bank has been hit, the party's absence loses the power's share its pairs take a tick.
sc.POWER_BANK = sc.POWER_BANK or { HITS = 2000000 }
local bank = { hits = 2000000, power = 3000 }
sc.Memory.powerBanks = { b = bank }
local col = { room = { energyCapacityAvailable = 12900 }, counts = {},
    memory = { powerBank = "b", powerBankDuos = 2, powerBankHaulers = 6, powerBankTravel = 50 } }
local function party() local d, h = P.party(col) return d .. "/" .. h end
check(party(), "2/0", "an untouched bank: the pairs")
check(P.loss(col), nil, "an untouched bank: wants")
bank.hits = 1000000
check(math.floor(P.loss(col) + 0.5), 180, "hit: the power's share a tick")
bank.hits = 235200
check(party(), "2/0", "near breaking, no attacker out: still the pairs")
check(P.haulersDueIn(col), nil, "no attacker out: no haulers due")
col.counts.bankAttacker = 1
check(party(), "0/6", "near breaking, an attacker out: the haulers")
check(P.haulersDueIn(col), 0, "near breaking: due now")
bank.hits = 235201
check(party(), "2/6", "one hit more: the pairs, and the haulers reserved")
check(P.haulersDueIn(col), 1, "one hit more: due next tick")
bank.hits = 1200000
check(P.haulersDueIn(col), 804, "1,000 ticks of hits: due in 804")
sc.Game.time = 100
bank.decays = 500
check(P.haulersDueIn(col), 204, "decaying sooner: due by the decay")
bank.decays = nil
bank.hits = 600
check(P.loss(col), 3000 * 50, "one blow left: all of it")
bank.broken, bank.loot = true, 2000
check(party(), "0/6", "broken: the haulers")
check(P.loss(col), 2000 * 50, "broken: the power left")
col.memory.powerBank = nil
check(party(), "0/0", "no bank")
check(P.loss(col), nil, "no bank: no loss")

-- A threat at home keeps a colony from starting on a bank, not from finishing one.
sc.Game.time = 1000
sc.Memory.powerBanks = { k = { room = "W10N7", hits = 1000000, power = 3000, decays = 6000 } }
local home = { room = { name = "W9N7", storage = {}, energyCapacityAvailable = 12900 }, rcl = 8,
    facts = { threatLevel = 1 }, counts = {}, memory = { powerBank = "k", powerBankDuos = 2 } }
check(P.choose(home), "k", "under way: kept through a threat at home")
home.memory = {}
check(P.choose(home), nil, "not started: none under a threat")
`)
	if err != nil {
		t.Fatal(err)
	}
}

// TestHighwayWatch covers how a colony watches the highways near it (mod/deposits.lua): a scout
// sent sooner while it could go after banks, and an observer, when it has one, in the scout's
// place.
func TestHighwayWatch(t *testing.T) {
	r := newTestLuaRuntime(t)
	seedMockScreepsModule(t, r)
	preloadStarter(t, r)
	err := doLuaString(r, "highway_watch", `
local sc=require('screeps')
local function check(got, want, msg) if got~=want then error(msg..': got '..tostring(got)..', want '..tostring(want), 2) end end
local observed = {}
local observer = { observeRoom = function(_, room) observed[#observed + 1] = room return sc.OK end }
sc.STRUCTURE.OBSERVER = "observer"
package.loaded.structures = setmetatable({}, { __call = function(_, room, kind) return room.built[kind] or {} end })
local M, Banks = require('mod.deposits'), require('mod.powerbanks')
sc.Game.time = 3000
sc.Game.map = { describeExits = function(name) return name == "W10N7" and {} or nil end,
    findRoute = function(_, to) return { { room = to } } end }
sc.Memory.highways = { W10N7 = 1500 }
local function colony(o)
    local room = { name = "W9N7", storage = {}, energyCapacityAvailable = o.cap or 12900,
        built = { observer = o.observer and { observer } or {} },
        find = function() return {} end }
    local c = { rcl = o.rcl or 8, room = room, facts = { threatLevel = 0 }, counts = {}, memory = {} }
    if o.banks then Banks.sense(c) end
    return c
end
-- Seen 1,500 ticks ago: stale for banks (1,000), fresh for deposits alone (5,000).
check(M.wants(colony({ banks = true })).depositScout, 1, "after banks: a scout")
check(M.roles.depositScout.spawnMemory(colony({ banks = true })).ttl, 1000, "after banks: the scout's ttl")
check(M.wants(colony({})).depositScout, nil, "no powerbanks module: the room is fresh")
check(M.wants(colony({ banks = true, cap = 2999 })).depositScout, nil, "no healer at this capacity")
check(M.wants(colony({ banks = true, rcl = 7 })).depositScout, nil, "RCL 7: not after banks")
check(M.wants(colony({ banks = true, observer = true })).depositScout, nil, "an observer looks instead")
local c = colony({ banks = true, observer = true })
M.run(c)
check(observed[1], "W10N7", "observed")
check(c.memory.observed, "W10N7", "remembered")
`)
	if err != nil {
		t.Fatal(err)
	}
}
