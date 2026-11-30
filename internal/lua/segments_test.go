package lua

import (
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"

	"go-screeps/internal/engine"
)

// RawMemory segments over four turns: made active, loaded the next turn, written back, kept
// through a JSON snapshot round trip; and the reference's limits.
func TestMemorySegments(t *testing.T) {
	w, _, a, _ := everydayWorld(t)
	vm := NewBotVM("Porter", a.User)
	t.Cleanup(vm.Close)
	src := `
local screeps <const> = require("screeps")
local RawMemory = screeps.RawMemory
local function check(cond, msg) if not cond then error(msg, 2) end end
local turn = 0
return function(Game)
    turn = turn + 1
    local segs = RawMemory.segments
    if turn == 1 then
        check(next(segs) == nil, "no segments active yet")
        RawMemory.setActiveSegments({ 0, 5 })
        segs[5] = "hello"
        check(not pcall(RawMemory.setActiveSegments, { 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10 }), "more than 10")
        check(not pcall(RawMemory.setActiveSegments, { 100 }), "id out of range")
        check(not pcall(RawMemory.setActiveSegments, 5), "not an array")
    elseif turn == 2 then
        check(segs[0] == "" and segs[5] == "hello", "active segments loaded")
        segs[5] = nil -- dropping a key keeps the stored segment
        segs[0] = "zero"
        RawMemory.setActiveSegments({ "0", 5 })
    elseif turn == 3 then
        check(segs[0] == "zero" and segs[5] == "hello", "written back")
    else
        segs[1] = string.rep("a", 100 * 1024 + 1)
    end
end
`
	if err := vm.LoadFS(fstest.MapFS{"bot/main.lua": &fstest.MapFile{Data: []byte(src)}}, "bot"); err != nil {
		t.Fatalf("LoadFS: %v", err)
	}
	for turn := 1; turn <= 3; turn++ {
		if err := vm.RunTick(w); err != nil {
			t.Fatalf("turn %d: %v", turn, err)
		}
		w.Step()
	}
	if err := vm.RunTick(w); err == nil || !strings.Contains(err.Error(), "100 KB") {
		t.Fatalf("oversized segment: err = %v", err)
	}
	if got := w.ActiveMemorySegments(a.User); len(got) != 2 || got[0] != "zero" || got[5] != "hello" {
		t.Fatalf("segments after the oversized write: %v", got)
	}

	raw, err := json.Marshal(w.ExportState())
	if err != nil {
		t.Fatal(err)
	}
	var st engine.WorldState
	if err := json.Unmarshal(raw, &st); err != nil {
		t.Fatal(err)
	}
	restored := engine.NewWorld()
	if err := restored.ImportState(st); err != nil {
		t.Fatal(err)
	}
	if got := restored.ActiveMemorySegments(a.User); len(got) != 2 || got[0] != "zero" || got[5] != "hello" {
		t.Fatalf("segments after a snapshot round trip: %v", got)
	}
}
