package lua

import "testing"

// creeps.js moveTo keeps its path in creep.memory._move: {dest, time, path, room}, the path
// serialized unless serializeMemory is false, and nothing kept with reusePath 0.
func TestMoveToWritesMemoryMove(t *testing.T) {
	w, _, a, _ := everydayWorld(t)
	runLuaChecks(t, w, a.User, luaCheckPrelude+`
return function(Game)
    local A, B = Game.creeps.A, Game.creeps.B
    check(A:moveTo(RoomPosition(10, 14, "W1N1")) == screeps.OK, "moveTo A")
    local m = A.memory._move
    check(m ~= nil, "no _move")
    check(m.dest.x == 10 and m.dest.y == 14 and m.dest.room == "W1N1", "dest")
    check(m.time == Game.time and m.room == "W1N1", "time " .. tostring(m.time) .. " room " .. tostring(m.room))
    check(m.path == "1011" .. "5555", "serialized path " .. tostring(m.path))
    check(B:moveTo(RoomPosition(12, 14, "W1N1"), { serializeMemory = false }) == screeps.OK, "moveTo B")
    local p = B.memory._move.path
    check(type(p) == "table" and #p == 4 and p[1].x == 12 and p[1].y == 11 and p[1].direction == 5, "step list")
    A.memory._move = nil
    check(A:moveTo(RoomPosition(10, 14, "W1N1"), { reusePath = 0 }) == screeps.OK, "moveTo A again")
    check(A.memory._move == nil, "reusePath 0 keeps nothing")
end
`)
}

// moveTo reads memory._move back: a path the bot wrote there steers the creep, and one too
// old or from another room is deleted and searched again.
func TestMoveToReadsMemoryMove(t *testing.T) {
	for _, c := range []struct {
		name, move, opts string
		x, y             int
		kept             bool
	}{
		{"bot's path", `{ dest = dest, time = Game.time, room = "W1N1", path = "11114" }`, "", 11, 11, true},
		{"step list", `{ dest = dest, time = Game.time, room = "W1N1", path = { { x = 9, y = 11, dx = -1, dy = 1, direction = 6 } } }`, "", 9, 11, true},
		{"five ticks old", `{ dest = dest, time = Game.time - 5, room = "W1N1", path = "11114" }`, "", 11, 11, true},
		{"reusePath past 50", `{ dest = dest, time = Game.time - 60, room = "W1N1", path = "11114" }`, `, { reusePath = 100 }`, 11, 11, true},
		{"expired", `{ dest = dest, time = Game.time - 6, room = "W1N1", path = "11114" }`, "", 10, 11, false},
		{"other room", `{ dest = dest, time = Game.time, room = "W2N1", path = "11114" }`, "", 10, 11, false},
		{"other dest", `{ dest = { x = 30, y = 30, room = "W1N1" }, time = Game.time, room = "W1N1", path = "11114" }`, "", 10, 11, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, _, a, _ := everydayWorld(t)
			w.GameTime = 10
			kept := `m.path ~= "10115555"`
			if !c.kept {
				kept = `m.path == "10115555"`
			}
			runLuaChecks(t, w, a.User, luaCheckPrelude+`
return function(Game)
    local A = Game.creeps.A
    local dest = { x = 10, y = 14, room = "W1N1" }
    A.memory._move = `+c.move+`
    check(A:moveTo(RoomPosition(10, 14, "W1N1")`+c.opts+`) == screeps.OK, "moveTo")
    local m = A.memory._move
    check(`+kept+`, "path " .. tostring(m.path))
end
`)
			w.Step()
			if a.X != c.x || a.Y != c.y {
				t.Fatalf("creep at (%d,%d), want (%d,%d)", a.X, a.Y, c.x, c.y)
			}
		})
	}
}

// A creep on its stored path has the tiles up to its own cut off, written back serialized.
func TestMoveToCutsMemoryMove(t *testing.T) {
	w, _, a, _ := everydayWorld(t)
	runLuaChecks(t, w, a.User, luaCheckPrelude+`
return function(Game)
    local A = Game.creeps.A
    A.memory._move = { dest = { x = 10, y = 14, room = "W1N1" }, time = Game.time, room = "W1N1", path = "1009" .. "555" }
    check(A:moveTo(RoomPosition(10, 14, "W1N1")) == screeps.OK, "moveTo")
    check(A.memory._move.path == "1011" .. "5", "cut path " .. tostring(A.memory._move.path))
end
`)
}

// path-finder.js: serialize gives the bytes as uint32s, deserialize takes them back, as a
// Uint32Array would.
func TestCostMatrixSerializeAPI(t *testing.T) {
	w, _, a, _ := everydayWorld(t)
	runLuaChecks(t, w, a.User, luaCheckPrelude+`
return function(Game)
    local CM = screeps.PathFinder.CostMatrix
    local cm = CM.new()
    cm:set(0, 0, 1) cm:set(1, 0, 2) cm:set(49, 49, 255)
    local s = cm:serialize()
    check(#s == 625 and s[1] == 1 and s[13] == 131072 and s[625] == 4278190080, "serialize")
    local back = CM.deserialize(s)
    check(back:get(0, 0) == 1 and back:get(1, 0) == 2 and back:get(49, 49) == 255 and back:get(5, 5) == 0, "round trip")
    local odd = CM.deserialize({ -1, 1.7, 2^32 + 5, "x", 1e20 })
    check(odd:get(0, 0) == 255 and odd:get(0, 3) == 255 and odd:get(0, 4) == 1 and odd:get(0, 8) == 5 and odd:get(0, 12) == 0 and odd:get(0, 18) == 16 and odd:get(0, 19) == 99, "Uint32Array conversion")
end
`)
}
