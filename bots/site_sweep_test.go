package bots

import (
	"testing"

	rt "github.com/internetisalie/golua/runtime"

	"go-screeps/internal/engine"
	botlua "go-screeps/internal/lua"
)

// TestSiteSweepRemovesStalledSites: a site whose progress has not moved for STALE_TICKS is
// removed; one that moved, or is younger, stays; records of gone sites are dropped.
func TestSiteSweepRemovesStalledSites(t *testing.T) {
	r := newTestLuaRuntime(t)
	seedMockScreepsModule(t, r)
	preload := preloadTable(t, r)
	data, err := botFile(StarterFS, "starter", "site_sweep.lua")
	if err != nil {
		t.Fatal(err)
	}
	fn, err := r.CompileAndLoadLuaChunk("site_sweep", data, rt.TableValue(r.GlobalEnv()))
	if err != nil {
		t.Fatal(err)
	}
	preload.Set(rt.StringValue("site_sweep"), rt.FunctionValue(fn))
	err = doLuaString(r, "sweep", `
local sc=require('screeps'); local sweep=require('site_sweep')
local removed={}
local function site(id, progress)
    local s={id=id, progress=progress}
    function s:remove() removed[self.id]=true; return sc.OK end
    return s
end
local stalled, building, gone = site('a',10), site('b',0), site('c',0)
local game={time=1000, constructionSites={a=stalled, b=building, c=gone}}
local memory={}
local function check(ok, msg) if not ok then error(msg, 2) end end
check(sweep.run(memory, game)==0, "first sweep removes nothing")
game.time=1050
game.constructionSites.c=nil
check(sweep.run(memory, game)==0 and memory.siteSweep.sites.c, "not due: no sweep")
game.time=3000; building.progress=5
check(sweep.run(memory, game)==0, "nothing stale yet")
check(memory.siteSweep.sites.c==nil, "gone site's record pruned")
game.time=5999
check(sweep.run(memory, game)==0, "one tick short of stale")
game.time=6100
check(sweep.run(memory, game)==1, "stalled site removed")
check(removed.a and not removed.b, "only the stalled site")
check(memory.siteSweep.sites.a==nil and memory.siteSweep.sites.b, "removed site's record dropped")
`)
	if err != nil {
		t.Fatal(err)
	}
}

// TestSiteSweepInEngine runs the starter in the engine: the sweep records the bot's site,
// and once its record says it stalled long ago, removes it for real.
func TestSiteSweepInEngine(t *testing.T) {
	w := engine.NewWorld()
	w.GenerateRoom("W5N5", 5)
	runner := botlua.NewLocalRunner(w, "W5N5")
	defer runner.Close()
	if err := runner.AddEmbeddedBot("Starter", "W5N5", StarterFS, "starter"); err != nil {
		t.Fatal(err)
	}
	vm := runner.Bots()[0]
	vm.Bucket = 10000 // the sweep runs only with CPU banked
	step := func() {
		t.Helper()
		runner.StepTick()
		if vm.LastError != "" {
			t.Fatalf("Lua error: %s", vm.LastError)
		}
	}
	step()
	var site string
	for x := 3; x < 47 && site == ""; x++ {
		for y := 3; y < 47 && site == ""; y++ {
			if id, code := w.CreateConstructionSite(vm.UserID, "W5N5", x, y, engine.StructureRoad); code == engine.OK {
				site = id
			}
		}
	}
	if site == "" {
		t.Fatal("no tile took a road site")
	}
	recorded := func() map[string]any {
		st, _ := vm.ExportMemory()["siteSweep"].(map[string]any)
		sites, _ := st["sites"].(map[string]any)
		rec, _ := sites[site].(map[string]any)
		return rec
	}
	for range 200 {
		step()
		if recorded() != nil {
			break
		}
	}
	if recorded() == nil {
		t.Fatalf("the sweep did not record site %s in 200 ticks", site)
	}
	mem := vm.ExportMemory()
	st := mem["siteSweep"].(map[string]any)
	st["next"] = 0.0
	st["sites"].(map[string]any)[site].(map[string]any)["t"] = -10000.0
	vm.ImportMemory(mem)
	step()
	if e := w.Rooms["W5N5"].Entities[site]; e != nil {
		t.Fatalf("site %s (progress %d) still stands after a sweep that found it stale", site, e.Progress)
	}
}
