package lua

import (
	"testing"
	"testing/fstest"

	"go-screeps/internal/engine"
)

// Flags over four turns: created (visible in Game.flags at once, in find and look the next
// turn), recoloured, moved and removed; and kept in a world snapshot.
func TestFlags(t *testing.T) {
	w, _, a, _ := everydayWorld(t)
	vm := NewBotVM("Porter", a.User)
	t.Cleanup(vm.Close)
	src := `
local screeps <const> = require("screeps")
local FIND, OK, ERR, COLOR = screeps.FIND, screeps.OK, screeps.ERR, screeps.COLOR
local function check(cond, msg) if not cond then error(msg, 2) end end
local turn = 0
return function(Game, Memory)
    turn = turn + 1
    local room = Game.rooms.W1N1
    if turn == 1 then
        check(room:createFlag(5, 5, "Rally", COLOR.BLUE) == "Rally", "createFlag")
        check(Game.flags.Rally ~= nil and Game.flags.Rally.secondaryColor == COLOR.BLUE, "in Game.flags at once")
        check(room:createFlag(6, 6, "Rally") == ERR.NAME_EXISTS, "duplicate name")
        check(room:createFlag(6, 6, nil, 42) == ERR.INVALID_ARGS, "bad color")
        check(screeps.RoomPosition(7, 7, "W1N1"):createFlag() == "Flag1", "generated name")
        check(#room:find(FIND.FLAGS) == 0, "find sees flags from the next turn")
    elseif turn == 2 then
        local flags = room:find(FIND.FLAGS)
        check(#flags == 2 and flags[1].name == "Flag1" and flags[2].name == "Rally", "FIND_FLAGS")
        local at = room:lookForAt("flag", 5, 5)
        check(#at == 1 and at[1].name == "Rally", "lookForAt flag")
        local Rally = Game.flags.Rally
        check(Rally.pos.x == 5 and Rally.room == room, "flag pos and room")
        Rally.memory.waypoint = true
        check(Memory.flags.Rally.waypoint == true, "flag memory")
        check(Rally:setColor(COLOR.RED) == OK, "setColor")
        check(Game.flags.Flag1:remove() == OK, "remove")
    elseif turn == 3 then
        local Rally = Game.flags.Rally
        check(Rally.color == COLOR.RED and Rally.secondaryColor == COLOR.RED, "recoloured")
        check(Game.flags.Flag1 == nil, "removed")
        -- Each change is a remove and a create, so only one of setColor and setPosition per
        -- turn sticks, as in the reference.
        check(Rally:setPosition(12, 12) == OK, "setPosition")
    else
        local Rally = Game.flags.Rally
        check(Rally and Rally.pos.x == 12 and Rally.pos.y == 12 and Rally.color == COLOR.RED, "moved")
        check(Rally.memory.waypoint == true, "memory kept")
    end
end
`
	if err := vm.LoadFS(fstest.MapFS{"bot/main.lua": &fstest.MapFile{Data: []byte(src)}}, "bot"); err != nil {
		t.Fatalf("LoadFS: %v", err)
	}
	for turn := 1; turn <= 4; turn++ {
		if err := vm.RunTick(w); err != nil {
			t.Fatalf("turn %d: %v", turn, err)
		}
		w.Step()
	}

	restored := engine.NewWorld()
	if err := restored.ImportState(w.ExportState()); err != nil {
		t.Fatal(err)
	}
	got := restored.UserFlags(a.User)
	if len(got) != 1 || got[0] != (engine.Flag{Name: "Rally", Color: engine.ColorRed, SecondaryColor: engine.ColorRed, Room: "W1N1", X: 12, Y: 12}) {
		t.Fatalf("flags after a snapshot round trip: %+v", got)
	}
}
