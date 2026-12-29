package bots

import "testing"

// TestDepositRules covers the starter's deposit rules that the scenarios (bots/scenarios/
// deposits.lua) cannot reach: which rooms are highways and keeper rooms, the route around
// keeper and foreign rooms, the bodies, and a harvester's yield over its life.
func TestDepositRules(t *testing.T) {
	r := newTestLuaRuntime(t)
	seedMockScreepsModule(t, r)
	preloadStarter(t, r)
	err := doLuaString(r, "deposit_rules", `
local sc=require('screeps'); local D, E=require('deposits'), require('expedition'); local armed=require('roles').armed
local function check(got, want, msg) if got~=want then error(msg..': got '..tostring(got)..', want '..tostring(want), 2) end end

check(E.isHighway("W10N7"), true, "x on a sector line")
check(E.isHighway("W9N0"), true, "y on a sector line")
check(E.isHighway("W9N7"), false, "inside a sector")

check(E.isKeeperRoom("W4N4"), true, "4,4")
check(E.isKeeperRoom("E16S14"), true, "6,4 in another sector")
check(E.isKeeperRoom("W5N5"), false, "the sector centre")
check(E.isKeeperRoom("W5N3"), false, "3 is outside the ring")
check(E.isKeeperRoom("W7N5"), false, "7 is outside the ring")
check(E.isKeeperRoom("W3N5"), false, "x 3 is outside the ring")
check(E.isKeeperRoom("W5N7"), false, "y 7 is outside the ring")

-- Expedition.route asks Game.map.findRoute to go around keeper rooms and other players' rooms.
local cost
sc.Game.rooms = { W8N7 = { controller = { my = true } } }
sc.Memory.roomIntel = { W7N7 = { owner = "Rival" }, W8N7 = { owner = "Starter" } }
sc.Game.map = { findRoute = function(from, to, opts)
    cost = opts.routeCallback
    return { { exit = 7, room = "W10N7" }, { exit = 1, room = "W10N8" } }
end }
local rooms = E.route("W9N7", "W10N8")
check(#rooms, 2, "two rooms")
check(rooms[1] .. rooms[2], "W10N7W10N8", "in order")
check(cost("W6N5"), math.huge, "a keeper room is closed")
check(cost("W7N7"), math.huge, "another player's room is closed")
check(cost("W8N7"), 1, "the colony's own room is open")
check(cost("W9N8"), 1, "an unowned room is open")
sc.Game.map.findRoute = function() return sc.ERR.NO_PATH end
check(E.route("W9N7", "W10N8"), nil, "no route")

check(D.harvesterBody(899), nil, "under 5 WORK")
check(#D.harvesterBody(900), 5 + 2 + 6, "5 WORK, 2 CARRY, 6 MOVE")
check(#D.harvesterBody(10000), 20 + 2 + 21, "at most 20 WORK")
check(E.haulerBody(399), nil, "under 4 CARRY")
check(#E.haulerBody(10000), 32, "at most 16 CARRY")

check(D.lifeYield(10, 10, 500), 1000, "10 WORK, cooldown 10, 500 ticks away")
check(D.lifeYield(10, 0, 0), 15000, "a fresh deposit cools down at least a tick")
check(D.lifeYield(10, 5, 2000), 0, "too far to arrive")

-- Travel: measured by the first creep to arrive, else 50 ticks a room.
local e = {}
check(E.travelTicks(e, "W9N7", 3), 150, "3 rooms, unmeasured")
local mem = { room = "W9N7" }
E.arrived(e, mem, 1200)
check(mem.outbound, 300, "the life spent on the way out")
check(E.travelTicks(e, "W9N7", 3), 300, "measured")
check(E.travelTicks(e, "W8N6", 3), 150, "another colony's trip is its own")

-- A hauler heads home with its way out and 50 ticks of life left.
check(E.homeBound({ travel = 150 }, 201), false, "201 ticks for a 150-tick trip")
check(E.homeBound({ travel = 150 }, 199), true, "199 ticks for a 150-tick trip")
check(E.homeBound({ travel = 150, outbound = 300 }, 349), true, "its own measure is longer")
check(E.homeBound({ travel = 300, outbound = 150 }, 349), true, "the colony's measure is longer")
check(E.homeBound({ outbound = 300 }, 351), false, "a trip out, not a round trip")

-- Deposits.ready: RCL 6, a storage, no threat, and the colony's own mineral mined first.
local n = 0
local function colony(o)
    n = n + 1
    local found = { [sc.FIND.MINERALS] = o.mineral and { { id = "m" .. n, mineralAmount = o.mineral } } or {},
        [sc.FIND.MY_STRUCTURES] = o.extractor and { { structureType = sc.STRUCTURE.EXTRACTOR } } or {} }
    local room = { name = "R" .. n, storage = o.storage ~= false and {} or nil,
        find = function(_, kind) return found[kind] or {} end }
    return { rcl = o.rcl or 6, room = room, facts = { threatLevel = o.threat or 0 }, counts = o.counts or {} }
end
sc.Game.getObjectById = function() return nil end
check(D.ready(colony({})), true, "RCL 6 with a storage")
check(D.ready(colony({ rcl = 5 })), false, "RCL 5")
check(D.ready(colony({ storage = false })), false, "no storage")
check(D.ready(colony({ threat = 1 })), false, "a threat")
check(D.ready(colony({ mineral = 100, extractor = true })), false, "its mineral unmined")
check(D.ready(colony({ mineral = 100, extractor = true, counts = { mineralHarvester = 1 } })), true, "its mineral mined")
check(D.ready(colony({ mineral = 100, extractor = true }), true), true, "working one: the mineral harvester is being replaced")
check(D.ready(colony({ threat = 1 }), true), true, "working one: a threat")
check(D.ready(colony({ mineral = 0, extractor = true })), true, "its mineral spent")
check(D.ready(colony({ mineral = 100 })), true, "no extractor")

-- Deposits.choose: what starts the colony on a deposit, and what ends one it works. 14 WORK 50
-- ticks away bring home 1,015 units at cooldown 20, 507 at 40 and 495 at 41.
sc.Game.time = 1000
local function choose(o)
    local c = colony({ threat = o.threat })
    c.room.energyCapacityAvailable = 2300
    c.memory = { goals = {} }
    for name, target in pairs(o.goals or {}) do c.memory.goals[name] = { target = target, since = 1, expires = 1010 } end
    sc.Memory.deposits = {}
    for id, cooldown in pairs(o.deposits) do
        sc.Memory.deposits[id] = { room = "D" .. id, lastCooldown = cooldown, decays = o.decays or 5000,
            colony = o.claimedBy, claimed = o.claimedBy and 990, routes = { [c.room.name] = 1 } }
    end
    sc.Memory.roomIntel = { Da = { hostiles = o.hostiles or 0, armed = o.armed or 0, lastSeen = 900 } }
    return D.choose(c), c.memory
end
local held = { deposit = "a" }
check(choose({ deposits = { a = 20 } }), "a", "starts on one worth the trip")
check(choose({ deposits = { a = 21 } }), nil, "not on a slower one")
check(choose({ deposits = { a = 5 }, goals = { expand = "W1N1" } }), nil, "not with a room to claim")
check(choose({ deposits = { a = 5 }, threat = 1 }), nil, "not under a threat")
check(choose({ deposits = { a = 5 }, hostiles = 1 }), nil, "not beside a hostile")
check(choose({ deposits = { a = 40 }, goals = held }), "a", "keeps one that has slowed")
check(choose({ deposits = { a = 41 }, goals = held }), nil, "until it is too slow")
check(choose({ deposits = { a = 40, b = 5 }, goals = held }), "a", "keeps it though another is better")
check(choose({ deposits = { a = 41, b = 5 }, goals = held }), "b", "too slow: takes the other")
check(choose({ deposits = { a = 5 }, goals = { deposit = "a", expand = "W1N1" } }), "a", "keeps it with a room to claim")
check(choose({ deposits = { a = 41, b = 5 }, goals = { deposit = "a", expand = "W1N1" } }), "b", "too slow: moves on, with a room to claim")
check(choose({ deposits = { a = 41, b = 5 }, goals = held, threat = 1 }), "b", "too slow: moves on, under a threat")
check(choose({ deposits = { a = 5 }, goals = held, threat = 1, hostiles = 1 }), "a", "keeps it through a raid, beside a worker")
check(choose({ deposits = { a = 5 }, goals = held, hostiles = 1, armed = 1 }), nil, "armed hostiles end it")
check(choose({ deposits = { a = 5 }, goals = held, claimedBy = "Z" }), nil, "another colony's claim ends it")
check(choose({ deposits = { a = 5 }, goals = held, decays = 1000 }), nil, "it is gone")
local _, m = choose({ deposits = { a = 5 }, goals = held, decays = 1000 })
check(m.depositHaulers, nil, "no haulers for none")

-- CreepAgent.armed: only a live ATTACK or RANGED_ATTACK part makes a hostile one to flee.
local function creep(...) local body = {} for i, p in ipairs({...}) do body[i] = { type = p[1], hits = p[2] } end return { body = body } end
check(armed({ creep({ sc.PART.WORK, 100 }, { sc.PART.CARRY, 100 }) }), false, "a worker")
check(armed({ creep({ sc.PART.WORK, 100 }), creep({ sc.PART.ATTACK, 100 }) }), true, "ATTACK")
check(armed({ creep({ sc.PART.RANGED_ATTACK, 100 }) }), true, "RANGED_ATTACK")
check(armed({ creep({ sc.PART.ATTACK, 0 }) }), false, "a dead ATTACK part")

-- Expedition.travel walks the route a room at a time, kept in memory until the creep leaves it.
local searches, moves = 0, {}
sc.Game.map.findRoute = function(from, to)
    searches = searches + 1
    if from == "A" then return { { room = "B" }, { room = "C" }, { room = "D" } } end
    return { { room = "D" } }
end
local agent = { memory = {}, room = { name = "A" },
    moveAcrossExit = function(_, r) moves[#moves + 1] = r return true end }
check(E.travel(agent, "D"), true, "moves")
agent.room.name = "A"; E.travel(agent, "D")
agent.room.name = "B"; E.travel(agent, "D")
agent.room.name = "C"; E.travel(agent, "D")
check(table.concat(moves, ","), "B,B,C,D", "a room at a time")
check(searches, 1, "one route search")
agent.room.name = "X"; E.travel(agent, "D")
check(moves[#moves] .. searches, "D2", "off the route: search again")
sc.Game.map.findRoute = function() return sc.ERR.NO_PATH end
agent.memory._route = nil
check(E.travel(agent, "Z"), false, "no route")
`)
	if err != nil {
		t.Fatal(err)
	}
}
