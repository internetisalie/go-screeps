package bots

import "testing"

// TestEconomyUpgraders covers how many upgraders and builders the starter's economy wants and
// the unspent stock that grows them, what a missing miner or hauler loses, and the haulers its
// routes take.
func TestEconomyUpgraders(t *testing.T) {
	r := newTestLuaRuntime(t)
	seedMockScreepsModule(t, r)
	preloadStarter(t, r)
	err := doLuaString(r, "economy_upgraders", `
local sc=require('screeps'); local econ=require('mod.economy')
local function check(got, want, msg) if got~=want then error(msg..': got '..tostring(got)..', want '..tostring(want), 2) end end
local up=econ.upgraders
check(up(1, 0, true, 5000, false), 1, "RCL 1: one")
check(up(2, 3, false, 0, false), 2, "nothing unspent: two")
check(up(2, 3, false, 1000, false), 2, "a stock of 1000 is not surplus")
check(up(2, 3, false, 1001, false), 4, "surplus stock: one more than it has")
check(up(2, 0, false, 5000, false), 2, "never below two")
check(up(2, 8, false, 5000, false), 8, "capped at 8")
check(up(2, 3, true, 0, false), 4, "spawn idle and full: one more")
check(up(3, 3, false, 5000, true), 2, "raiding: the stock is the assault's")
check(up(3, 3, true, 0, true), 4, "raiding, spawn idle and full: one more")
check(up(3, 4, true, 0, true), 4, "raiding: capped at 4")
check(up(8, 3, true, 5000, false), 2, "RCL 8: two")
check(up(2, 3, false, 5000, false, true), 2, "sites the economy runs on: the surplus builds them")

local b=econ.builders
check(b(2, 2, false, 5000, false, true), 3, "surplus with key sites: one more builder")
check(b(1, 0, false, 5000, false, true), 1, "never below the room's own")
check(b(2, 4, true, 0, false, true), 4, "capped at 4")
check(b(2, 2, false, 5000, false, false), 2, "no key sites: the room's own")
check(b(2, 2, false, 0, false, true), 2, "nothing unspent: the room's own")
check(b(2, 2, false, 5000, true, true), 2, "raiding: the stock is the assault's")
check(econ.keySites({ {structureType=sc.STRUCTURE.ROAD}, {structureType=sc.STRUCTURE.RAMPART} }), false, "roads and ramparts are not")
check(econ.keySites({ {structureType=sc.STRUCTURE.ROAD}, {structureType=sc.STRUCTURE.EXTENSION} }), true, "an extension is")
check(econ.keySites({ {structureType=sc.STRUCTURE.CONTAINER} }), true, "a container is")

-- Miners and haulers: a creep of the side ahead of the other adds nothing until it catches up.
local d={miner=6, hauler=6}
local l=econ.losses(d, {miner=6, hauler=2}, 20)
check(l.hauler, 20/6, "haulers behind: a hauler's full share")
check(l.miner, 20/6*0.1, "haulers behind: a miner is held back")
l=econ.losses(d, {miner=2, hauler=6}, 20)
check(l.miner, 20/6, "miners behind: a miner's full share")
check(l.hauler, 20/6*0.1, "miners behind: a hauler is held back")
l=econ.losses(d, {miner=3, hauler=3}, 20)
check(l.miner, 20/6, "level: full shares")
check(l.hauler, 20/6, "level: full shares")
l=econ.losses({harvester=2}, {harvester=1}, 20)
check(l.harvester, 10, "harvesters: their share")

-- Haulers by route: a source's rate times its round trip is the energy on the way.
local plan=require('energy_plan')
check(plan.haulers({284, 182}, 200), 24, "466 ticks of round trips at 10 a tick in 200-energy loads")
check(plan.haulers({40, 40}, 200), 4, "short routes")
check(plan.haulers({100}, 0), 0, "no carry, no count")
check(plan.staff({3, 3}, 0, 300, true, {284, 182}, 200).hauler, 6, "capped at 3 a source")
check(plan.staff({3, 3}, 0, 300, true, {40, 50}, 200).hauler, 5, "sized by route")
check(plan.staff({3, 3}, 0, 300, true, {20, 20}, 200).hauler, 2, "never below one a source and two")
check(plan.staff({3, 3}, 0, 300, true).hauler, 2, "without routes: two")

local function store(n) return { getUsedCapacity=function(_, res) return res==sc.RESOURCE.ENERGY and n or 0 end } end
local n=0
local function room(structures, storage)
    n=n+1
    return { name='W'..n..'N1', storage=storage,
        find=function(_, kind) if kind==sc.FIND.STRUCTURES then return structures end return {} end }
end
local dropped={ {resourceType=sc.RESOURCE.ENERGY, amount=150}, {resourceType='H', amount=500} }
local structures={
    {structureType=sc.STRUCTURE.CONTAINER, store=store(400)},
    {structureType=sc.STRUCTURE.EXTENSION, store=store(50)},
}
check(econ.stock(room(structures), dropped), 550, "containers and dropped energy, nothing else")
check(econ.stock(room({}, {store=store(25000)}), {}), 5000, "storage above its 20000 reserve")
check(econ.stock(room({}, {store=store(15000)}), {}), 0, "storage under its reserve")
`)
	if err != nil {
		t.Fatal(err)
	}
}
