package bots

import (
	"testing"

	rt "github.com/internetisalie/golua/runtime"

	"go-screeps/internal/engine"
	botlua "go-screeps/internal/lua"
)

// StarterBot follows the Screeps bucket idiom: with a drained bucket it
// sheds background room planning, and picks it up again once CPU is banked.
func TestStarterDefersPlanningOnLowBucket(t *testing.T) {
	w := engine.NewWorld()
	w.GenerateRoom("W5N5", 5)
	runner := botlua.NewLocalRunner(w, "W5N5")
	defer runner.Close()
	if err := runner.AddEmbeddedBot("Starter", "W5N5", StarterFS, "starter"); err != nil {
		t.Fatal(err)
	}
	vm := runner.Bots()[0]

	planned := func() bool {
		rooms, _ := vm.ExportMemory()["rooms"].(map[string]any)
		room, _ := rooms["W5N5"].(map[string]any)
		return room["plan"] != nil || room["layoutDraft"] != nil
	}
	step := func(bucket float64) {
		t.Helper()
		vm.Bucket = bucket
		runner.StepTick()
		if vm.LastError != "" {
			t.Fatalf("Lua error: %s", vm.LastError)
		}
	}

	for range 30 {
		step(10)
	}
	if avg, _ := vm.ExportMemory()["cpuAvg"].(float64); avg <= 0 {
		t.Fatalf("Memory.cpuAvg = %v; the loop must record its CPU for the growth gate", vm.ExportMemory()["cpuAvg"])
	}
	if planned() {
		t.Fatal("room planning ran with the bucket at 100")
	}
	for range 30 {
		step(botlua.DefaultCPUConfig().BucketMax)
		if planned() {
			return
		}
	}
	t.Fatal("room planning did not resume with a full bucket")
}

// A colony takes on a new room (its first remote, or a GCL expansion) only
// when the bot's average CPU leaves room for one more worked room. Rooms it
// already works are kept whatever the CPU.
func TestStarterGrowsOnlyWithCPUHeadroom(t *testing.T) {
	r := newTestLuaRuntime(t)
	seedMockScreepsModule(t, r)
	preload := preloadTable(t, r)
	for _, name := range []string{"colony", "cpu_budget", "planner", "lab_stamp", "defense", "room_scan", "structures", "process", "energy_plan", "source_seats", "roles", "agent", "haulers", "claims", "plans", "goals", "strategic", "remote_rooms", "haul_plan", "build_plan", "builders", "builder_orders", "hub_load", "labs", "hub", "trade"} {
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
	err := doLuaString(r, "cpu-growth", `
local sc=require('screeps'); local Colony=require('colony'); local B=require('cpu_budget')
local home={name='W5N5',controller={my=true,level=4}, find=function() return {} end}
sc.Memory={rooms={},roomIntel={W4N5={sources=2},W6N5={sources=1}}}
sc.Game={time=1,gcl={level=3},rooms={W5N5=home},cpu={limit=2,bucket=900},
  map={describeExits=function() return {['3']='W4N5',['7']='W6N5'} end}}
local function colony() local c=Colony.new(home); return c end
-- Choose the room for the goal name and order it, as a review of the plan does.
local S=require('strategic')
local function set(name,room) S.set('W5N5',name,room); return room end
local function remote() return set('remote',colony():chooseRemoteRoom(1,false)) end
local function expand() return set('expand',colony():chooseExpandRoom(nil,false)) end

-- The average: seeded by the first sample, then an exponential average.
local m={}; B.record(m,1); assert(m.cpuAvg==1); B.record(m,2); assert(math.abs(m.cpuAvg-1.01)<1e-9,'average '..m.cpuAvg)

-- One worked room at 1.0 CPU: two rooms project to 2.0, over 90% of 2.
sc.Memory.cpuAvg=1.0
assert(B.roomsWorked(sc.Game)==1)
assert(not B.canGrow(sc.Game,sc.Memory),'projected 2.0 must not fit under 1.8')
assert(remote()==nil,'no first remote without headroom')
assert(expand()==nil,'no new claim without headroom')

-- At 0.8 CPU, 1.6 fits: the colony takes its first remote.
sc.Memory.cpuAvg=0.8
assert(remote()=='W4N5','first remote with headroom')
-- In the same tick the average does not show the new room yet: 0.8 over one room projects 2.4.
assert(not B.canGrow(sc.Game,sc.Memory),'no second room in one tick')
-- The remote is now worked: 0.8 over two rooms projects 1.2, still fits.
sc.Game.time=sc.Game.time+1
assert(B.roomsWorked(sc.Game)==2)
assert(expand()=='W4N5','claim with headroom')

-- Over budget again: the remote and the chosen claim target are kept.
sc.Memory.cpuAvg=1.9
assert(remote()=='W4N5','an established remote is kept')
assert(expand()=='W4N5','a chosen claim target is kept')
-- Losing the remote to a hostile does not end the colony's claim to one.
sc.Memory.roomIntel.W4N5.hostiles=1
assert(remote()=='W6N5','an established colony may move its remote')

-- A neighbour we own without a spawn is the target when there is no room to claim, unless hostiles
-- are there or another colony is building there; with its spawn up the goal is done.
do
  local gcl, intel, spawns, raiders = sc.Game.gcl.level, sc.Memory.roomIntel.W6N5.hostiles, {}, {}
  sc.Game.gcl.level=2
  sc.Game.rooms.W4N5={name='W4N5',controller={my=true,level=1},find=function(_,what) return what==sc.FIND.MY_SPAWNS and spawns or raiders end}
  S.set('W5N5','expand',nil)
  raiders={{}}
  assert(expand()==nil,'not while hostiles are there')
  raiders={}
  local avg=sc.Memory.cpuAvg
  sc.Memory.cpuAvg=0.1; sc.Game.gcl.level=9; sc.Memory.roomIntel.W6N5={sources=2}
  assert(expand()=='W6N5','a room to claim comes first')
  sc.Memory.roomIntel.W6N5={sources=1}
  assert(expand()=='W4N5','with none to claim')
  S.set('W5N5','expand',nil)
  sc.Memory.cpuAvg=avg; sc.Game.gcl.level=2
  assert(expand()=='W4N5','a claimed room without a spawn is taken up again')
  S.set('W5N5','expand',nil); S.set('W3N5','expand','W4N5')
  assert(expand()==nil,'another colony builds there')
  S.set('W3N5','expand',nil)
  assert(expand()=='W4N5')
  spawns={{}}
  assert(expand()==nil,'its spawn stands')
  sc.Game.rooms.W4N5=nil; sc.Game.gcl.level=gcl; sc.Memory.roomIntel.W6N5.hostiles=intel
end

-- A drained bucket closes growth whatever the average.
sc.Memory.cpuAvg=0.1; sc.Game.cpu.bucket=100
assert(not B.canGrow(sc.Game,sc.Memory),'no growth below the bucket floor')
`)
	if err != nil {
		t.Fatal(err)
	}
}

// Bots log a decision when it changes, not every tick, and an attack that
// comes and goes within the quiet period reads as one attack.
func TestHiveNoticesReportChangesOnce(t *testing.T) {
	r := newTestLuaRuntime(t)
	seedMockScreepsModule(t, r)
	preloadTable(t, r)
	err := doLuaString(r, "hive-notices", `
local sc=require('screeps'); local H=require('hive')
local lines={}; print=function(s) lines[#lines+1]=s end
local mem={}
sc.Game={time=1}

H.notice(mem,'k',nil,'nothing yet'); assert(#lines==0,'a first nil value is not news')
H.notice(mem,'k','a','now a'); H.notice(mem,'k','a','now a')
assert(#lines==1 and lines[1]=='now a','one line per change: '..table.concat(lines,'|'))
H.notice(mem,'k',nil,'cleared'); assert(lines[2]=='cleared')

-- An attack, a lull shorter than the quiet period, the attack again: one
-- WARN, no "over".
H.noticeThreat(mem,'W1N1',true,2,70)
sc.Game.time=50; H.noticeThreat(mem,'W1N1',false,0,0)
sc.Game.time=60; H.noticeThreat(mem,'W1N1',true,3,72)
sc.Game.time=159; H.noticeThreat(mem,'W1N1',false,0,0)
assert(#lines==3 and lines[3]:find('^WARN: W1N1 under attack'),'one attack: '..table.concat(lines,'|'))
-- Quiet for the whole period: over, once.
sc.Game.time=160; H.noticeThreat(mem,'W1N1',false,0,0)
sc.Game.time=161; H.noticeThreat(mem,'W1N1',false,0,0)
assert(#lines==4 and lines[4]=='W1N1: attack over','over once: '..table.concat(lines,'|'))
-- No attack at all is never reported.
H.noticeThreat(mem,'W2N2',false,0,0); assert(#lines==4)
`)
	if err != nil {
		t.Fatal(err)
	}
}

// A creep that walks back into the same jam each time its detour ends, as behind a
// hub parked in the one corridor to its target, avoids creeps twice as long each
// time; one stuck long after its last detour starts again at the shortest.
func TestHiveMoveToLengthensRepeatedDetours(t *testing.T) {
	r := newTestLuaRuntime(t)
	seedMockScreepsModule(t, r)
	preloadTable(t, r)
	err := doLuaString(r, "hive-detours", `
local sc=require('screeps'); local H=require('hive')
sc.Game={time=0}
local x=10
-- A way round creeps leads all the way.
local function at() return {x=x,y=10,roomName='W1N1',findPathTo=function(_,tx,ty) return {{x=tx,y=ty}} end} end
local creep={memory={},fatigue=0,pos=at()}
-- Blocked while planning through creeps; a step along the detour while planning round them.
function creep:moveTo(_,opts)
  if not opts.ignoreCreeps then x=x+1; self.pos=at() end
  return sc.OK
end
local goal={pos={x=40,y=10,roomName='W1N1'}}
local spans={}
local function run(ticks)
  for _=1,ticks do
    sc.Game.time=sc.Game.time+1
    local before=creep.memory.stuck and creep.memory.stuck.avoid
    H.moveTo(creep,goal)
    local s=creep.memory.stuck
    if s.avoid and s.avoid~=before then spans[#spans+1]=s.avoid-sc.Game.time end
  end
end
run(200)
local want={5,10,20,40,80,80}
for i,w in ipairs(want) do
  assert(spans[i]==w,'detour '..i..': '..tostring(spans[i])..', want '..w..' ('..table.concat(spans,',')..')')
end
-- Free of jams for a while, the next one starts at the shortest detour.
local moveTo=creep.moveTo
function creep:moveTo(_,opts) x=x+1; self.pos=at(); return sc.OK end
run(100)
creep.moveTo=moveTo; spans={}
run(10)
assert(spans[1]==5,'a fresh jam: '..tostring(spans[1]))
`)
	if err != nil {
		t.Fatal(err)
	}
}
