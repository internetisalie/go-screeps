package lua

import (
	"encoding/json"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"go-screeps/bots"
	"go-screeps/internal/engine"
)

func keeperScript(t *testing.T) *NPCScript {
	t.Helper()
	sub, err := fs.Sub(bots.NPCFS, "npc/keeper")
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewNPCScript(engine.KeeperUserID, sub)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

// keeperArena is a generated keeper room with players' creeps of different bodies a few
// steps from each source; wave numbers them apart.
func keeperArena(t *testing.T, w *engine.World, room *engine.Room, wave string) {
	t.Helper()
	bodies := [][]string{
		{engine.PartMove},
		{engine.PartTough, engine.PartMove, engine.PartMove},
		{engine.PartAttack, engine.PartMove},
	}
	n := 0
	for _, e := range sortedEntities(room) {
		if e.Type != engine.TypeSource && e.Type != engine.TypeMineral {
			continue
		}
		placed := 0
		for dy := -3; dy <= 3 && placed < 3; dy++ {
			for dx := -3; dx <= 3 && placed < 3; dx++ {
				x, y := e.X+dx, e.Y+dy
				if max(abs(dx), abs(dy)) < 2 || !engine.InBounds(x, y) || room.TerrainAt(x, y) == engine.TerrainMaskWall || occupied(room, x, y) {
					continue
				}
				if _, err := w.PlaceCreep("Bob", room.Name, wave+string(rune('a'+n)), x, y, bodies[n%len(bodies)]); err != nil {
					t.Fatal(err)
				}
				n++
				placed++
			}
		}
	}
}

func occupied(room *engine.Room, x, y int) bool {
	for _, e := range room.Entities {
		if e.X == x && e.Y == y && e.Type != engine.StructureRoad {
			return true
		}
	}
	return false
}

func sortedEntities(room *engine.Room) []*engine.Entity {
	out := make([]*engine.Entity, 0, len(room.Entities))
	for _, e := range room.Entities {
		out = append(out, e)
	}
	for i := range out {
		for j := i + 1; j < len(out); j++ {
			if out[j].ID < out[i].ID {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

// runKeeperRoom plays a keeper room for 900 ticks: keepers come out, walk to their sources
// and fight two waves of players' creeps, and a hurt keeper is replaced.
func runKeeperRoom(t *testing.T, script *NPCScript) (string, *engine.Room) {
	t.Helper()
	w := engine.NewWorld()
	room := w.GenerateRoom("W5N4", 3)
	if script != nil {
		w.SetNPCController(engine.KeeperUserID, script)
	}
	keeperArena(t, w, room, "A")
	for i := range 900 {
		switch i {
		case 400:
			keeperArena(t, w, room, "B")
		case 450:
			for _, e := range sortedEntities(room) {
				if e.Type == engine.TypeCreep && e.User == engine.KeeperUserID {
					e.Hits -= 100
					break
				}
			}
		}
		w.Step()
	}
	st, err := json.Marshal(w.ExportState())
	if err != nil {
		t.Fatal(err)
	}
	return string(st), room
}

// The Lua keeper plays a keeper room exactly as the Go one does.
func TestNPCScriptKeeperMatchesGo(t *testing.T) {
	want, room := runKeeperRoom(t, nil)
	script := keeperScript(t)
	got, _ := runKeeperRoom(t, script)
	if msg := script.LastError(); msg != "" {
		t.Fatalf("script error: %s", msg)
	}
	if got != want {
		t.Fatalf("Lua keepers diverge from Go:\n%s", firstDiff(want, got))
	}
	players, keepers := 0, 0
	for _, e := range room.Entities {
		switch {
		case e.Type == engine.TypeCreep && e.User == engine.KeeperUserID:
			keepers++
		case e.Type == engine.TypeCreep:
			players++
		}
	}
	if keepers != 3 || players >= 18 {
		t.Errorf("%d keepers and %d of 18 player creeps left: the keepers did not fight", keepers, players)
	}
}

func firstDiff(a, b string) string {
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	lo := max(i-200, 0)
	return "want …" + a[lo:min(i+200, len(a))] + "\ngot  …" + b[lo:min(i+200, len(b))]
}

func npcScriptWorld(t *testing.T, files fstest.MapFS) (*engine.World, *engine.Entity, *NPCScript) {
	t.Helper()
	w := engine.NewWorld()
	if _, err := w.AddFixtureRoom("W5N4", engine.FixtureRoom{Sources: [][2]int{{30, 10}}}); err != nil {
		t.Fatal(err)
	}
	k, err := w.PlaceCreep("x", "W5N4", "K", 10, 10, []string{engine.PartAttack, engine.PartMove})
	if err != nil {
		t.Fatal(err)
	}
	k.User = engine.KeeperUserID
	if _, err := w.PlaceCreep("Bob", "W5N4", "B", 12, 10, []string{engine.PartMove}); err != nil {
		t.Fatal(err)
	}
	s, err := NewNPCScript(engine.KeeperUserID, files)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	w.SetNPCController(engine.KeeperUserID, s)
	return w, k, s
}

// The npc table: objects, memory kept with the world, require, print, and a findPath whose
// costCallback walls off the straight way.
func TestNPCScriptAPI(t *testing.T) {
	w, k, s := npcScriptWorld(t, fstest.MapFS{
		"util.lua": {Data: []byte(`return { wall = function(cm) for y = 0, 49 do if y ~= 20 then cm:set(11, y, 255) end end end }`)},
		"main.lua": {Data: []byte(`
local util = require("util")
return function(npc)
  for _, c in ipairs(npc.creeps()) do
    local bob
    for _, o in ipairs(npc.objects()) do if o.name == "B" then bob = o end end
    local path = npc.findPath(c, { { x = 12, y = 10, range = 1 } }, { costCallback = function(room, cm) util.wall(cm) end })
    print(npc.room, npc.time, c.my, bob.my, bob.user ~= nil, #c.body, npc.hasActiveBodyparts(c, "attack"), #path, path[1].y > 10, npc.getMemory(c, "seen"))
    npc.setMemory(c, "seen", tostring(npc.time))
  end
end`)},
	})
	w.Step()
	w.Step()
	var logs []string
	for _, e := range s.LogEntries() {
		if e.Bot != engine.KeeperUsername || e.Room != "W5N4" {
			t.Errorf("entry %+v: want it from Source Keeper about W5N4", e)
		}
		logs = append(logs, e.Message)
	}
	if s.LastError() != "" || len(logs) != 2 {
		t.Fatalf("error %q, logs %q", s.LastError(), logs)
	}
	// The wall at x=11 has its gap at y=20: the path detours south, 19 steps.
	if want := "W5N4 2 true false true 2 true 19 true nil"; logs[0] != want {
		t.Errorf("first tick printed %q, want %q", logs[0], want)
	}
	if want := "W5N4 3 true false true 2 true 19 true 2"; logs[1] != want {
		t.Errorf("second tick printed %q, want %q (memory from the first)", logs[1], want)
	}
	st := w.ExportState()
	back := engine.NewWorld()
	if err := back.ImportState(st); err != nil {
		t.Fatal(err)
	}
	if e := back.Rooms["W5N4"].Entities[k.ID]; e == nil || e.NPC == nil || e.NPC.Data["seen"] == "" {
		t.Errorf("memory lost in a save: %+v", e)
	}
}

// A script that raises or loops forever loses its turn, not the world's.
func TestNPCScriptFailures(t *testing.T) {
	w, k, s := npcScriptWorld(t, fstest.MapFS{"main.lua": {Data: []byte(`
return function(npc)
  for _, c in ipairs(npc.creeps()) do npc.move(c, 3) end
  if npc.time % 2 == 0 then error("boom") end
  while true do end
end`)}})
	s.CPU = 5
	x := k.X
	w.Step()
	first := s.LastError()
	w.Step()
	second := s.LastError()
	if !strings.Contains(first+second, "boom") || !strings.Contains(first+second, "deadline") {
		t.Errorf("errors %q, %q", first, second)
	}
	if k.X == x {
		t.Error("intents queued before the failure were lost")
	}
	if _, err := NewNPCScript(engine.KeeperUserID, fstest.MapFS{"main.lua": {Data: []byte(`return 1`)}}); err == nil {
		t.Error("a main.lua without a tick function loaded")
	}
}

// keeperDuel is a keeper at 15,10 beside a source at 14,10 and players' creeps at the given
// places with the given hits, played for ticks under Go's keepers or script's.
func keeperDuel(t *testing.T, script *NPCScript, ticks int, walled bool, creeps ...[3]int) string {
	t.Helper()
	w := engine.NewWorld()
	room, err := w.AddFixtureRoom("W5N4", engine.FixtureRoom{Sources: [][2]int{{14, 10}}})
	if err != nil {
		t.Fatal(err)
	}
	kx := 15
	if walled { // the source shut in by rock, the keeper away from it
		for d := 0; d < 8; d++ {
			room.Terrain[(10+engine.DirDY[d+1])*engine.RoomSize+14+engine.DirDX[d+1]] = engine.TerrainMaskWall
		}
		kx = 19 // in range 5, so it takes the source on
	}
	k, err := w.PlaceCreep("x", "W5N4", "K", kx, 10, []string{engine.PartAttack, engine.PartRangedAttack, engine.PartMove})
	if err != nil {
		t.Fatal(err)
	}
	k.User = engine.KeeperUserID
	for i, c := range creeps {
		e, err := w.PlaceCreep("Bob", "W5N4", "B"+string(rune('a'+i)), c[0], c[1], []string{engine.PartMove, engine.PartMove})
		if err != nil {
			t.Fatal(err)
		}
		e.Hits = c[2]
	}
	if script != nil {
		w.SetNPCController(engine.KeeperUserID, script)
	}
	for range ticks {
		w.Step()
	}
	st, err := json.Marshal(w.ExportState())
	if err != nil {
		t.Fatal(err)
	}
	return string(st)
}

// The Lua keeper makes the Go keeper's choices at each edge: a mass attack worth exactly 14,
// three creeps at range 2 worth 12, a tie for weakest, a weaker creep just out of melee reach,
// and a source it cannot reach.
func TestNPCScriptKeeperChoicesMatchGo(t *testing.T) {
	cases := map[string]struct {
		ticks  int
		walled bool
		creeps [][3]int
	}{
		"mass of 14":       {1, false, [][3]int{{16, 10, 200}, {17, 10, 200}}},
		"three at range 2": {1, false, [][3]int{{17, 9, 200}, {17, 10, 200}, {17, 11, 200}}},
		"tie for weakest":  {1, false, [][3]int{{16, 10, 100}, {16, 11, 100}}},
		"weaker at 2":      {1, false, [][3]int{{16, 10, 200}, {17, 10, 50}}},
		"unreachable":      {60, true, nil},
	}
	script := keeperScript(t)
	for name, c := range cases {
		want := keeperDuel(t, nil, c.ticks, c.walled, c.creeps...)
		if got := keeperDuel(t, script, c.ticks, c.walled, c.creeps...); got != want {
			t.Errorf("%s: Lua keeper diverges from Go:\n%s", name, firstDiff(want, got))
		}
	}
	if msg := script.LastError(); msg != "" {
		t.Errorf("script error: %s", msg)
	}
}

// A runner keeps the scripts it installs and drives the NPCs with them.
func TestLocalRunnerNPCScript(t *testing.T) {
	w := engine.NewWorld()
	if _, err := w.AddFixtureRoom("W5N4", engine.FixtureRoom{}); err != nil {
		t.Fatal(err)
	}
	k, err := w.PlaceCreep("x", "W5N4", "K", 10, 10, []string{engine.PartMove})
	if err != nil {
		t.Fatal(err)
	}
	k.User = engine.KeeperUserID
	r := NewLocalRunner(w, "W5N4")
	defer r.Close()
	if err := r.SetNPCScript(engine.KeeperUserID, "test", fstest.MapFS{"main.lua": {Data: []byte(
		`return function(npc) for _, c in ipairs(npc.creeps()) do npc.move(c, 3) end end`)}}); err != nil {
		t.Fatal(err)
	}
	r.StepTick()
	if k.X != 11 {
		t.Errorf("keeper at %d,%d: the script did not drive it", k.X, k.Y)
	}
	if err := r.SetNPCScript(engine.InvaderUserID, "bad", fstest.MapFS{}); err == nil {
		t.Error("a script without main.lua was installed")
	}
}

// OnError hears an error once, not again each tick it repeats.
func TestNPCScriptOnError(t *testing.T) {
	w, _, s := npcScriptWorld(t, fstest.MapFS{"main.lua": {Data: []byte(`return function(npc) error("same") end`)}})
	var heard []string
	s.OnError = func(msg string) { heard = append(heard, msg) }
	for range 3 {
		w.Step()
	}
	if len(heard) != 1 || !strings.Contains(heard[0], "same") {
		t.Errorf("heard %q", heard)
	}
}

// The runner's metrics and logs carry an NPC script beside the bots: a turn a tick, its CPU
// summed over rooms under their summed limits, and its errors with their Lua stacks.
// twoKeeperRooms is a runner with a keeper in W5N4 and W5N3 and a script that fails in W5N3 on
// odd ticks.
func twoKeeperRooms(t *testing.T) *LocalRunner {
	t.Helper()
	w := engine.NewWorld()
	for _, name := range []string{"W5N4", "W5N3"} {
		if _, err := w.AddFixtureRoom(name, engine.FixtureRoom{}); err != nil {
			t.Fatal(err)
		}
		k, err := w.PlaceCreep("x", name, "K"+name, 10, 10, []string{engine.PartMove})
		if err != nil {
			t.Fatal(err)
		}
		k.User = engine.KeeperUserID
	}
	r := NewLocalRunner(w, "W5N4")
	t.Cleanup(r.Close)
	if err := r.SetNPCScript(engine.KeeperUserID, "test", fstest.MapFS{"main.lua": {Data: []byte(`
local function boom() error("boom in " .. npc_room) end
return function(npc)
  npc_room = npc.room
  for i = 1, 2000 do end
  if npc.time % 2 == 1 and npc.room == "W5N3" then boom() end
end`)}}); err != nil {
		t.Fatal(err)
	}
	return r
}

// checkNPCTurns checks each turn used CPU under two rooms' limit and no bucket, and counts
// the failed ones.
func checkNPCTurns(t *testing.T, turns []TurnSample) (failed int) {
	t.Helper()
	for _, turn := range turns {
		if turn.CPU <= 0 || turn.Limit != 2*defaultNPCScriptCPU || turn.Rooms != 2 || turn.Bucket != 0 {
			t.Errorf("turn %+v: want CPU used under two rooms' limit", turn)
		}
		if turn.Failed {
			failed++
		}
	}
	return failed
}

func TestLocalRunnerNPCMetricsAndLogs(t *testing.T) {
	r := twoKeeperRooms(t)
	r.StepTick()
	r.StepTick()
	m := r.Metrics(10)
	if len(m.Bots) != 1 || m.Bots[0].Username != engine.KeeperUsername || !m.Bots[0].NPC || len(m.Bots[0].Turns) != 2 {
		t.Fatalf("metrics %+v", m.Bots)
	}
	if failed := checkNPCTurns(t, m.Bots[0].Turns); failed != 1 {
		t.Errorf("%d failed turns, want 1", failed)
	}
	logs := r.BotLogs(engine.KeeperUsername)
	if len(logs) != 1 || logs[0].Level != LogError || logs[0].Room != "W5N3" || !strings.Contains(logs[0].Message, "boom in W5N3") || len(logs[0].Trace) == 0 {
		t.Errorf("logs %+v: want the error with its stack", logs)
	}
	if len(r.NPCScripts()) != 1 {
		t.Error("NPCScripts")
	}
}
