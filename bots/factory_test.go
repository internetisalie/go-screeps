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
}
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
	loadStarterModules(t, r, "trade", "factory")
	err := doLuaString(r, "choose", factoryMocks+`
sc.Game.time=1000
market({})
local E=F.ENERGY_FLOOR
local room, f = colony({energy=E, silicon=100, utrium_bar=20})
check(F.choose(room, f, {}), 'wire', "silicon and bars: wire")
room, f = colony({energy=E-1, silicon=100, utrium_bar=20})
check(F.choose(room, f, {}), nil, "under the energy floor")
room, f = colony({energy=E-1, silicon=100, utrium_bar=20}, {energy=1})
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

// Factory.run makes the product it chose once the factory holds its components and is cool;
// Factory.hubJob takes out what the product does not take and stocks what it does.
func TestFactoryRunAndHubJob(t *testing.T) {
	r := newTestLuaRuntime(t)
	loadStarterModules(t, r, "trade", "factory")
	err := doLuaString(r, "run", factoryMocks+`
sc.Game.time=1000
market({})
local E=F.ENERGY_FLOOR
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
room.terminal.store.energy=E+150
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
room.storage.store.energy=E-5000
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
local deals={}
sc.Game.market={credits=0,
  getAllOrders=function(f) return {{id='buy'..f.resourceType,type='buy',resourceType=f.resourceType,price=5,amount=50000,roomName='NEAR'}} end,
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
`)
	if err != nil {
		t.Fatal(err)
	}
}
