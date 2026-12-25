package bots

import (
	"testing"

	rt "github.com/internetisalie/golua/runtime"
)

// loadStarterModules preloads the named starter modules over the mock screeps module.
func loadStarterModules(t *testing.T, r *rt.Runtime, names ...string) {
	t.Helper()
	seedMockScreepsModule(t, r)
	preload := preloadTable(t, r)
	for _, name := range names {
		data, err := botFile(StarterFS, "starter", name+".lua")
		if err != nil {
			t.Fatal(err)
		}
		fn, err := loadChunk(r, name, data, rt.TableValue(r.GlobalEnv()))
		if err != nil {
			t.Fatal(err)
		}
		preload.Set(rt.StringValue(name), rt.FunctionValue(fn))
	}
}

// tradeMocks is Lua that sets up the market constants, a store constructor and a map with
// distance by room name.
const tradeMocks = `
local sc=require('screeps')
sc.RESOURCE=sc.RESOURCE or {}; sc.RESOURCE.ENERGY='energy'
sc.ORDER={SELL='sell',BUY='buy'}
local dist={W1N1=0,NEAR=2,FAR=40}
sc.Game.map={getRoomLinearDistance=function(a,b) return dist[b] end}
local function store(cap, items)
  local s=items or {}
  return setmetatable(s,{__index=function(_,k)
    if k=='getCapacity' then return function() return cap end end
    if k=='getUsedCapacity' then return function() local n=0; for _,v in pairs(s) do n=n+v end; return n end end
    if k=='getFreeCapacity' then return function() local n=0; for _,v in pairs(s) do n=n+v end; return cap-n end end
    return 0 end})
end
local function cost(a,d) return math.ceil(a*(1-math.exp(-d/30))) end
`

// Trade.affordable is the largest amount whose send cost fits the budget; Trade.pick takes the
// best price net of transfer energy, within energy and credits, and nothing under DEAL_MIN unless
// it pays DEAL_CREDITS.
func TestTradePick(t *testing.T) {
	r := newTestLuaRuntime(t)
	loadStarterModules(t, r, "trade")
	err := doLuaString(r, "pick", tradeMocks+`
local T=require('trade')
for _,c in ipairs({{33,1},{284,10},{31607,30},{5000,2},{1,40}}) do
  local a=T.affordable(c[1],c[2])
  assert(cost(a,c[2])<=c[1] and cost(a+1,c[2])>c[1], 'affordable '..c[1]..'/'..c[2]..' = '..a)
end
assert(T.affordable(100,0)==math.maxinteger, 'no distance, no cost')
local near={id='near',price=1.0,amount=5000,roomName='NEAR'}
local far={id='far',price=1.1,amount=5000,roomName='FAR'}
local o,a=T.pick({near,far},'W1N1',2000,100000,false,0)
assert(o==far and a==2000,'selling: the better price wins when energy is cheap, got '..tostring(o and o.id))
T.ENERGY_VALUE=1
o=T.pick({near,far},'W1N1',2000,100000,false,0)
assert(o==near,'selling: the nearer order wins when energy is dear')
T.ENERGY_VALUE=0.05
o,a=T.pick({near,far},'W1N1',2000,cost(1500,40),false,0)
assert(o==far and a==1500,'the energy budget caps the amount, got '..tostring(a))
o,a=T.pick({near,far},'W1N1',2000,100000,true,600)
assert(o==near and a==600,'buying: the cheaper order, capped by credits, got '..tostring(o and o.id)..' '..tostring(a))
o=T.pick({near,far},'W1N1',T.DEAL_MIN-1,100000,false,0)
assert(o==nil,'nothing under DEAL_MIN')
local dear={id='dear',price=T.DEAL_CREDITS/2,amount=10,roomName='NEAR'}
o,a=T.pick({dear},'W1N1',2,100000,false,0)
assert(o==dear and a==2,'two paying DEAL_CREDITS')
o=T.pick({dear},'W1N1',1,100000,false,0)
assert(o==nil,'one paying half of it')
o=T.pick({dear},'W1N1',0,100000,false,0)
assert(o==nil,'none')
`)
	if err != nil {
		t.Fatal(err)
	}
}

// Trade.hubJob fills the terminal's energy from the storage above its floor, returns energy
// beyond the band, then moves the storage's minerals in up to TERMINAL_MINERALS.
func TestTradeHubJob(t *testing.T) {
	r := newTestLuaRuntime(t)
	loadStarterModules(t, r, "trade")
	err := doLuaString(r, "hub", tradeMocks+`
local T=require('trade')
local function job(s,tm) return T.hubJob({store=store(1000000,s)},{store=store(300000,tm)},800) end
local res,toT,n=job({energy=100000},{energy=0})
assert(res=='energy' and toT and n==800,'fill the terminal')
res,toT,n=job({energy=T.STORAGE_FLOOR+300},{energy=0})
assert(res=='energy' and toT and n==300,'only storage energy above its floor, got '..tostring(n))
res=job({energy=T.STORAGE_FLOOR},{energy=0})
assert(res==nil,'nothing to fill from')
res,toT,n=job({energy=100000},{energy=T.TERMINAL_ENERGY+T.ENERGY_BAND+500})
assert(res=='energy' and not toT and n==800,'return the excess')
res,toT,n=job({energy=100000,O=20000},{energy=T.TERMINAL_ENERGY})
assert(res=='O' and toT and n==800,'move minerals in')
res,toT,n=job({energy=100000,O=20000},{energy=T.TERMINAL_ENERGY,H=T.TERMINAL_MINERALS-100})
assert(res=='O' and n==100,'up to TERMINAL_MINERALS, got '..tostring(n))
res=job({energy=100000,O=20000},{energy=T.TERMINAL_ENERGY,H=T.TERMINAL_MINERALS})
assert(res==nil,'the terminal holds enough minerals')
`)
	if err != nil {
		t.Fatal(err)
	}
}

// Trade.run sells the room's mineral beyond MINERAL_KEEP, else buys a base mineral the colony
// lacks; it waits out the cooldown and keeps ENERGY_FLOOR and CREDIT_RESERVE.
func TestTradeRun(t *testing.T) {
	r := newTestLuaRuntime(t)
	loadStarterModules(t, r, "trade")
	err := doLuaString(r, "run", tradeMocks+`
local T=require('trade')
local deals={}; local lookups=0
local orders={
  {id='buyO',type='buy',resourceType='O',price=1,amount=50000,roomName='NEAR'},
  {id='sellH',type='sell',resourceType='H',price=1,amount=50000,roomName='NEAR'},
}
sc.Game.market={credits=10000,
  getAllOrders=function(f) lookups=lookups+1; local out={}; for _,o in ipairs(orders) do if o.type==f.type and o.resourceType==f.resourceType then out[#out+1]=o end end; return out end,
  deal=function(id,amount,room) deals[#deals+1]={id=id,amount=amount}; return sc.OK end}
local base={energy=T.ENERGY_FLOOR+5000,O=T.MINERAL_KEEP+2000}
for _,m in ipairs({'U','L','K','Z','X'}) do base[m]=T.BASE_STOCK end
local terminal={my=true,cooldown=0,store=store(300000,base)}
local room={name='W1N1',terminal=terminal,storage={store=store(1000000,{})}}
function room:find() return {{mineralType='O'}} end
assert(T.run(room)==sc.OK and deals[1].id=='buyO' and deals[1].amount==2000,'sell the surplus')
terminal.store.O=T.MINERAL_KEEP
assert(T.run(room)==sc.OK and deals[2].id=='sellH' and deals[2].amount==T.BASE_STOCK,'buy the missing H')
terminal.store.H=0; room.storage.store.H=T.BASE_STOCK
assert(T.run(room)==nil,'H in the storage counts')
room.storage.store.H=nil; terminal.store.H=0; terminal.store.Z=0
orders[#orders+1]={id='sellZ',type='sell',resourceType='Z',price=1,amount=50000,roomName='NEAR'}
assert(T.run(room,{first='Z'})==sc.OK and deals[#deals].id=='sellZ','buy the awaited mineral first')
assert(T.run(room)==sc.OK and deals[#deals].id=='sellH','in order without one')
terminal.store.Z=T.BASE_STOCK
room.storage.store.H=nil; terminal.store.H=T.BASE_STOCK
assert(T.run(room)==nil,'nothing to do')
terminal.store.H=0; terminal.cooldown=3
assert(T.run(room)==nil,'cooling down')
terminal.cooldown=0; terminal.store.energy=T.ENERGY_FLOOR
assert(T.run(room)==nil,'no energy above the floor')
terminal.store.energy=T.ENERGY_FLOOR+5000; sc.Game.market.credits=T.CREDIT_RESERVE
lookups=0
assert(T.run(room)==nil and lookups==0,'no credits above the reserve, and no order lookups for it')
`)
	if err != nil {
		t.Fatal(err)
	}
}
