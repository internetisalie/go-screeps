package bots

import "testing"

// TestThreatLevel covers how a room rates the hostiles in it (defense.lua assessThreat): creeps
// that can attack, heal, dismantle or claim make a threat by their strength, and creeps that can
// do none of these, a scout or an empty hauler, make none, so they draw no defender and hold back
// no raid, expansion or industry.
func TestThreatLevel(t *testing.T) {
	r := newTestLuaRuntime(t)
	seedMockScreepsModule(t, r)
	preloadStarter(t, r)
	err := doLuaString(r, "threat_level", `
local sc=require('screeps')
local function check(got, want, msg) if got~=want then error(msg..': got '..tostring(got)..', want '..tostring(want), 2) end end
package.loaded.room_scan = function(room) return room.hostiles end
package.loaded.structures = setmetatable({}, { __call = function() return {} end })
sc.Memory = { rooms = {} }
sc.Game = { time = 1 }
local D = require('defense')
local function level(...)
	local room = { name = "W1N1", hostiles = {}, energyCapacityAvailable = 300 }
	for _, body in ipairs({ ... }) do room.hostiles[#room.hostiles + 1] = { body = body } end
	local d = D.new(room)
	local lvl = d:assessThreat()
	return lvl, d:desiredDefenders()
end
check(level(), 0, "no hostiles")
check(level({ "move" }), 0, "a scout")
check(level({ "carry", "move" }, { "move" }), 0, "an empty hauler and a scout")
check(level({ "work", "move" }), 1, "a dismantler")
check(level({ "attack", "attack", "attack", "move" }), 2, "three ATTACK")
check(level({ "move" }, { "attack", "move" }), 1, "a scout with a brawler")
local _, defenders = level({ "move" })
check(defenders, 0, "no defender for a scout")
`)
	if err != nil {
		t.Fatal(err)
	}
}
