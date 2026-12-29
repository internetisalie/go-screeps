package bots

import (
	"strings"
	"testing"

	rt "github.com/internetisalie/golua/runtime"
)

// marketMocks sets up, over tradeMocks, a market whose orders are `book` (ours listed in
// Game.market.orders too) and which records the calls made, and a room W1N1 with a terminal and
// the mineral Z.
const marketMocks = tradeMocks + `
local M=require('market')
local T=require('trade')
local function check(got, want, msg) if got~=want then error(msg..': got '..tostring(got)..', want '..tostring(want), 2) end end
local book, calls = {}, {}
local function market(orders, credits)
  book, calls = orders, {}
  local mine={}
  for _,o in ipairs(orders) do if o.mine then mine[o.id]=o end end
  sc.Game.market={credits=credits or 10000, orders=mine,
    getAllOrders=function(f)
      local out={}
      for _,o in ipairs(book) do if o.type==f.type and o.resourceType==f.resourceType then out[#out+1]=o end end
      return out
    end,
    createOrder=function(p) calls[#calls+1]='create '..p.resourceType..' '..p.price..' '..p.totalAmount..' '..p.roomName; return sc.OK end,
    changeOrderPrice=function(id,p) calls[#calls+1]='price '..id..' '..p; return sc.OK end,
    cancelOrder=function(id) calls[#calls+1]='cancel '..id; return sc.OK end}
end
local function ask(res, price, extra)
  local o={id='ask'..res..price,type='sell',resourceType=res,price=price,amount=1000,remainingAmount=1000,roomName='NEAR'}
  for k,v in pairs(extra or {}) do o[k]=v end
  return o
end
local function bid(res, price) return {id='bid'..res..price,type='buy',resourceType=res,price=price,amount=1000,remainingAmount=1000,roomName='NEAR'} end
local room={name='W1N1',terminal={my=true,cooldown=0,store=store(300000,{energy=20000})}}
function room:find() return {{mineralType='Z'}} end
`

// Market.price asks a step under the cheapest other seller, never at or under the best bid;
// Market.run keeps one order a resource at that price, and Market.reserved holds the stock for it.
func TestMarketOrders(t *testing.T) {
	r := newTestLuaRuntime(t)
	loadStarterModules(t, r, "trade", "market")
	err := doLuaString(r, "orders", marketMocks+`
market({ask('Z',2), ask('Z',1.9), bid('Z',1.2)})
check(M.price('Z'), 1.881, "1% under the cheapest ask")
market({ask('Z',0.05), bid('Z',0.01)})
check(M.price('Z'), 0.049, "at least 0.001 under")
market({ask('Z',1.9), ask('Z',1.5,{mine=true}), bid('Z',1.2)})
check(M.price('Z'), 1.881, "our own order is not undercut")
market({ask('Z',1.21), bid('Z',1.2)})
check(M.price('Z'), nil, "1.198 is under the bid: deal instead")
market({ask('Z',1.22), bid('Z',1.2)})
check(M.price('Z'), 1.208, "just above the bid")
market({ask('Z',1.212), bid('Z',1.2)})
check(M.price('Z'), nil, "1.2 is the bid: deal instead")
market({ask('Z',1.51), bid('Z',1.5), bid('Z',1.2)})
check(M.price('Z'), nil, "under the best of the bids")
market({bid('Z',1.2)})
check(M.price('Z'), nil, "no other seller")

-- run: the mineral beyond MINERAL_KEEP, up to ORDER_SIZE.
local rmem={}
room.terminal.store.Z=T.MINERAL_KEEP+5000
market({ask('Z',2), bid('Z',1.2)})
check(M.run(room, rmem), 1, "one call")
check(calls[1], 'create Z 1.98 '..M.ORDER_SIZE..' W1N1', "order")
check(rmem.marketUnpriced, nil, "priced")
room.terminal.store.Z=T.MINERAL_KEEP+M.ORDER_MIN
market({ask('Z',2), bid('Z',1.2)})
M.run(room, rmem)
check(calls[1], 'create Z 1.98 '..M.ORDER_MIN..' W1N1', "what there is beyond the keep")
room.terminal.store.Z=T.MINERAL_KEEP+M.ORDER_MIN-1
market({ask('Z',2), bid('Z',1.2)})
check(M.run(room, rmem), 0, "too little for an order")
check(rmem.marketUnpriced.Z, true, "and so unpriced")

-- The fee leaves CREDIT_RESERVE: 1.98 x 2000 x 5% = 198.
room.terminal.store.Z=T.MINERAL_KEEP+M.ORDER_SIZE
market({ask('Z',2), bid('Z',1.2)}, M.CREDIT_RESERVE+198)
check(M.run(room, rmem), 1, "fee paid down to the reserve")
market({ask('Z',2), bid('Z',1.2)}, M.CREDIT_RESERVE+197)
check(M.run(room, rmem), 0, "fee unaffordable")
check(rmem.marketUnpriced.Z, true, "unaffordable: deals may sell it")

-- An open order is repriced when the asks move, left when they do not, cancelled when the
-- price falls to the bid, and a sold-out one gives way to a new order.
local own=ask('Z',1.98,{id='own',mine=true,roomName='W1N1'})
market({ask('Z',2), own, bid('Z',1.2)})
check(M.run(room, rmem), 0, "at its price")
market({ask('Z',1.9), own, bid('Z',1.2)})
M.run(room, rmem)
check(calls[1], 'price own 1.881', "repriced")
market({ask('Z',1.2), own, bid('Z',1.2)})
M.run(room, rmem)
check(calls[1], 'cancel own', "cancelled at the bid")
own.remainingAmount=0
market({ask('Z',2), own, bid('Z',1.2)})
M.run(room, rmem)
check(calls[1], 'create Z 1.98 '..M.ORDER_SIZE..' W1N1', "sold out: a new order")
own.remainingAmount=1000
room.terminal.store.Z=T.MINERAL_KEEP
market({ask('Z',2), own, bid('Z',1.2)})
M.run(room, rmem)
check(calls[1], 'cancel own', "nothing left to offer: cancelled")
local otherRoom=ask('Z',1.5,{id='far',mine=true,roomName='W2N2'})
room.terminal.store.Z=T.MINERAL_KEEP+M.ORDER_SIZE
market({ask('Z',2), otherRoom, bid('Z',1.2)})
M.run(room, rmem)
check(calls[1], 'create Z 1.98 '..M.ORDER_SIZE..' W1N1', "another room's order is not this room's")

-- Products beyond what is kept are offered too.
room.terminal.store.Z=0; room.terminal.store.wire=500
market({ask('wire',50), bid('wire',36)})
M.run(room, rmem, {wire=0})
check(calls[1], 'create wire 49.5 500 W1N1', "wire")

-- reserved: offered stock is held until a run finds no price; an open order's remainder always.
rmem={}
room.terminal.store.wire=0
room.terminal.store.Z=T.MINERAL_KEEP+5000
market({})
check(M.reserved(room, rmem).Z, M.ORDER_SIZE, "held before any run")
rmem.marketUnpriced={Z=true}
check(M.reserved(room, rmem).Z, nil, "unpriced: not held")
market({ask('Z',1.9,{id='own',mine=true,roomName='W1N1',remainingAmount=700})})
check(M.reserved(room, rmem).Z, 700, "an open order's remainder")
rmem.marketUnpriced=nil
room.terminal.store.Z=T.MINERAL_KEEP+300
check(M.reserved(room, rmem).Z, 700, "the larger of the two")
room.terminal.store.Z=T.MINERAL_KEEP
market({})
check(M.reserved(room, rmem).Z, nil, "nothing beyond the keep")
`)
	if err != nil {
		t.Fatal(err)
	}
}

// Trade.run sells nothing opts.reserve holds.
func TestTradeKeepsReservedStock(t *testing.T) {
	r := newTestLuaRuntime(t)
	loadStarterModules(t, r, "trade")
	err := doLuaString(r, "reserve", tradeMocks+`
local T=require('trade')
local deals={}
sc.Game.market={credits=0,
  getAllOrders=function(f) return {{id='buy'..f.resourceType,type='buy',resourceType=f.resourceType,price=5,amount=50000,roomName='NEAR'}} end,
  deal=function(id,amount) deals[#deals+1]=id..amount; return sc.OK end}
local base={energy=T.ENERGY_FLOOR+5000,Z=T.MINERAL_KEEP+2000,wire=500}
for _,m in ipairs({'H','O','U','L','K','X'}) do base[m]=T.BASE_STOCK end
local room={name='W1N1',terminal={my=true,cooldown=0,store=store(300000,base)},storage={store=store(1000000,{})}}
function room:find() return {{mineralType='Z'}} end
T.run(room, {sell={wire=0}, reserve={Z=1500, wire=300}})
assert(deals[1]=='buyZ500', 'the mineral beyond the keep and the reserve: '..tostring(deals[1]))
room.terminal.store.Z=T.MINERAL_KEEP+1500
T.run(room, {sell={wire=0}, reserve={Z=1500, wire=300}})
assert(deals[2]=='buywire200', 'all the mineral held: the wire beyond its reserve: '..tostring(deals[2]))
`)
	if err != nil {
		t.Fatal(err)
	}
}

// With minerals, the colony claims a room whose mineral it does not own yet first, one source
// being enough; without, the room with the most sources, at least two.
func TestExpandForMinerals(t *testing.T) {
	r := newTestLuaRuntime(t)
	seedMockScreepsModule(t, r)
	preload := preloadTable(t, r)
	for _, name := range []string{"colony", "cpu_budget", "planner", "lab_stamp", "defense", "room_scan", "structures", "process", "energy_plan", "source_seats", "roles", "agent", "haulers", "claims", "plans", "goals", "strategic", "remote_rooms", "haul_plan", "build_plan", "builders", "builder_orders", "hub_load", "labs", "power", "hub", "trade", "factory", "hive", "compose", "mod/expansion"} {
		data, err := botFile(StarterFS, "starter", name+".lua")
		if err != nil {
			t.Fatal(err)
		}
		fn, err := loadChunk(r, name, data, rt.TableValue(r.GlobalEnv()))
		if err != nil {
			t.Fatal(err)
		}
		preload.Set(rt.StringValue(strings.ReplaceAll(name, "/", ".")), rt.FunctionValue(fn))
	}
	err := doLuaString(r, "expand", `
local sc=require('screeps'); local Colony=require('colony')
sc.FIND.MINERALS=sc.FIND.MINERALS or 116
local home={name='W5N5',controller={my=true,level=4}}
function home:find(kind) if kind==sc.FIND.MINERALS then return {{mineralType='O'}} end return {} end
sc.Game={time=1,gcl={level=3},rooms={W5N5=home},cpu={limit=2,bucket=900},
  map={describeExits=function() return {['1']='W5N6',['3']='W4N5',['5']='W5N4',['7']='W6N5'} end}}
local function pick(intel, minerals)
  sc.Memory={rooms={},roomIntel=intel,cpuAvg=0.1}
  return Colony.new(home):chooseExpandRoom(minerals)
end
local intel={W5N6={sources=2,mineral='O'},W4N5={sources=1,mineral='Z'},W6N5={sources=3,mineral='O'}}
assert(pick(intel)=='W6N5', 'most sources')
assert(pick(intel, true)=='W4N5', 'a new mineral first, one source enough')
intel.W5N4={sources=2,mineral='U'}
assert(pick(intel, true)=='W5N4', 'of the new minerals, the most sources')
intel.W5N4.owner='Rival'; intel.W4N5.hostiles=1
assert(pick(intel, true)=='W6N5', 'owned and hostile rooms are out')
intel={W4N5={sources=0,mineral='Z'},W5N6={sources=1,mineral='O'}}
assert(pick(intel, true)==nil, 'a new mineral needs a source; an old one two')

-- The expansion module asks for a mineral room when the colony's facts say so.
local E=require('mod.expansion')
local asked='none'
local c={rcl=1, room=home, facts={claimMinerals=true}, chooseExpandRoom=function(_, m) asked=m end}
E.orders(c, 0, false)
assert(asked==true, 'claimMinerals passed on: '..tostring(asked))

-- Room intel records the room's mineral and its armed hostiles.
local Roles=require('roles')
local armed={body={{type=sc.PART.ATTACK,hits=100}}}
local unarmed={body={{type=sc.PART.WORK,hits=100},{type=sc.PART.RANGED_ATTACK,hits=0}}}
local seen={name='W3N3'}
function seen:find(kind)
  if kind==sc.FIND.HOSTILE_CREEPS then return {armed, unarmed, armed} end
  if kind==sc.FIND.MINERALS then return {{mineralType='K'}} end
  return {}
end
sc.Memory={}
Roles.recordRoomIntel(seen)
local i=sc.Memory.roomIntel.W3N3
assert(i.hostiles==3 and i.armed==2 and i.mineral=='K', 'intel '..tostring(i.hostiles)..' '..tostring(i.armed)..' '..tostring(i.mineral))
`)
	if err != nil {
		t.Fatal(err)
	}
}
