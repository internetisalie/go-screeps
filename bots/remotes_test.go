package bots

import "testing"

// The first remote hauler of a remote room is asked for only once a harvester has been there: the
// cheaper of the two, it was spawned first, and waited by the source for hundreds of ticks. Later
// ones are asked for between harvesters too.
func TestFirstRemoteHaulerWaitsForAHarvester(t *testing.T) {
	r := newTestLuaRuntime(t)
	seedMockScreepsModule(t, r)
	preloadStarter(t, r)
	err := doLuaString(r, "remotes", `
local sc = require('screeps')
local M = require('mod.remotes')
sc.Game = { time = 1, rooms = {} }
sc.Memory = { roomIntel = { W2N1 = { sources = 2 }, W1N2 = { sources = 2 } } }
local c = { rcl = 2, memory = { goals = { remote = { target = 'W2N1', since = 0, expires = 100 } }, desiredRoles = { remoteHarvester = 2, remoteHauler = 2 } }, counts = {} }
local function haulers(harvesters)
  c.counts.remoteHarvester = harvesters
  local n = 0
  for _, r in ipairs(M.requests(c)) do if r.role == 'remoteHauler' then n = n + 1 end end
  return n
end
assert(haulers(0) == 0, 'no harvester yet')
assert(haulers(1) == 2, 'one harvester')
assert(haulers(0) == 2, 'between harvesters')
c.memory.goals.remote.target = 'W1N2'
assert(haulers(0) == 0, 'a new remote room waits for its own')
`)
	if err != nil {
		t.Fatal(err)
	}
}
