package bots

import (
	rt "github.com/arnodel/golua/runtime"
	"testing"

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
		step(100)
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
	for _, name := range []string{"colony", "cpu_budget", "planner", "defense", "room_scan", "structures", "process", "energy_plan", "roles", "builder_orders"} {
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
	err := doLuaString(r, "cpu-growth", `
local sc=require('screeps'); local Colony=require('colony'); local B=require('cpu_budget')
local home={name='W5N5',controller={my=true,level=4}}
sc.Memory={rooms={},roomIntel={W4N5={sources=2},W6N5={sources=1}}}
sc.Game={time=1,gcl={level=3},rooms={W5N5=home},cpu={limit=2,bucket=9000},
  map={describeExits=function() return {['3']='W4N5',['7']='W6N5'} end}}
local function colony() local c=Colony.new(home); return c end

-- The average: seeded by the first sample, then an exponential average.
local m={}; B.record(m,1); assert(m.cpuAvg==1); B.record(m,2); assert(math.abs(m.cpuAvg-1.01)<1e-9,'average '..m.cpuAvg)

-- One worked room at 1.0 CPU: two rooms project to 2.0, over 90% of 2.
sc.Memory.cpuAvg=1.0
assert(B.roomsWorked(sc.Game,sc.Memory)==1)
assert(not B.canGrow(sc.Game,sc.Memory),'projected 2.0 must not fit under 1.8')
assert(colony():updateRemoteRoom()==nil,'no first remote without headroom')
assert(colony():updateExpandRoom()==nil,'no new claim without headroom')

-- At 0.8 CPU, 1.6 fits: the colony takes its first remote.
sc.Memory.cpuAvg=0.8
assert(colony():updateRemoteRoom()=='W4N5','first remote with headroom')
-- The remote is now worked: 0.8 over two rooms projects 1.2, still fits.
assert(B.roomsWorked(sc.Game,sc.Memory)==2)
assert(colony():updateExpandRoom()=='W4N5','claim with headroom')

-- Over budget again: the remote and the chosen claim target are kept.
sc.Memory.cpuAvg=1.9
assert(colony():updateRemoteRoom()=='W4N5','an established remote is kept')
assert(colony():updateExpandRoom()=='W4N5','a chosen claim target is kept')
-- Losing the remote to a hostile does not end the colony's claim to one.
sc.Memory.roomIntel.W4N5.hostiles=1
assert(colony():updateRemoteRoom()=='W6N5','an established colony may move its remote')

-- A drained bucket closes growth whatever the average.
sc.Memory.cpuAvg=0.1; sc.Game.cpu.bucket=1000
assert(not B.canGrow(sc.Game,sc.Memory),'no growth below the bucket floor')
`)
	if err != nil {
		t.Fatal(err)
	}
}
