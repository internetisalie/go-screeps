package bots

import "testing"

// A colony's goals: one proposed again is kept and refreshed, a new target replaces it, one no
// longer proposed is dropped, and one whose reviews stop lapses. Each end is counted by reason.
func TestColonyGoals(t *testing.T) {
	r := newTestLuaRuntime(t)
	seedMockScreepsModule(t, r)
	preloadStarter(t, r)
	err := doLuaString(r, "goals", `
local sc = require('screeps')
local Goals = require('goals')
sc.Game, sc.Memory = { time = 100 }, {}
local mem = {}
local function review(...) Goals.review(mem, 'W1N1', { ... }) end
local function ended(why) return ((sc.Memory.plans or {})['goal remote'] or { ended = {} }).ended[why] or 0 end

assert(Goals.target(nil, 'remote') == nil, 'a creep of no colony')
review({ name = 'remote', target = 'W2N1' }, { name = 'expand', target = 'W1N2' })
assert(Goals.target(mem, 'remote') == 'W2N1' and Goals.target(mem, 'expand') == 'W1N2', 'set')

sc.Game.time = 120
review({ name = 'remote', target = 'W2N1' })
assert(mem.goals.remote.since == 100, 'proposed again: kept')
assert(Goals.target(mem, 'expand') == nil, 'not proposed: dropped')
sc.Game.time = 149
assert(Goals.target(mem, 'remote') == 'W2N1', 'refreshed at 120, so it outlives its first lease')

review({ name = 'remote', target = 'W1N2' })
assert(Goals.target(mem, 'remote') == 'W1N2' and mem.goals.remote.since == 149, 'replaced')
assert(ended('replaced') == 1 and ended('lapsed') == 0, 'replacement counted')

sc.Game.time = 179
assert(Goals.target(mem, 'remote') == nil, 'no review: lapsed')
review({ name = 'remote', target = 'W1N2' })
assert(Goals.target(mem, 'remote') == 'W1N2' and mem.goals.remote.since == 179, 'set anew')
assert(ended('lapsed') == 1, 'lapse counted')
`)
	if err != nil {
		t.Fatal(err)
	}
}
