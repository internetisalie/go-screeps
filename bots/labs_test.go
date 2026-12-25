package bots

import "testing"

// A batch stands while the hub carries the whole of one of its reagents: ended then, the hub would
// take the reagent back, and the batch would start again.
func TestLabsBatchStandsWhileHubCarriesReagent(t *testing.T) {
	r := newTestLuaRuntime(t)
	loadStarterModules(t, r, "room_scan", "hub_load", "labs")
	if err := doLuaString(r, "batch", `
local sc=require('screeps')
sc.LAB={REACTION_AMOUNT=5, BOOST_MINERAL=30}
sc.REACTIONS={G={H='GH'}, H={G='GH'}, L={U='UL'}, U={L='UL'}}
sc.Game.time=1
local Labs=require('labs')
Labs.boostWant=function() return nil end
local lab={store={}, cooldown=0}
Labs.roles=function() return lab, lab, {lab}, {} end
local room={name='W1N1', terminal={store={H=1000}}, storage={store={}}}
local rmem={lab={product='GH', a='G', b='H', left=360, rank=4}}
local batch=rmem.lab
sc.Game.creeps={hub={memory={role='hub'}, room={name='W1N1'}, store={G=360}}}
Labs.run(room, rmem)
assert(rmem.lab==batch, 'the batch stands with its G on the hub')
sc.Game.time=2; sc.Game.creeps={}
Labs.run(room, rmem)
assert(rmem.lab==nil, 'and ends without G')
`); err != nil {
		t.Fatal(err)
	}
}
