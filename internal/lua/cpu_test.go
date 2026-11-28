package lua

import (
	"errors"
	"testing"
	"testing/fstest"
	"time"

	"go-screeps/internal/engine"
)

func newCPUTestBot(t *testing.T, src string) (*BotVM, *engine.World) {
	t.Helper()
	w := engine.NewWorld()
	w.GenerateRoom("W3N3", 3)
	if _, err := w.SpawnBot("Meter", "W3N3"); err != nil {
		t.Fatal(err)
	}
	vm := NewBotVM("Meter", w.EnsureUser("Meter"))
	t.Cleanup(vm.Close)
	fsys := fstest.MapFS{"bot/main.lua": &fstest.MapFile{Data: []byte(src)}}
	if err := vm.LoadFS(fsys, "bot"); err != nil {
		t.Fatalf("LoadFS: %v", err)
	}
	return vm, w
}

// An interrupted turn loses every Memory change, including writes into
// existing subtables, and the subtables keep their identity.
func TestInterruptedTurnDiscardsMemory(t *testing.T) {
	vm, w := newCPUTestBot(t, `
local held, calls = nil, 0
return function(game, memory)
    calls = calls + 1
    memory.turn = (memory.turn or 0) + 1
    if calls == 1 then
        memory.sub = { keep = 1, list = { 1, 2 } }
        held = memory.sub
    elseif calls == 2 then
        memory.sub.keep = 99
        memory.sub.extra = true
        memory.sub.list[3] = 3
        memory.added = "x"
        memory.sub = { replaced = true }
        while true do end
    else
        memory.same = rawequal(held, memory.sub)
        memory.keep = memory.sub.keep
        memory.extra = memory.sub.extra or false
        memory.n = #memory.sub.list
        memory.added_seen = memory.added or false
    end
end
`)
	vm.CPU.Limit = 5
	vm.Bucket = 0

	if err := vm.RunTick(w); err != nil {
		t.Fatalf("turn 1: %v", err)
	}
	if err := vm.RunTick(w); !errors.Is(err, ErrCPULimit) {
		t.Fatalf("turn 2: want ErrCPULimit, got %v", err)
	}
	if !vm.LastTurn.Interrupted || vm.Interrupts != 1 {
		t.Fatalf("turn 2 not recorded as interrupted: %+v, %d", vm.LastTurn, vm.Interrupts)
	}
	if err := vm.RunTick(w); err != nil {
		t.Fatalf("turn 3: %v", err)
	}

	mem := vm.ExportMemory()
	want := map[string]any{"turn": 2.0, "same": true, "keep": 1.0, "extra": false, "n": 2.0, "added_seen": false}
	for k, v := range want {
		if got := num(mem[k]); got != v {
			t.Errorf("Memory.%s = %v (%T), want %v", k, got, got, v)
		}
	}
}

// The bucket follows Screeps: unused allowance accrues, overspend drains it,
// tickLimit is limit + bucket capped at TickLimitMax, and Game.cpu reports it.
func TestBucketAccounting(t *testing.T) {
	vm, w := newCPUTestBot(t, `
return function(game, memory)
    memory.limit = game.cpu.limit
    memory.tickLimit = game.cpu.tickLimit
    memory.bucket = game.cpu.bucket
    memory.used = game.cpu.getUsed()
    if memory.burn then
        local x = 0
        for i = 1, memory.burn do x = x + i end
    end
end
`)
	vm.CPU = CPUConfig{Limit: 10, TickLimitMax: 30, BucketMax: 50}
	vm.Bucket = 45
	vm.turnWall = 10 * time.Second // metered CPU decides here, not host speed (-race)

	if err := vm.RunTick(w); err != nil {
		t.Fatal(err)
	}
	mem := vm.ExportMemory()
	if num(mem["limit"]) != 10.0 || num(mem["tickLimit"]) != 30.0 || num(mem["bucket"]) != 45.0 {
		t.Fatalf("Game.cpu = limit %v tickLimit %v bucket %v, want 10/30/45", mem["limit"], mem["tickLimit"], mem["bucket"])
	}
	if used, _ := num(mem["used"]).(float64); used <= 0 || used >= vm.LastTurn.Used {
		t.Fatalf("getUsed mid-turn = %v, turn total %v", mem["used"], vm.LastTurn.Used)
	}
	if want := min(45+10-vm.LastTurn.Used, 50); vm.Bucket != want {
		t.Fatalf("bucket after cheap turn = %v, want %v", vm.Bucket, want)
	}

	// Overspend: burn well past the limit but under tickLimit.
	if err := vm.DoString(`require("screeps").Memory.burn = 500000`); err != nil {
		t.Fatal(err)
	}
	before := vm.Bucket
	if err := vm.RunTick(w); err != nil {
		t.Fatalf("burn turn: %v", err)
	}
	if vm.LastTurn.Used <= 10 || vm.LastTurn.Interrupted {
		t.Fatalf("burn turn = %+v, want > limit and not interrupted", vm.LastTurn)
	}
	if want := max(before+10-vm.LastTurn.Used, 0); vm.Bucket != want {
		t.Fatalf("bucket after burn = %v, want %v", vm.Bucket, want)
	}
}

// num normalizes exported Memory numbers to float64.
func num(v any) any {
	switch n := v.(type) {
	case int64:
		return float64(n)
	case int:
		return float64(n)
	}
	return v
}

// As in Screeps, Room.findExitTo routes through intermediate rooms.
func TestFindExitToRoutesThroughRooms(t *testing.T) {
	w := engine.NewWorld()
	for _, name := range []string{"W1N1", "W2N1", "W3N1"} {
		w.GenerateRoom(name, 7)
	}
	if _, err := w.SpawnBot("Router", "W1N1"); err != nil {
		t.Fatal(err)
	}
	vm := NewBotVM("Router", w.EnsureUser("Router"))
	t.Cleanup(vm.Close)
	src := `local s = require("screeps")
return function(game, memory)
    local room = game.rooms.W1N1
    memory.adjacent = room:findExitTo("W2N1") == s.FIND.EXIT_LEFT
    memory.twoHop = room:findExitTo("W3N1") == s.FIND.EXIT_LEFT
    memory.unknown = room:findExitTo("W9N9") == s.ERR.NO_PATH
end`
	if err := vm.LoadFS(fstest.MapFS{"bot/main.lua": &fstest.MapFile{Data: []byte(src)}}, "bot"); err != nil {
		t.Fatal(err)
	}
	if err := vm.RunTick(w); err != nil {
		t.Fatal(err)
	}
	mem := vm.ExportMemory()
	for _, k := range []string{"adjacent", "twoHop", "unknown"} {
		if mem[k] != true {
			t.Errorf("Memory.%s = %v", k, mem[k])
		}
	}
}
