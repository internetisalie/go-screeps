package bots

import (
	"fmt"
	"testing"
)

// arbiterScript sets up the arbiters' situation for a case: roles a, b and c by priority, each
// body one WORK (100 energy) per 100 of budget; decide(arbiter, o) builds the situation from o
// (counts, desired, urgent, requests, spawns, energy, capacity, income) and sums the decision up
// as "a@1,b@2 | status have/need": the roles picked, each with its spawn, then why no more.
const arbiterScript = `
	local A = require("arbiter")
	local Compose = require("compose")
	need, want = Compose.need, Compose.want
	local function role(priority)
		return { priority = priority, body = function(budget)
			if budget < 100 then return nil end
			local b = {}
			for _ = 1, budget // 100 do b[#b + 1] = "work" end
			return b
		end }
	end
	function decide(arbiter, o)
		local s = {
			roles = { a = role(1), b = role(2), c = role(3) }, order = { "a", "b", "c" },
			counts = o.counts or {}, desired = o.desired or {},
			urgent = function() return o.urgent or {} end, requests = function() return o.requests or {} end,
			spawns = o.spawns or { {} }, energy = o.energy or 300, capacity = o.capacity or 300, income = o.income or 0,
		}
		local d = A[arbiter](s)
		local picks = {}
		for _, p in ipairs(d.picks) do picks[#picks + 1] = p.req.role .. "@" .. p.spawn end
		local out = table.concat(picks, ",") .. " | " .. tostring(d.status)
		if d.have or d.need then out = out .. " " .. tostring(d.have) .. "/" .. tostring(d.need) end
		return out
	end
`

// Both arbiters decide on the same situations, apart from any bot: the fixed order spawns the
// first role short of the roster on the primary spawn unless an urgent request comes before it;
// scoring ignores the roster and spawns due needs by loss, then wants that keep the reservations,
// on every idle spawn.
func TestArbiters(t *testing.T) {
	cases := []struct{ name, situation, fixed, scoring string }{
		{
			"no spawn", `{ spawns = {} }`,
			" | no spawn", " | no spawn",
		},
		{
			"the spawn busy, with its progress", `{ spawns = { { spawning = { name = "x", needTime = 30, remainingTime = 10 } } }, desired = { a = 1 } }`,
			" | spawning x 20/30", " | spawning x 20/30",
		},
		{
			"nothing short or requested", `{}`,
			" | idle (economy full)", " | nil",
		},
		{
			"a role short of the roster", `{ desired = { a = 1, b = 2 }, counts = { b = 1 } }`,
			"a@1 | nil", " | nil",
		},
		{
			"roster met", `{ desired = { a = 1 }, counts = { a = 1 } }`,
			" | idle (economy full)", " | nil",
		},
		{
			"an urgent request before the roster", `{ desired = { b = 1 }, urgent = { { role = "c", priority = 0 } } }`,
			"c@1 | nil", " | nil",
		},
		{
			"an urgent request after a short role", `{ desired = { a = 1 }, urgent = { { role = "c", priority = 5 } } }`,
			"a@1 | nil", " | nil",
		},
		{
			"a due need and a short role", `{ desired = { b = 1 }, requests = { need("c", 5, "dying") } }`,
			"b@1 | nil", "c@1 | nil",
		},
		{
			"too little energy for the body", `{ desired = { a = 1 }, capacity = 500, requests = { want("a", 1, "more", { budget = 500 }) } }`,
			" | saving for a 300/500", " | saving for a 300/500",
		},
		{
			"no body fits", `{ desired = { a = 1 }, energy = 50, capacity = 50, requests = { need("a", 1, "dying") } }`,
			" | saving for a 50/200", " | saving for a (need: dying) 50/200",
		},
		{
			"two idle spawns", `{ spawns = { {}, {} }, desired = { a = 1, b = 1 }, requests = { need("a", 5, "small", { budget = 100 }), need("b", 50, "big", { budget = 100 }) } }`,
			"a@1 | nil", "b@1,a@2 | nil",
		},
		{
			"the primary busy, another idle", `{ spawns = { { spawning = { name = "x" } }, {} }, desired = { a = 1 }, requests = { need("a", 5, "dying", { budget = 100 }) } }`,
			" | spawning x", "a@2 | nil",
		},
		{
			"a need beats a cheaper want", `{ capacity = 500, requests = { want("a", 1000, "valuable", { budget = 100 }), need("b", 1, "dear", { budget = 500 }) } }`,
			" | idle (economy full)", " | saving for b (need: dear) 300/500",
		},
		{
			"a reservation holds a slow want", `{ energy = 500, capacity = 500, requests = { want("a", 1, "slow", { budget = 300 }), need("b", 5, "dying", { budget = 100, from = 8 }) } }`,
			" | idle (economy full)", " | holding for b (dying)",
		},
		{
			"a want then saving for the next on a second spawn", `{ spawns = { {}, {} }, requests = { want("a", 2, "first", { budget = 200 }), want("b", 1, "second", { budget = 200 }) } }`,
			" | idle (economy full)", "a@1 | saving for b 100/200",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newTestLuaRuntime(t)
			seedMockScreepsModule(t, r)
			preloadTable(t, r)
			src := arbiterScript + fmt.Sprintf(`
				local f, s = decide("fixed", %[1]s), decide("scoring", %[1]s)
				assert(f == %[2]q, "fixed: " .. f)
				assert(s == %[3]q, "scoring: " .. s)`, c.situation, c.fixed, c.scoring)
			if err := doLuaString(r, "arbiter_case", src); err != nil {
				t.Fatal(err)
			}
		})
	}
}
