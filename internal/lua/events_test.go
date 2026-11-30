package lua

import (
	"testing"
	"testing/fstest"

	"go-screeps/internal/engine"
)

// Room.getEventLog over three turns: a harvest, a melee attack with its hit back and a
// transfer happen on turn 1, are in turn 2's log, and are gone from turn 3's.
func TestRoomEventLog(t *testing.T) {
	w := engine.NewWorld()
	if _, err := w.AddFixtureRoom("W1N1", engine.FixtureRoom{Sources: [][2]int{{20, 10}}}); err != nil {
		t.Fatal(err)
	}
	h, err := w.PlaceCreep("Porter", "W1N1", "H", 21, 10, []string{engine.PartWork, engine.PartCarry, engine.PartMove})
	if err != nil {
		t.Fatal(err)
	}
	h.Store = map[string]int{engine.ResourceEnergy: 10}
	if _, err := w.PlaceCreep("Porter", "W1N1", "R", 22, 10, []string{engine.PartCarry, engine.PartMove}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.PlaceCreep("Porter", "W1N1", "X", 30, 30, []string{engine.PartAttack, engine.PartMove}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.PlaceCreep("Raider", "W1N1", "E", 31, 30, []string{engine.PartAttack, engine.PartAttack, engine.PartMove}); err != nil {
		t.Fatal(err)
	}
	vm := NewBotVM("Porter", h.User)
	t.Cleanup(vm.Close)
	src := `
local screeps <const> = require("screeps")
local FIND, EVENT = screeps.FIND, screeps.EVENT
local function check(cond, msg) if not cond then error(msg, 2) end end
local turn, enemyId = 0, nil
return function(Game)
    turn = turn + 1
    local room = Game.rooms.W1N1
    local H, R, X = Game.creeps.H, Game.creeps.R, Game.creeps.X
    if turn == 1 then
        check(#room:getEventLog() == 0, "nothing has happened yet")
        check(room:getEventLog(true) == "[]", "raw empty log")
        local E = room:find(FIND.HOSTILE_CREEPS)[1]
        enemyId = E.id
        H:harvest(room:find(FIND.SOURCES)[1])
        H:transfer(R, "energy", 4)
        X:attack(E)
    elseif turn == 2 then
        local log = room:getEventLog()
        check(log == room:getEventLog(), "parsed once per turn")
        local by = {}
        for _, e in ipairs(log) do
            by[e.event .. ":" .. e.objectId] = e
        end
        local hv = by[EVENT.HARVEST .. ":" .. H.id]
        check(hv and hv.data.amount == 2 and hv.data.targetId == room:find(FIND.SOURCES)[1].id, "harvest event")
        local tr = by[EVENT.TRANSFER .. ":" .. H.id]
        check(tr and tr.data.targetId == R.id and tr.data.amount == 4 and tr.data.resourceType == "energy", "transfer event")
        local hit = by[EVENT.ATTACK .. ":" .. X.id]
        check(hit and hit.data.targetId == enemyId and hit.data.damage == 30
            and hit.data.attackType == screeps.EVENT_ATTACK_TYPE.MELEE, "attack event")
        local back = by[EVENT.ATTACK .. ":" .. enemyId]
        check(back and back.data.targetId == X.id and back.data.damage == 60
            and back.data.attackType == screeps.EVENT_ATTACK_TYPE.HIT_BACK, "hit back event")
        check(#log == 4, "four events, got " .. #log)
        local raw = room:getEventLog(true)
        check(type(raw) == "string" and raw:find('"event":5', 1, true), "raw JSON " .. raw)
    else
        check(#room:getEventLog() == 0, "the log holds only the last tick")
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
}

// A creep killed in combat leaves an EVENT_OBJECT_DESTROYED entry.
func TestRoomEventLogDestroyed(t *testing.T) {
	w := engine.NewWorld()
	room, err := w.AddFixtureRoom("W1N1", engine.FixtureRoom{})
	if err != nil {
		t.Fatal(err)
	}
	x, err := w.PlaceCreep("Porter", "W1N1", "X", 30, 30, []string{engine.PartAttack, engine.PartMove})
	if err != nil {
		t.Fatal(err)
	}
	e, err := w.PlaceCreep("Raider", "W1N1", "E", 31, 30, []string{engine.PartMove})
	if err != nil {
		t.Fatal(err)
	}
	e.Hits = 10
	w.QueueCreepAction(x.User, engine.AttackRequest{ActorID: x.ID, TargetID: e.ID})
	w.Step()
	if room.Entities[e.ID] != nil {
		t.Fatal("E survived")
	}
	var destroyed bool
	for _, ev := range w.RoomEventLog("W1N1") {
		if ev.Event == engine.EventObjectDestroyed && ev.ObjectID == e.ID && ev.Data["type"] == "creep" {
			destroyed = true
		}
	}
	if !destroyed {
		t.Errorf("no destroyed event for E in %+v", w.RoomEventLog("W1N1"))
	}
}
