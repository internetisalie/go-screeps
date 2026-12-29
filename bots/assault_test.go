package bots

import (
	"strings"
	"testing"

	rt "github.com/internetisalie/golua/runtime"
)

// TestAssaultTarget covers which neighbour an assault goes for (colony.lua chooseAttackTarget,
// mod/assault.lua): not one in safe mode, where nothing can be hurt, nor one whose towers, even at
// their weakest, hit harder than the wave's healers heal. Room intel records both.
func TestAssaultTarget(t *testing.T) {
	r := newTestLuaRuntime(t)
	seedMockScreepsModule(t, r)
	preload := preloadTable(t, r)
	for _, name := range []string{"colony", "cpu_budget", "planner", "lab_stamp", "defense", "room_scan", "structures", "process", "energy_plan", "source_seats", "roles", "agent", "haulers", "claims", "plans", "goals", "strategic", "remote_rooms", "haul_plan", "build_plan", "builders", "builder_orders", "hub_load", "labs", "power", "hub", "trade", "factory", "hive", "compose", "mod/assault"} {
		data, err := botFile(StarterFS, "starter", name+".lua")
		if err != nil {
			t.Fatal(err)
		}
		fn, err := loadChunk(r, name, data, rt.TableValue(r.GlobalEnv()))
		if err != nil {
			t.Fatal(err)
		}
		preload.Set(rt.StringValue(strings.ReplaceAll(name, "/", ".")), rt.FunctionValue(fn))
	}
	err := doLuaString(r, "assault_target", `
local sc = require('screeps')
local Colony, Roles, M = require('colony'), require('roles'), require('mod.assault')
local function check(got, want, msg) if got ~= want then error(msg .. ': got ' .. tostring(got) .. ', want ' .. tostring(want), 2) end end

-- Intel: the hostile towers, and when the owner's safe mode ends.
sc.Game = { time = 100 }
sc.Memory = {}
local seen = { name = 'W8N7', controller = { owner = { username = 'Other' }, safeMode = 400 } }
function seen:find(kind)
	if kind == sc.FIND.HOSTILE_STRUCTURES then
		return { { structureType = sc.STRUCTURE.TOWER }, { structureType = sc.STRUCTURE.SPAWN }, { structureType = sc.STRUCTURE.TOWER } }
	end
	return {}
end
Roles.recordRoomIntel(seen)
local i = sc.Memory.roomIntel.W8N7
check(i.towers, 2, 'towers seen')
check(i.safeUntil, 500, 'safe mode until')

-- The wave's healing: two healers of 2 HEAL at 800, of 10 HEAL (20 parts) at 5,300.
check(M.waveHeal(800), 48, 'heal at 800')
check(M.waveHeal(5300), 240, 'heal at 5,300')

local home = { name = 'W9N7', controller = { my = true, level = 7, owner = { username = 'Me' } } }
function home:find() return {} end
sc.Game = { time = 1000, rooms = { W9N7 = home }, cpu = { limit = 20, bucket = 9000 },
	map = { describeExits = function() return { ['7'] = 'W8N7' } end } }
local function target(intel, heal)
	sc.Memory = { rooms = {}, roomIntel = { W8N7 = intel }, cpuAvg = 0.1 }
	return Colony.new(home):chooseAttackTarget(heal)
end
check(target({ owner = 'Other', structures = 3, towers = 1 }, 240), 'W8N7', 'a tower 240 heal outlasts')
check(target({ owner = 'Other', structures = 3, towers = 2 }, 240), nil, 'two towers out-hit 240 heal')
check(target({ owner = 'Other', structures = 3, towers = 2 }, nil), 'W8N7', 'towers not weighed')
check(target({ owner = 'Other', structures = 3, safeUntil = 1001 }, 240), nil, 'in safe mode')
check(target({ owner = 'Other', structures = 3, safeUntil = 1000 }, 240), 'W8N7', 'safe mode over')

-- The module weighs the towers against the wave its capacity builds.
local passed
M.orders({ rcl = 7, room = home, facts = {}, memory = {}, chooseAttackTarget = function(_, heal) passed = heal end }, 5300)
check(passed, 240, 'orders pass the wave heal')
`)
	if err != nil {
		t.Fatal(err)
	}
}
