package lua

import (
	"fmt"
	"sort"
	"strings"

	"go-screeps/internal/engine"

	rt "github.com/internetisalie/golua/runtime"
)

const maxTelemetryScan = 2048

// BotSummary holds a high-level snapshot of one Lua bot's economy, planning,
// and combat/raid strategy for display in the viewer's Bot Brain sidebar panel.
type BotSummary struct {
	Username     string
	HomeRoom     string
	RCL          int
	EnergyAvail  int
	EnergyCap    int
	CreepCount   int
	RoleCounts   map[string]int
	DesiredRoles map[string]int
	NextSpawn    string
	// NextSpawnHave and NextSpawnNeed are the goal's progress, when it has
	// one: energy saved toward the next body, or ticks of it spawning.
	NextSpawnHave, NextSpawnNeed      int
	ThreatLevel                       int
	Hostiles                          int
	RemoteRooms                       []string // the rooms the home room mines remotely
	RaidTarget                        string
	RaidActive                        bool
	ScoutedRooms                      []string
	PlanSummary                       string
	Planning                          PlanningStats
	WaveLaunches, HarvesterShortfalls int
	// Failure is the bot's latest run of failed turns (TurnFailure.ID zero
	// when it has never failed).
	Failure TurnFailure
	// PowerCreeps are the bot's power creeps by name.
	PowerCreeps []engine.PowerCreepStatus
}

// BotSummaries returns the most recently computed strategy summaries for all running bots.
func (r *LocalRunner) BotSummaries() []BotSummary {
	r.stateMu.RLock()
	defer r.stateMu.RUnlock()
	if len(r.summaries) == 0 {
		return nil
	}
	out := make([]BotSummary, len(r.summaries))
	copy(out, r.summaries)
	return out
}

// RefreshSummaries recomputes bot strategy summaries from current world and memory state.
func (r *LocalRunner) RefreshSummaries() {
	if r.lockStep() != nil {
		return
	}
	defer r.stepMu.Unlock()
	r.refreshSummariesLocked()
}

// refreshSummariesLocked builds BotSummary snapshots for all bots (caller must hold r.stepMu).
func (r *LocalRunner) refreshSummariesLocked() {
	summaries := make([]BotSummary, 0, len(r.bots))
	for _, vm := range r.bots {
		summaries = append(summaries, buildBotSummary(r.world, vm))
	}
	r.stateMu.Lock()
	r.summaries = summaries
	r.stateMu.Unlock()
}

func buildBotSummary(world *engine.World, vm *BotVM) BotSummary {
	sum := BotSummary{
		Username:     vm.Username,
		Planning:     vm.planning,
		Failure:      vm.Failure(),
		RoleCounts:   make(map[string]int),
		DesiredRoles: make(map[string]int),
	}

	var memTbl *rt.Table
	if vm != nil && vm.R != nil && vm.screepsMod != nil {
		memTbl, _ = tblGet(vm.screepsMod, "Memory").TryTable()
	}

	// Pull creep role map directly from Memory.creeps without deep-exporting Memory.
	creepRoles := make(map[string]string)
	if memTbl != nil {
		collectCreepRoles(memTbl, creepRoles)

		sum.readRaidIntel(memTbl)
	}

	// Scan world entities owned by this bot.
	world.RLock()
	bestRoom := ""
	bestRCL := -1
	var spawningLabel string
	for rName, room := range world.Rooms {
		var roomSpawn string
		roomHasSpawn, roomRCL, roomAvail, roomCap, roomHostiles := sum.scanRoom(room, vm.UserID, creepRoles, &roomSpawn)
		// Prefer the highest owned controller level. A spawn-only room is a
		// fallback; room name breaks ties independently of map iteration order.
		if (!roomHasSpawn && roomRCL < 0) || roomRCL < bestRCL || (roomRCL == bestRCL && bestRoom != "" && rName >= bestRoom) {
			continue
		}
		bestRoom, bestRCL, spawningLabel = rName, roomRCL, roomSpawn
		sum.EnergyAvail, sum.EnergyCap, sum.Hostiles = roomAvail, roomCap, roomHostiles
	}
	sum.PowerCreeps = world.UserPowerCreepsLocked(vm.UserID)
	world.RUnlock()

	sum.HomeRoom = bestRoom
	if bestRCL > 0 {
		sum.RCL = bestRCL
	}

	// Pull room-specific memory (nextSpawn, desiredRoles, threat, plan summary).
	sum.readRoomMemory(memTbl, bestRoom)

	if sum.NextSpawn == "" && spawningLabel != "" {
		sum.NextSpawn = spawningLabel
	}

	return sum
}

func summarizeRoomPlanTable(rm *rt.Table) string {
	var plan *rt.Table
	if p, ok := tblGet(rm, "plan").TryTable(); ok {
		plan = p
	} else if p, ok := tblGet(rm, "raiderPlan").TryTable(); ok {
		plan = p
	}
	if plan == nil {
		return ""
	}
	countOf := func(key string) int {
		tbl, ok := tblGet(plan, key).TryTable()
		if !ok {
			return 0
		}
		if !tblGet(tbl, "x").IsNil() {
			return 1
		}
		count := 0
		for k, _, nextOk := tbl.Next(rt.NilValue); nextOk && !k.IsNil() && count < maxTelemetryScan; k, _, nextOk = tbl.Next(k) {
			count++
		}
		return count
	}
	var parts []string
	if n := countOf("extensions"); n > 0 {
		parts = append(parts, fmt.Sprintf("%d ext", n))
	}
	if n := countOf("towers"); n > 0 {
		parts = append(parts, fmt.Sprintf("%d twr", n))
	}
	if n := countOf("containers"); n > 0 {
		parts = append(parts, fmt.Sprintf("%d cont", n))
	}
	if n := countOf("roads"); n > 0 {
		parts = append(parts, fmt.Sprintf("%d rd", n))
	}
	if n := countOf("ramparts"); n > 0 {
		parts = append(parts, fmt.Sprintf("%d ramp", n))
	}
	if n := countOf("storage"); n > 0 {
		parts = append(parts, "storage")
	}
	return strings.Join(parts, " • ")
}

// RoomStrategy reads room-specific goals and roles for the expanded dashboard card.
// The viewer calls this on demand; no additional work runs in bot ticks.
func (r *LocalRunner) RoomStrategy(owner, roomName string, creepNames []string) BotSummary {
	if r.lockStep() != nil {
		return BotSummary{}
	}
	defer r.stepMu.Unlock()
	for _, vm := range r.bots {
		if vm.Username != owner {
			continue
		}
		mem, ok := tblGet(vm.screepsMod, "Memory").TryTable()
		if !ok {
			break
		}
		sum := BotSummary{RoleCounts: map[string]int{}, DesiredRoles: map[string]int{}}
		sum.readRoomMemory(mem, roomName)
		creeps, ok := tblGet(mem, "creeps").TryTable()
		for _, name := range creepNames {
			role := "unassigned"
			if ok {
				if cm, found := tblGet(creeps, name).TryTable(); found {
					if v, yes := tblGet(cm, "role").TryString(); yes && v != "" {
						role = v
					}
				}
			}
			sum.RoleCounts[role]++
		}
		return sum
	}
	return BotSummary{}
}

func collectCreepRoles(memTbl *rt.Table, creepRoles map[string]string) {
	if mc, ok := tblGet(memTbl, "creeps").TryTable(); ok {
		scanned := 0
		for k, v, nextOk := mc.Next(rt.NilValue); nextOk && !k.IsNil() && scanned < maxTelemetryScan; k, v, nextOk = mc.Next(k) {
			scanned++
			cname, okName := k.TryString()
			if !okName {
				continue
			}
			if cm, okCM := v.TryTable(); okCM {
				if role, okRole := tblGet(cm, "role").TryString(); okRole && role != "" {
					creepRoles[cname] = role
				}
			}
		}
	}
}

func (sum *BotSummary) readRaidIntel(memTbl *rt.Table) {
	// Pull global raid / scout fields (used by Raider bot).
	if rtStr, ok := tblGet(memTbl, "raidTarget").TryString(); ok {
		sum.RaidTarget = rtStr
	}
	if raVal := tblGet(memTbl, "raidActive"); raVal.Type() == rt.BoolType {
		sum.RaidActive = raVal.AsBool()
	}
	if sr, ok := tblGet(memTbl, "scoutedRooms").TryTable(); ok {
		scanned := 0
		for k, _, nextOk := sr.Next(rt.NilValue); nextOk && !k.IsNil() && scanned < maxTelemetryScan; k, _, nextOk = sr.Next(k) {
			scanned++
			if rName, okStr := k.TryString(); okStr {
				sum.ScoutedRooms = append(sum.ScoutedRooms, rName)
			}
		}
		sort.Strings(sum.ScoutedRooms)
	}
}

func (sum *BotSummary) readDesiredRoles(rm *rt.Table) {
	if dr, ok := tblGet(rm, "desiredRoles").TryTable(); ok {
		scanned := 0
		for k, v, nextOk := dr.Next(rt.NilValue); nextOk && !k.IsNil() && scanned < maxTelemetryScan; k, v, nextOk = dr.Next(k) {
			scanned++
			role, okRole := k.TryString()
			if !okRole {
				continue
			}
			if iv, okInt := asInt(v); okInt {
				sum.DesiredRoles[role] = iv
			}
		}
	}
}

func (sum *BotSummary) readRoomMemory(memTbl *rt.Table, bestRoom string) {
	if memTbl != nil && bestRoom != "" {
		if mRooms, ok := tblGet(memTbl, "rooms").TryTable(); ok {
			if rm, ok := tblGet(mRooms, bestRoom).TryTable(); ok {
				sum.WaveLaunches, _ = asInt(tblGet(rm, "waveLaunches"))
				sum.HarvesterShortfalls, _ = asInt(tblGet(rm, "harvesterShortfalls"))
				if ns, ok := tblGet(rm, "nextSpawn").TryString(); ok && ns != "" {
					sum.NextSpawn = ns
					sum.NextSpawnHave, _ = asInt(tblGet(rm, "nextSpawnHave"))
					sum.NextSpawnNeed, _ = asInt(tblGet(rm, "nextSpawnNeed"))
				}
				sum.readDesiredRoles(rm)

				if th, ok := tblGet(rm, "threat").TryTable(); ok {
					if lv, okInt := asInt(tblGet(th, "level")); okInt {
						sum.ThreatLevel = lv
					}
				}
				for _, goal := range []string{"remote", "remote2", "remote3"} {
					if room := goalTarget(rm, goal); room != "" {
						sum.RemoteRooms = append(sum.RemoteRooms, room)
					}
				}
				sum.PlanSummary = summarizeRoomPlanTable(rm)
			}
		}
	}
}

func (sum *BotSummary) scanRoom(room *engine.Room, userID string, creepRoles map[string]string, spawningLabel *string) (bool, int, int, int, int) {
	roomHasSpawn := false
	roomRCL := -1
	roomAvail := 0
	roomCap := 0
	roomHostiles := 0
	for _, e := range room.Entities {
		if e.Type == engine.TypeCreep && e.User != "" && e.User != userID {
			roomHostiles++
		}
		if e.User != userID {
			continue
		}
		switch e.Type {
		case engine.TypeCreep:
			sum.CreepCount++
			role := creepRoles[e.Name]
			if role == "" {
				role = "creep"
			}
			sum.RoleCounts[role]++
		case engine.StructureSpawn:
			roomHasSpawn = true
			roomAvail += e.UsedCapacity(engine.ResourceEnergy)
			roomCap += e.Capacity(engine.ResourceEnergy)
			if e.SpawningInfo != nil && e.SpawningInfo.Name != "" {
				role := creepRoles[e.SpawningInfo.Name]
				if role != "" {
					*spawningLabel = "spawning " + role
				} else {
					*spawningLabel = "spawning " + e.SpawningInfo.Name
				}
			}
		case engine.StructureExtension:
			roomAvail += e.UsedCapacity(engine.ResourceEnergy)
			roomCap += e.Capacity(engine.ResourceEnergy)
		case engine.StructureController:
			roomRCL = e.Level
		}
	}
	return roomHasSpawn, roomRCL, roomAvail, roomCap, roomHostiles
}

// goalTarget is the target of a colony's goal (bots/shared/goals.lua), or "" when it has none.
func goalTarget(roomMemory *rt.Table, name string) string {
	goals, ok := tblGet(roomMemory, "goals").TryTable()
	if !ok {
		return ""
	}
	goal, ok := tblGet(goals, name).TryTable()
	if !ok {
		return ""
	}
	target, _ := tblGet(goal, "target").TryString()
	return target
}
