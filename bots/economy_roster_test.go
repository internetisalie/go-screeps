package bots

import "testing"

// TestEconomyUpgraders covers how many upgraders the starter's economy wants, and the
// unspent stock that grows them.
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
