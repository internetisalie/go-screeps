package engine

import (
	"fmt"
	"math"
	"strconv"
)

// Deposits (deposits/tick.js, creeps/harvest.js, backend/lib/cronjobs.js genDeposits): a
// resource in a highway room that any creep with WORK can harvest, slower the more it gives,
// and that goes when no one has harvested it for DepositDecayTime ticks.

const TypeDeposit = "deposit"

const (
	HarvestDepositPower    = 1
	DepositExhaustMultiply = 0.001
	DepositExhaustPow      = 1.2
	DepositDecayTime       = 50000
	// DepositGenInterval is how often sectors short of deposits get one. The reference cron runs
	// genDeposits every five minutes of wall time; this engine counts ticks, as strongholds do.
	DepositGenInterval = 300
)

// DepositTypes are the four deposit resources, in the reference's order.
var DepositTypes = []string{ResourceSilicon, ResourceMetal, ResourceBiomass, ResourceMist}

// RoomDepositType is the deposit a highway room gets, "" for any other room. The reference's
// default map, one sector, sets one for each of its 40 highway rooms; this repeats its layout
// everywhere. On a line where x ends in 0 the type follows y: silicon, metal, biomass, mist in
// turn from y 0. On the other lines, where y ends in 0, it is biomass when y ends in 10 of 20,
// and silicon and biomass in turn by x when y ends in 0 of 20.
func RoomDepositType(name string) string {
	x, y, ok := roomNameNumbers(name)
	if !ok {
		return ""
	}
	switch {
	case x%10 == 0:
		return []string{ResourceSilicon, ResourceMetal, ResourceBiomass, ResourceMist}[y%4]
	case y%20 == 10:
		return ResourceBiomass
	case y%20 == 0:
		if x%2 == 0 {
			return ResourceSilicon
		}
		return ResourceBiomass
	}
	return ""
}

// roomNameNumbers is the two numbers in a room name: 9 and 7 for W9N7.
func roomNameNumbers(name string) (x, y int, ok bool) {
	ew, ewNum, ns, nsNum, ok := splitRoomName(name)
	_, _ = ew, ns
	return ewNum, nsNum, ok
}

// splitRoomName splits W9N7 into W, 9, N, 7.
func splitRoomName(name string) (ew byte, x int, ns byte, y int, ok bool) {
	if len(name) < 4 || (name[0] != 'W' && name[0] != 'E') {
		return 0, 0, 0, 0, false
	}
	i := 1
	for i < len(name) && name[i] >= '0' && name[i] <= '9' {
		i++
	}
	if i == 1 || i >= len(name)-1 || (name[i] != 'N' && name[i] != 'S') {
		return 0, 0, 0, 0, false
	}
	x, err1 := strconv.Atoi(name[1:i])
	y, err2 := strconv.Atoi(name[i+1:])
	if err1 != nil || err2 != nil {
		return 0, 0, 0, 0, false
	}
	return name[0], x, name[i], y, true
}

// depositCooldown is the cooldown a deposit takes after giving harvested in all (lastCooldown).
func depositCooldown(harvested int) int {
	return DepositCooldown(harvested)
}

// DepositCooldown is the cooldown a deposit harvested this much in all takes:
// ceil(DEPOSIT_EXHAUST_MULTIPLY × harvested^DEPOSIT_EXHAUST_POW), the Lua lastCooldown.
func DepositCooldown(harvested int) int {
	return int(math.Ceil(DepositExhaustMultiply * math.Pow(float64(harvested), DepositExhaustPow)))
}

// harvestDeposit is creeps/harvest.js's deposit branch. The reference's gameTime is GameTime-1.
func harvestDeposit(w *World, room *Room, actor, target *Entity) {
	now := w.GameTime - 1
	if target.CooldownTime > now {
		return
	}
	amt := bodyPower(actor.Body, PartWork, "harvest", HarvestDepositPower)
	if o := w.output[actor.User]; o != nil {
		o.DepositsHarvested += int64(amt)
	}
	stored := actor.AddStore(target.DepositType, amt)
	if stored > 0 {
		w.noteFlow(room.Name, FlowHarvest, target.DepositType, endOf(target), endOf(actor), stored)
	}
	if overflow := amt - stored; overflow > 0 {
		w.noteFlow(room.Name, FlowHarvest, target.DepositType, endOf(target), groundEnd(room, actor.X, actor.Y), overflow)
		dropResource(w, room, actor.X, actor.Y, target.DepositType, overflow)
	}
	actor.SetAction("harvest", target.X, target.Y)
	target.Harvested += amt
	addCount(&target.HarvestedBy, actor.User, amt)
	if cd := depositCooldown(target.Harvested); cd > 1 {
		target.depositCooldown = cd
	}
	target.DecayTime = DepositDecayTime + now
}

// tickDeposit is deposits/tick.js: a harvest's cooldown starts, and a deposit past its decay
// time goes.
func tickDeposit(e *Entity, w *World, id string, room *Room) {
	now := w.GameTime - 1
	if e.depositCooldown > 0 {
		e.CooldownTime = now + int64(e.depositCooldown)
		e.depositCooldown = 0
	}
	if e.DecayTime != 0 && now > e.DecayTime {
		delete(room.Entities, id)
	}
}

// depositRandom draws genDeposits' random numbers from a hash of its sector and tick, so replays
// repeat.
type depositRandom struct {
	key  string
	tick int64
	n    int
}

func (r *depositRandom) next() float64 {
	r.n++
	return mineralRandom("deposits:"+r.key, r.tick, r.n)
}

// genDepositsLocked is genDeposits: every DepositGenInterval ticks, each sector whose deposits
// give less than 2.5 a tick between them gets one in an edge room holding none. As in the
// reference, a sector with no edge room for one ends the run for the sectors after it.
func (w *World) genDepositsLocked(roomNames []string) {
	if w.GameTime%DepositGenInterval != 0 {
		return
	}
	var deposits []*Entity
	for _, name := range roomNames {
		for _, e := range w.Rooms[name].Entities {
			if e.Type == TypeDeposit {
				deposits = append(deposits, e)
			}
		}
	}
	for _, centre := range roomNames {
		ew, cx, ns, cy, ok := splitRoomName(centre)
		if !ok || cx%10 != 5 || cy%10 != 5 {
			continue
		}
		if !w.genSectorDeposit(roomNames, deposits, centre, sectorEdgeRooms(ew, cx/10, ns, cy/10)) {
			return
		}
	}
}

// genSectorDeposit is one sector's turn in genDeposits: false when the sector has no edge room
// free for a deposit, which ends the run.
func (w *World) genSectorDeposit(roomNames []string, deposits []*Entity, centre string, edges map[string]bool) bool {
	cwx, cwy, _ := ParseRoomCoords(centre)
	ccx, ccy := 24+50*cwx, 24+50*cwy
	throughput := 0.0
	busy := map[string]bool{}
	for _, d := range deposits {
		wx, wy, _ := ParseRoomCoords(d.Room)
		if !edges[d.Room] || abs(50*wx+d.X-ccx) >= 250 || abs(50*wy+d.Y-ccy) >= 250 {
			continue
		}
		throughput += 20 / math.Max(1, DepositExhaustMultiply*math.Pow(float64(d.Harvested), DepositExhaustPow))
		busy[d.Room] = true
	}
	if throughput >= 2.5 {
		return true
	}
	var free []string
	edgeRooms := 0
	for _, name := range roomNames {
		if edges[name] && w.HighwayRooms && RoomDepositType(name) != "" {
			edgeRooms++
			if !busy[name] {
				free = append(free, name)
			}
		}
	}
	if edgeRooms == 0 || len(free) == 0 {
		return false
	}
	rnd := &depositRandom{key: centre, tick: w.GameTime}
	room := w.Rooms[free[min(int(rnd.next()*float64(len(free))), len(free)-1)]]
	if x, y, found := depositSpot(room, rnd); found {
		id := w.nextEntityID("deposit")
		room.Entities[id] = &Entity{
			ID: id, Type: TypeDeposit, Room: room.Name, X: x, Y: y,
			DepositType: RoomDepositType(room.Name), DecayTime: DepositDecayTime + w.GameTime - 1,
		}
	}
	return true
}

// sectorEdgeRooms is getSectorEdges: the rooms on the four highways round the sector whose centre
// is ew(10xx+5)ns(10yy+5).
func sectorEdgeRooms(ew byte, xx int, ns byte, yy int) map[string]bool {
	name := func(x, y int) string { return fmt.Sprintf("%c%d%c%d", ew, x, ns, y) }
	out := map[string]bool{}
	for i := 0; i <= 10; i++ {
		out[name(10*xx+i, 10*yy)] = true
		out[name(10*xx+10, 10*yy+i)] = true
		out[name(10*xx, 10*yy+i)] = true
		out[name(10*xx+i, 10*yy+10)] = true
	}
	return out
}

// depositSpot is genDeposits' search for a place: a wall tile at 5 to 44 with open ground beside
// it and no object within 2, in at most 1000 tries.
func depositSpot(room *Room, rnd *depositRandom) (x, y int, ok bool) {
	for range 1000 {
		x = int(rnd.next()*40 + 5)
		y = int(rnd.next()*40 + 5)
		if room.TerrainAt(x, y)&TerrainMaskWall == 0 {
			continue
		}
		open := false
		for dx := -1; dx <= 1; dx++ {
			for dy := -1; dy <= 1; dy++ {
				open = open || room.TerrainAt(x+dx, y+dy)&TerrainMaskWall == 0
			}
		}
		if !open {
			continue
		}
		near := false
		for _, e := range room.Entities {
			near = near || (abs(e.X-x) <= 2 && abs(e.Y-y) <= 2)
		}
		if !near {
			return x, y, true
		}
	}
	return 0, 0, false
}
