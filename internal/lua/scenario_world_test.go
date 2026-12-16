package lua

import (
	"strings"
	"testing"

	"go-screeps/bots"
	"go-screeps/internal/engine"
)

// buildWorldScene builds a scene whose body is body, on the starter, and returns its runner.
func buildWorldScene(t *testing.T, body string) *LocalRunner {
	t.Helper()
	runner := NewLocalRunner(engine.NewWorld(), "")
	t.Cleanup(runner.Close)
	codes := map[string]ScenarioBot{"starter": {FS: bots.StarterFS, Subdir: "starter"}}
	src := "local sim = require(\"sim\")\nfunction scene_x()\n" + body + "\nend\n"
	if _, err := BuildScene(runner, "x.lua", []byte(src), "scene_x", codes, nil); err != nil {
		t.Fatal(err)
	}
	return runner
}

func buildWorldSceneErr(body string) error {
	runner := NewLocalRunner(engine.NewWorld(), "")
	defer runner.Close()
	codes := map[string]ScenarioBot{"starter": {FS: bots.StarterFS, Subdir: "starter"}}
	src := "local sim = require(\"sim\")\nfunction scene_x()\n" + body + "\nend\n"
	_, err := BuildScene(runner, "x.lua", []byte(src), "scene_x", codes, nil)
	return err
}

func countType(r *engine.Room, typ string) int {
	n := 0
	for _, e := range r.Entities {
		if e.Type == typ {
			n++
		}
	}
	return n
}

func countParts(e *engine.Entity, part string) int {
	n := 0
	for _, bp := range e.Body {
		if bp.Type == part {
			n++
		}
	}
	return n
}

func firstEntity(r *engine.Room, typ string) *engine.Entity {
	for _, e := range r.Entities {
		if e.Type == typ {
			return e
		}
	}
	return nil
}

// sim.world generates the sector around its room, highways included, and sim.develop builds the
// bot's room out to the RCL asked for with its storage stocked and a hub beside the storage.
func TestSimWorldAndDevelop(t *testing.T) {
	runner := buildWorldScene(t, `
    sim.world { room = "W9N7", seed = 7 }
    sim.bot("Starter", "starter", "W9N7")
    sim.develop { rcl = 6, energy = 1234, mineral = 567 }
    sim.stock("W9N7", { K = 89 })
    sim.mineral { room = "W9N7", amount = 0 }`)
	w := runner.World()
	w.RLock()
	defer w.RUnlock()
	if len(w.Rooms) != 121 || w.Rooms["W10N7"] == nil {
		t.Fatalf("sim.world made %d rooms, want the 11x11 sector with its highways", len(w.Rooms))
	}
	r := w.Rooms["W9N7"]
	if ctl := r.FindController(); ctl == nil || ctl.Level != 6 {
		t.Fatalf("controller %+v, want RCL 6", ctl)
	}
	if n := countType(r, engine.StructureLab); n != 3 {
		t.Errorf("%d labs, want RCL 6's 3", n)
	}
	st := firstEntity(r, engine.StructureStorage)
	if st == nil {
		t.Fatal("no storage")
	}
	mineral := firstEntity(r, engine.TypeMineral)
	if st.Store[engine.ResourceEnergy] < 1234 || st.Store[mineral.MineralType] != 567 || st.Store["K"] != 89 {
		t.Errorf("storage %v, want 1234 energy, 567 %s and 89 K", st.Store, mineral.MineralType)
	}
	if mineral.MineralAmount != 0 {
		t.Errorf("mineral holds %d, want sim.mineral's 0", mineral.MineralAmount)
	}
	checkHub(t, runner, r, st)
}

// checkHub checks the developed room r has its hub beside its storage st, with the hub's memory.
func checkHub(t *testing.T, runner *LocalRunner, r *engine.Room, st *engine.Entity) {
	t.Helper()
	var hub *engine.Entity
	for _, e := range r.Entities {
		if e.Type == engine.TypeCreep && strings.HasPrefix(e.Name, "hub_") {
			hub = e
		}
	}
	if hub == nil {
		t.Fatal("no hub creep")
	}
	carry := countParts(hub, engine.PartCarry)
	if dx, dy := hub.X-st.X, hub.Y-st.Y; max(dx, dy, -dx, -dy) > 1 || len(hub.Body) != 24 || carry != 16 {
		t.Errorf("hub at (%d, %d) with %d parts, %d CARRY, want beside the storage at (%d, %d) with 16 CARRY and 8 MOVE",
			hub.X, hub.Y, len(hub.Body), carry, st.X, st.Y)
	}
	mem, err := runner.MemoryJSON("Starter", MemoryPath{{Name: "creeps"}, {Name: hub.Name}})
	if err != nil || !strings.Contains(mem, `"role": "hub"`) || !strings.Contains(mem, `"room": "W9N7"`) {
		t.Errorf("hub memory %s (%v), want role hub in W9N7", mem, err)
	}
}

func TestSimDevelopWithoutHub(t *testing.T) {
	w := buildWorldScene(t, `
    sim.world { room = "W9N7" }
    sim.bot("Starter", "starter", "W9N7")
    sim.develop { rcl = 5, hub = false }`).World()
	w.RLock()
	defer w.RUnlock()
	for _, e := range w.Rooms["W9N7"].Entities {
		if e.Type == engine.TypeCreep && strings.HasPrefix(e.Name, "hub_") {
			t.Fatal("hub=false placed a hub")
		}
	}
}

// sim.raid brings invaders in on the edge nearest its tile, and sim.deposit with no tile puts the
// deposit on an open tile.
func TestSimRaidAndDeposit(t *testing.T) {
	w := buildWorldScene(t, `
    sim.world { room = "W9N7" }
    sim.bot("Starter", "starter", "W9N7")
    assert(sim.raid { room = "W9N7", x = 25, y = 0, kinds = { "smallMelee", "smallHealer" } } == 2)
    local id, x, y = sim.deposit { room = "W10N7" }
    assert(id and x and y)`).World()
	w.RLock()
	defer w.RUnlock()
	n := 0
	for _, e := range w.Rooms["W9N7"].Entities {
		if e.Type == engine.TypeCreep && e.User == engine.InvaderUserID {
			n++
			if e.Y > 2 {
				t.Errorf("invader at (%d, %d), want on the north edge", e.X, e.Y)
			}
		}
	}
	if n != 2 {
		t.Errorf("%d invaders, want 2", n)
	}
	d := firstEntity(w.Rooms["W10N7"], engine.TypeDeposit)
	if d == nil || w.Rooms["W10N7"].Terrain[d.Y*engine.RoomSize+d.X]&engine.TerrainMaskWall != 0 {
		t.Errorf("deposit %+v, want one on an open tile", d)
	}
}

// sim.powerBank places a bank holding 1,000 power with full hits unless told otherwise.
func TestSimPowerBank(t *testing.T) {
	w := buildWorldScene(t, `
    sim.world { room = "W9N7" }
    sim.bot("Starter", "starter", "W9N7")
    assert(sim.powerBank { room = "W10N7", x = 20, y = 20 })
    assert(sim.powerBank { room = "W10N7", x = 30, y = 30, power = 4000, hits = 600 })`).World()
	w.RLock()
	defer w.RUnlock()
	got := map[[2]int]*engine.Entity{}
	for _, e := range w.Rooms["W10N7"].Entities {
		if e.Type == engine.StructurePowerBank {
			got[[2]int{e.X, e.Y}] = e
		}
	}
	a, b := got[[2]int{20, 20}], got[[2]int{30, 30}]
	if a == nil || a.Store[engine.ResourcePower] != 1000 || a.Hits != engine.PowerBankHits {
		t.Errorf("default bank %+v", a)
	}
	if b == nil || b.Store[engine.ResourcePower] != 4000 || b.Hits != 600 {
		t.Errorf("bank with power and hits %+v", b)
	}
}

func TestSimWorldMisuse(t *testing.T) {
	for _, c := range []struct{ name, body, want string }{
		{"world after a room", `sim.room("W1N1", {}) sim.world { room = "W9N7" }`, "before any other room"},
		{"develop with no bot", `sim.world { room = "W9N7" } sim.develop {}`, "bot"},
		{"mineral of no room", `sim.world { room = "W9N7" } sim.mineral { room = "W99N99", amount = 0 }`, "no room"},
	} {
		if err := buildWorldSceneErr(c.body); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %v, want one saying %q", c.name, err, c.want)
		}
	}
}
