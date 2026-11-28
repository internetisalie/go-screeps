package bots

import (
	"testing"

	rt "github.com/arnodel/golua/runtime"
)

func TestBuilderOrderSurvivesRefillAndSkipsBlockedTarget(t *testing.T) {
	r := newTestLuaRuntime(t)
	seedMockScreepsModule(t, r)
	preload := preloadTable(t, r)
	for _, name := range []string{"builder_orders", "room_scan"} {
		data, err := StarterFS.ReadFile("starter/" + name + ".lua")
		if err != nil {
			t.Fatal(err)
		}
		fn, err := r.CompileAndLoadLuaChunk(name, data, rt.TableValue(r.GlobalEnv()))
		if err != nil {
			t.Fatal(err)
		}
		preload.Set(rt.StringValue(name), rt.FunctionValue(fn))
	}
	err := doLuaString(r, "orders", `
local sc=require('screeps'); local run=require('builder_orders'); local moves=0; local built=0
local first={id='first',pos={},structureType=sc.STRUCTURE.SPAWN}; local second={id='second',pos={},structureType=sc.STRUCTURE.ROAD}
local live={first=first,second=second}; local room={name='W9N8',controller={level=1}}
function room:find(kind) if kind==sc.FIND.MY_CONSTRUCTION_SITES then return {first,second} end return {} end
local open=false;local creep={pos={x=5,y=4,getRangeTo=function() return 8 end}}
function creep:build(t) if t==first and not open then return sc.ERR.NOT_IN_RANGE end;built=built+1;return sc.OK end
function creep:moveTo() moves=moves+1; return sc.OK end -- an accepted move that never advances
local a={creep=creep,memory={working=true},room=room,acquireWorkerEnergy=function() end}
sc.Game.getObjectById=function(id)return live[id] end
local function step(t) sc.Game.time=t;run(a,function(st)return st==sc.STRUCTURE.SPAWN and 1 or 3 end) end
for t=1,20 do step(t) end
assert(moves==3 and built>0 and a.memory.builderOrder.target=='second','must back off and build the alternate site')
a.memory.working=false;step(21);assert(a.memory.builderOrder.target=='second','refilling must retain order')
open=true;a.memory.working=true;step(100);assert(a.memory.builderOrder.target=='second','expiry alone must not replace a productive order')
live.second=nil;step(101);assert(a.memory.builderOrder.target=='first','reconsider accessible work after job completion')
`)
	if err != nil {
		t.Fatal(err)
	}
}

func TestRosterAdmissionUnderSustainedLoad(t *testing.T) {
	r := newTestLuaRuntime(t)
	src, err := StarterFS.ReadFile("starter/process.lua")
	if err != nil {
		t.Fatal(err)
	}
	fn, err := doLuaStringRet(r, "process.lua", string(src))
	if err != nil {
		t.Fatal(err)
	}
	r.GlobalEnv().Set(rt.StringValue("offer"), fn)
	err = doLuaString(r, "process-test", `
local game={time=10,cpu={getUsed=function()return 3 end}}
local memory={}; local calls=0; local function work() calls=calls+1 end
local function tick(urgent) offer(memory,'W8N8','roster',10,urgent,game,work) end
tick(true);assert(calls==1,'bootstrap must run under load')
game.time=11;tick(false);assert(calls==1,'existing roster remains usable')
game.time=memory.processes.roster.due;tick(false);assert(calls==1,'defer optional work over budget')
game.time=game.time+10;tick(false);assert(calls==2,'overload must not starve the room')
game.time=game.time+1;tick(true);assert(calls==3,'threat changes bypass interval')
`)
	if err != nil {
		t.Fatal(err)
	}
}
