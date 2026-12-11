package bots

import (
	"testing"

	rt "github.com/internetisalie/golua/runtime"
)

func TestBuilderOrderSurvivesRefillAndSkipsBlockedTarget(t *testing.T) {
	r := newTestLuaRuntime(t)
	seedMockScreepsModule(t, r)
	preload := preloadTable(t, r)
	for _, name := range []string{"builder_orders", "room_scan", "structures"} {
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

// Room plans are packed into strings in Memory; unpacking must restore them.
func TestRoomPlanPackRoundTrip(t *testing.T) {
	r := newTestLuaRuntime(t)
	seedMockScreepsModule(t, r)
	preload := preloadTable(t, r)
	for _, name := range []string{"planner", "lab_stamp", "room_scan"} {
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
	err := doLuaString(r, "plan-pack", `
local P=require('planner')
local plan={spawnX=14,spawnY=35,rcl=4,lastTick=9,
  roads={{x=1,y=2},{x=49,y=0}}, perimeter={{x=11,y=2,stype='constructedWall'},{x=3,y=4,stype='rampart'}},
  towers={}, storage={x=12,y=33}, odd={{x=1,y=1,roomName='W1N1'}}}
local packed=P.packPlan(plan)
assert(type(packed.roads)=='string' and type(packed.perimeter)=='string' and type(packed.odd)=='table', 'position lists pack, others stay')
local back=P.unpackPlan(packed)
local function same(a,b)
  if type(a)~='table' or type(b)~='table' then return a==b end
  for k,v in pairs(a) do if not same(v,b[k]) then return false end end
  for k in pairs(b) do if a[k]==nil then return false end end
  return true
end
assert(same(plan,back),'round trip must restore the plan')
`)
	if err != nil {
		t.Fatal(err)
	}
}

// A site that completes is picked up by the structure index on the next tick,
// even when another site is placed on that tick and the site count is unchanged.
func TestStructureIndexSeesCompletedSite(t *testing.T) {
	r := newTestLuaRuntime(t)
	seedMockScreepsModule(t, r)
	preload := preloadTable(t, r)
	for _, name := range []string{"room_scan", "structures"} {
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
	err := doLuaString(r, "index", `
local sc=require('screeps'); local structuresOf=require('structures')
local live={}
sc.Game.getObjectById=function(id) return live[id] end
local structures, sites = {}, {}
local function room() -- room wrappers are rebuilt every tick
    local rm={name='W1N1'}
    function rm:find(kind)
        if kind==sc.FIND.STRUCTURES then return structures end
        if kind==sc.FIND.CONSTRUCTION_SITES then return sites end
        return {}
    end
    return rm
end
local function add(id) local s={id=id,structureType=sc.STRUCTURE.CONTAINER,hits=1,hitsMax=1}; live[id]=s; structures[#structures+1]=s end
add('c1'); sites={{id='siteA'}}
sc.Game.time=1; assert(#structuresOf(room(), sc.STRUCTURE.CONTAINER)==1)
-- siteA completes as c2 and the planner places siteB on the same tick.
add('c2'); sites={{id='siteB'}}
sc.Game.time=2; assert(#structuresOf(room(), sc.STRUCTURE.CONTAINER)==2, 'completed site missing from the index')
`)
	if err != nil {
		t.Fatal(err)
	}
}

// Plan coordinates are plain {x, y}; PathFinder.search takes RoomPositions.
// Road paths must reach the pathfinder with the planner's room attached, not
// fall back to the Lua BFS, which costs several CPU on a long remote road.
func TestRoadPathGivesPathFinderRoomPositions(t *testing.T) {
	r := newTestLuaRuntime(t)
	seedMockScreepsModule(t, r)
	preload := preloadTable(t, r)
	for _, name := range []string{"planner", "lab_stamp", "room_scan"} {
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
	err := doLuaString(r, "road-path", `
local sc=require('screeps'); local P=require('planner')
sc.RoomPosition=function(x,y,roomName) return {x=x,y=y,roomName=roomName} end
local seen={}
sc.PathFinder={search=function(origin,goal)
    seen[#seen+1]={origin.roomName, goal.pos.roomName}
    if not (origin.roomName and goal.pos.roomName) then return {path={},incomplete=true} end
    return {path={{x=origin.x+1,y=origin.y,roomName=origin.roomName}}}
end}
-- No terrain: the BFS fallback would return an empty path.
local planner={room={name='W6N9'}}
local path=P.findRoadPath(planner,{x=40,y=44},{x=0,y=33})
assert(#seen==1 and seen[1][1]=='W6N9' and seen[1][2]=='W6N9','search must get RoomPositions in the plan room')
assert(#path==1 and path[1].x==41 and path[1].y==44,'path must come from the pathfinder')
-- A position that already names its room is passed through.
P.findRoadPath(planner,{x=1,y=1,roomName='W5N9'},{x=2,y=2})
assert(seen[2][1]=='W5N9' and seen[2][2]=='W6N9','a RoomPosition keeps its room')
`)
	if err != nil {
		t.Fatal(err)
	}
}
