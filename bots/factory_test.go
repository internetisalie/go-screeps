package bots

import "testing"

// factoryMocks sets up, over tradeMocks, a few COMMODITIES, the factory structure type and a
// structures module that finds room._factories.
const factoryMocks = tradeMocks + `
sc.STRUCTURE.FACTORY='factory'
sc.FIND.MINERALS=sc.FIND.MINERALS or 116
sc.COMMODITIES={
  wire={amount=20,cooldown=8,components={utrium_bar=20,silicon=100,energy=40}},
  utrium_bar={amount=100,cooldown=20,components={U=500,energy=200}},
  cell={amount=20,cooldown=8,components={lemergium_bar=20,biomass=100,energy=40}},
  lemergium_bar={amount=100,cooldown=20,components={L=500,energy=200}},
  alloy={amount=20,cooldown=8,components={zynthium_bar=20,metal=100,energy=40}},
  zynthium_bar={amount=100,cooldown=20,components={Z=500,energy=200}},
  condensate={amount=20,cooldown=8,components={keanium_bar=20,mist=100,energy=40}},
  keanium_bar={amount=100,cooldown=20,components={K=500,energy=200}},
  oxidant={amount=100,cooldown=20,components={O=500,energy=200}},
  U={amount=500,cooldown=20,components={utrium_bar=100,energy=200}},
  switch={amount=5,cooldown=70,level=1,components={wire=40,oxidant=95,utrium_bar=35,energy=20}},
  composite={amount=20,cooldown=50,level=1,components={utrium_bar=20,zynthium_bar=20,energy=20}},
  crystal={amount=6,cooldown=21,level=2,components={keanium_bar=6,energy=45}},
  transistor={amount=1,cooldown=59,level=2,components={switch=4,reductant=85,energy=8}},
}
sc.PWR={OPERATE_FACTORY=19}
package.preload.structures=function() return function(room) return room._factories or {} end end
local F=require('factory')
local function check(got, want, msg) if got~=want then error(msg..': got '..tostring(got)..', want '..tostring(want), 2) end end
local function colony(s, t, f, own)
  local factory={my=true,cooldown=0,store=store(50000,f or {}),id='fac'}
  function factory:produce(p) self.made=p; return sc.OK end
  local room={name='W1N1',storage={store=store(1000000,s)},terminal={my=true,store=store(300000,t or {})},_factories={factory}}
  function room:find() return own and {{mineralType=own}} or {} end
  return room, factory
end
local lookups=0
local function market(prices)
  lookups=0
  sc.Game.market={getAllOrders=function(f)
    lookups=lookups+1
    local p=prices[f.resourceType]
    return p and {{price=p}} or {}
  end}
end
`

// Factory.choose: a deposit resource's first commodity, else its bar, else the room's own
// mineral compressed while that pays; nothing while the storage and terminal hold under the
// energy floor between them.
func TestFactoryChoose(t *testing.T) {
	r := newTestLuaRuntime(t)
	loadStarterModules(t, r, "trade", "hub_load", "factory")
	err := doLuaString(r, "choose", factoryMocks+`
sc.Game.time=1000
market({})
local E=F.ENERGY_FLOOR+1000
local room, f = colony({energy=E, silicon=100, utrium_bar=20})
check(F.choose(room, f, {}), 'wire', "silicon and bars: wire")
room, f = colony({energy=F.ENERGY_FLOOR-1, silicon=100, utrium_bar=20})
check(F.choose(room, f, {}), nil, "under the energy floor")
room, f = colony({energy=F.ENERGY_FLOOR-1, silicon=100, utrium_bar=20}, {energy=40})
check(F.choose(room, f, {}), nil, "39 over the floor: short of a run's 40")
room, f = colony({energy=F.ENERGY_FLOOR-1, silicon=100, utrium_bar=20}, {energy=41})
check(F.choose(room, f, {}), 'wire', "the terminal's energy counts")
room.terminal.my=false
check(F.choose(room, f, {}), nil, "but not another's terminal's")
room, f = colony({energy=E, silicon=100, utrium_bar=10}, {utrium_bar=5}, {utrium_bar=5})
check(F.choose(room, f, {}), 'wire', "bars in the storage, terminal and factory all count")
room, f = colony({energy=E, silicon=100, U=500})
check(F.choose(room, f, {}), 'utrium_bar', "silicon but no bars: make them")
room, f = colony({energy=E, silicon=100, U=499})
check(F.choose(room, f, {}), nil, "no bars and too little utrium")
room, f = colony({energy=E, silicon=99, utrium_bar=20})
check(F.choose(room, f, {}), nil, "too little silicon")
room, f = colony({energy=E, silicon=99, biomass=100, lemergium_bar=20})
check(F.choose(room, f, {}), 'cell', "biomass")

-- Compression: the own mineral beyond Trade.MINERAL_KEEP, a run's worth, while it pays.
local T=require('trade')
market({O=1, oxidant=6})
room, f = colony({energy=E, O=T.MINERAL_KEEP+500}, nil, nil, 'O')
check(F.choose(room, f, {}), 'oxidant', "6 a bar beats 1 a unit")
room, f = colony({energy=E, O=T.MINERAL_KEEP+499}, nil, nil, 'O')
check(F.choose(room, f, {}), nil, "under a run beyond the keep")
market({O=1, oxidant=5.09})
room, f = colony({energy=E, O=T.MINERAL_KEEP+500}, nil, nil, 'O')
check(F.choose(room, f, {}), nil, "509 for 100 bars against 500 + 10 of energy")
market({O=1, oxidant=5.11})
check(F.choose(room, f, {}), 'oxidant', "511 against 510")

-- compressPays asks the market once a PRICE_TICKS, and keeps no verdict while no one buys.
local rmem={}
market({})
check(F.compressPays(rmem, 'O'), false, "no buyers")
check(rmem.compress, nil, "no verdict kept")
market({O=1, oxidant=6})
check(F.compressPays(rmem, 'O'), true, "buyers")
market({O=1, oxidant=1})
sc.Game.time=1000+F.PRICE_TICKS-1
check(F.compressPays(rmem, 'O') and lookups, 0, "kept until PRICE_TICKS")
sc.Game.time=1000+F.PRICE_TICKS
check(F.compressPays(rmem, 'O'), false, "asked again")
check(F.compressPays(rmem, 'H'), false, "another mineral is asked about")
`)
	if err != nil {
		t.Fatal(err)
	}
}

// The chain planner: which recipes a chain at a level may run; whether the colony can make a
// target from what it holds, bars made for one used again; whether it can operate the factory;
// the target by profit; the next step down the chain; waiting for the operator; and trade keeping
// the chain's pieces.
func TestFactoryChains(t *testing.T) {
	r := newTestLuaRuntime(t)
	loadStarterModules(t, r, "trade", "hub_load", "factory")
	err := doLuaString(r, "chains", factoryMocks+`
sc.Game.time=1000
for _, c in ipairs({ {'wire',1,true}, {'switch',1,true}, {'switch',2,false}, {'crystal',1,false},
    {'utrium_bar',1,true}, {'U',1,false}, {'energy',1,false}, {'silicon',1,false} }) do
  check(F.makes(c[1], c[2]), c[3], "makes "..c[1].." at "..c[2])
end

-- Two wire runs (200 silicon, 40 bars), 35 more bars and 95 oxidant: one bar run from 500 U
-- covers both, and the energy is 80 + 200 + 200 + 20 over the floor.
local FL=F.ENERGY_FLOOR
local function raw(over) return {energy=FL+over, silicon=200, U=500, O=500} end
local room, f = colony(raw(500))
check(F.feasible(room, f, 'switch'), true, "switch from raw")
room, f = colony(raw(499))
check(F.feasible(room, f, 'switch'), false, "an energy short")
local s=raw(500) s.silicon=199
room, f = colony(s)
check(F.feasible(room, f, 'switch'), false, "a silicon short")
s=raw(500) s.U=499 s.utrium_bar=0
room, f = colony(s)
check(F.feasible(room, f, 'switch'), false, "short of a bar run")
room, f = colony({energy=FL, wire=40, oxidant=95, utrium_bar=35}, nil, {energy=20})
check(F.feasible(room, f, 'switch'), true, "the factory's own energy counts")
room, f = colony({energy=FL+1000, switch=5, silicon=100})
check(F.feasible(room, f, 'switch'), false, "a run of it held already is not one it can make")

-- awaited: the mineral a deposit resource in stock lacks its bar for.
room, f = colony({energy=FL+1000, metal=100, Z=499})
check(F.awaited(room), 'Z', "metal without zynthium")
room, f = colony({energy=FL+1000, metal=100, Z=500})
check(F.awaited(room), nil, "zynthium for a run of bars")
room, f = colony({energy=FL+1000, metal=100, zynthium_bar=20})
check(F.awaited(room), nil, "bars in hand")
room, f = colony({energy=FL+1000, metal=99})
check(F.awaited(room), nil, "under a run of metal")

-- held: what the hub carries counts, so the choice stands while the last components are on their way.
room, f = colony({energy=FL+1000, silicon=100, utrium_bar=20})
market({wire=100})
check(F.choose(room, f, {}), 'wire', "all in store")
room, f = colony({energy=FL+1000, utrium_bar=20})
sc.Game.creeps={h={memory={role='hub'}, room={name=room.name}, store={silicon=100}}}
check(F.choose(room, f, {}), 'wire', "the silicon on the hub")
room, f = colony({energy=FL+1000, utrium_bar=20})
sc.Game.creeps.h.room.name='W9N9'
check(F.choose(room, f, {}), nil, "another room's hub")
sc.Game.creeps=nil

-- canOperate: an operator at home that knows OPERATE_FACTORY at the level, or the factory operated.
room, f = colony(raw(500))
sc.Memory={powerCreeps={op={room='W1N1'}}}
sc.Game.powerCreeps={}
check(F.canOperate(room, f, 1), false, "no operator")
sc.Game.powerCreeps={op={powers={[19]={level=1}}}}
check(F.canOperate(room, f, 1), true, "operator")
check(F.canOperate(room, f, 2), false, "at level 1 only")
sc.Memory.powerCreeps.op.room='W2N2'
check(F.canOperate(room, f, 1), false, "another room's")
sc.Game.powerCreeps={}
f.level, f.effects = 1, {{effect=19, level=1, ticksRemaining=1}}
check(F.canOperate(room, f, 1), true, "operated now")
f.level=2
check(F.canOperate(room, f, 1), false, "at another level")
f.level, f.effects = nil, nil

-- profit: a run's worth over its components', energy at Trade.ENERGY_VALUE whatever it sells for.
market({wire=10, utrium_bar=3, energy=1})
check(math.abs(F.profit('wire') - 138) < 1e-9, true, "wire's profit "..F.profit('wire'))

-- target: the most profit a run among what the colony can make.
sc.Memory.powerCreeps.op.room='W1N1'
sc.Game.powerCreeps={op={powers={[19]={level=1}}}}
market({switch=400, wire=10, oxidant=2, utrium_bar=3})
local rmem={}
check(F.target(room, f, rmem), 'switch', "1,304 a run against wire's 138")
check(rmem.chain.at, 1000, "planned now")
market({switch=10, wire=10, oxidant=2, utrium_bar=3})
check(F.target(room, f, rmem), 'switch', "kept until PRICE_TICKS")
sc.Game.time=1000+F.PRICE_TICKS
check(F.target(room, f, rmem), 'wire', "planned again: switch loses")
market({switch=400, wire=10, oxidant=2, utrium_bar=3})
sc.Game.powerCreeps={}
check(F.target(room, f, rmem), 'wire', "no operator")
sc.Game.powerCreeps={op={powers={[19]={level=1}}}}
check(F.target(room, f, rmem), 'switch', "an operator: planned again at once")
sc.Game.time=1000
room.storage.store.silicon=0
check(F.target(room, f, rmem), nil, "no longer feasible: planned again, nothing")
check(F.target(room, f, rmem), nil, "and again while it has nothing")
room, f = colony(raw(500))
sc.Game.market=nil
check(F.target(room, f, {}), 'switch', "no market: the higher level")
sc.Game.powerCreeps={}
check(F.target(room, f, {}), 'wire', "no operator: no levelled target")
sc.Game.powerCreeps={op={powers={[19]={level=1}}}}

-- choose walks down the chain to the first piece short, in name order.
local steps={ {'oxidant', 'oxidant', 95}, {'utrium_bar', 'utrium_bar', 75}, {'wire', 'wire', 40}, {'switch'} }
rmem={}
for _, st in ipairs(steps) do
  check(F.choose(room, f, rmem), st[1], "next step")
  if st[2] then room.storage.store[st[2]] = st[3] end
end

-- run waits for the operator before a levelled run.
f.store=store(50000, {wire=40, oxidant=95, utrium_bar=35, energy=20})
check(F.run(room, rmem), nil, "switch: waits for the operator")
check(f.made, nil, "nothing made")
f.effects={{effect=19, level=1, ticksRemaining=10}}
check(F.run(room, rmem), sc.OK, "operated")
check(f.made, 'switch', "made")

-- sellable: the chain's pieces are kept, all of them.
check(F.sellable({}), F.PRODUCTS, "no plan: the products")
check(F.PRODUCTS.switch, 0, "levelled products are sold")
local sell=F.sellable({chain={target='switch'}})
check(sell.wire, nil, "wire held")
check(sell.utrium_bar, nil, "the utrium bar held")
check(sell.oxidant, nil, "oxidant held")
check(sell.switch, 0, "switch sold")
check(sell.cell, 0, "other products sold")
check(sell.lemergium_bar, F.BAR_KEEP, "other bars beyond the keep")
check(F.PRODUCTS.wire, 0, "PRODUCTS untouched")
sell=F.sellable({chain={target='transistor'}})
check(sell.switch, nil, "transistor: switch held")
check(sell.wire, nil, "and the switch's wire")
`)
	if err != nil {
		t.Fatal(err)
	}
}

// Factory.run makes the product it chose once the factory holds its components and is cool;
// Factory.hubJob takes out what the product does not take and stocks what it does.
func TestFactoryRunAndHubJob(t *testing.T) {
	r := newTestLuaRuntime(t)
	loadStarterModules(t, r, "trade", "hub_load", "factory")
	err := doLuaString(r, "run", factoryMocks+`
sc.Game.time=1000
market({})
local E=F.ENERGY_FLOOR+1000
local room, f = colony({energy=E, silicon=100, utrium_bar=20})
local rmem={}
check(F.run(room, rmem), nil, "components not in the factory")
check(rmem.factory, 'wire', "chosen")
room, f = colony({energy=E}, nil, {silicon=100, utrium_bar=20, energy=40})
check(F.run(room, rmem), sc.OK, "stocked")
check(f.made, 'wire', "made wire")
f.made=nil; f.cooldown=3
check(F.run(room, rmem), nil, "cooling down")
check(f.made, nil, "nothing made")
room._factories={}
check(F.run(room, rmem), nil, "no factory")
check(rmem.factory, nil, "no product")

-- hubJob: out first, to the terminal, else the storage when it is full.
room, f = colony({energy=E+1000, U=1000}, {silicon=300}, {wire=40, silicon=100})
rmem={factory='wire'}
local job=F.hubJob(room, rmem, 50)
check(job.from==f and job.to==room.terminal and job.res, 'wire', "wire out to the terminal")
check(job.amount, 40, "all of it")
room.terminal.store=store(10, {silicon=10})
job=F.hubJob(room, rmem, 50)
check(job.to==room.storage, true, "terminal full: to the storage")
f.store.wire=nil
room.terminal.store=store(300000, {silicon=300, energy=500})
job=F.hubJob(room, rmem, 1000)
check(job.res..job.amount, 'energy200', "energy first: BATCH runs' worth")
check(job.from==room.storage, true, "energy from the storage, holding more")
room.terminal.store.energy=E+1000
room.storage.store.energy=E+999
job=F.hubJob(room, rmem, 1000)
check(job.from==room.terminal, true, "from the terminal, holding more")
room.storage.store.energy=0
job=F.hubJob(room, rmem, 1000)
check(job.amount, 200, "the terminal's above the floor")
room.terminal.store.energy=F.ENERGY_FLOOR+150
job=F.hubJob(room, rmem, 1000)
check(job.amount, 150, "no more than takes the two under the floor")
room.terminal.my=false
room.storage.store.energy=E+1000
room.terminal.store.energy=E+5000
job=F.hubJob(room, rmem, 1000)
check(job.from==room.storage and job.amount, 200, "not from another's terminal")
room.terminal.my=true
room.terminal.store.energy=500
room.storage.store.energy=E+1000
f.store.energy=40
f.store.silicon=50
job=F.hubJob(room, rmem, 1000)
check(job.res..job.amount, 'silicon300', "silicon from the terminal, BATCH runs less what it has, at most what is there")
f.store.silicon=100
room.terminal.store=store(300000, {utrium_bar=50})
room.storage.store.utrium_bar=500
job=F.hubJob(room, rmem, 1000)
check(job.res..job.amount, 'utrium_bar50', "the terminal first")
job=F.hubJob(room, rmem, 30)
check(job.amount, 30, "a load at a time")
room.terminal.store.utrium_bar=0
job=F.hubJob(room, rmem, 1000)
check(job.res..job.amount, 'utrium_bar100', "then the storage")
f.store.utrium_bar=20
check(F.hubJob(room, rmem, 1000), nil, "stocked for a run")
f.store.energy=0
room.storage.store.energy=F.ENERGY_FLOOR-5000
room.terminal.store.energy=5000
check(F.hubJob(room, rmem, 1000), nil, "no energy above the floor between them")
rmem.factory=nil
job=F.hubJob(room, rmem, 1000)
check(job ~= nil and job.from==f, true, "nothing chosen: empty the factory")
`)
	if err != nil {
		t.Fatal(err)
	}
}

// Trade.run holds the own mineral back while the factory compresses it, and sells the
// products in opts.sell beyond what it keeps of each.
func TestTradeSellsProducts(t *testing.T) {
	r := newTestLuaRuntime(t)
	loadStarterModules(t, r, "trade")
	err := doLuaString(r, "products", tradeMocks+`
local T=require('trade')
local deals, asked = {}, {}
sc.Game.market={credits=0,
  getAllOrders=function(f)
    asked[#asked+1]=f.resourceType
    local price = f.resourceType == 'phlegm' and 600 or 5
    return {{id='buy'..f.resourceType,type='buy',resourceType=f.resourceType,price=price,amount=50000,roomName='NEAR'}}
  end,
  deal=function(id,amount) deals[#deals+1]=id..amount; return sc.OK end}
local base={energy=T.ENERGY_FLOOR+5000,O=T.MINERAL_KEEP+2000,wire=150,utrium_bar=300}
for _,m in ipairs({'H','U','L','K','Z','X'}) do base[m]=T.BASE_STOCK end
local room={name='W1N1',terminal={my=true,cooldown=0,store=store(300000,base)},storage={store=store(1000000,{})}}
function room:find() return {{mineralType='O'}} end
local sell={wire=0, utrium_bar=200}
T.run(room, {holdOwn=true, sell=sell})
assert(deals[1]=='buyutrium_bar100', 'held: the first product in order beyond its keep, got '..tostring(deals[1]))
room.terminal.store.utrium_bar=299
T.run(room, {holdOwn=true, sell=sell})
assert(deals[2]=='buywire150', 'bars under DEAL_MIN beyond the keep stay: '..tostring(deals[2]))
room.terminal.store.wire=99
assert(T.run(room, {holdOwn=true, sell=sell})==nil, 'nothing worth a deal')
T.run(room, {sell=sell})
assert(deals[3]=='buyO2000', 'not held: the mineral first')

-- A levelled commodity sells in lots worth DEAL_CREDITS; others wait for DEAL_MIN units.
sc.COMMODITIES={phlegm={level=1,amount=2,components={}}, wire={amount=20,components={}}}
sell.phlegm=0
room.terminal.store.phlegm=1
asked={}
assert(T.run(room, {holdOwn=true, sell=sell})==nil, 'one phlegm pays 600')
assert(table.concat(asked, ',')=='phlegm', 'the market asked about phlegm alone, not 99 wire: '..table.concat(asked, ','))
room.terminal.store.phlegm=2
T.run(room, {holdOwn=true, sell=sell})
assert(deals[4]=='buyphlegm2', 'two pay 1,200: '..tostring(deals[4]))
`)
	if err != nil {
		t.Fatal(err)
	}
}
