package engine

import "math"

// Power banks (backend/lib/cronjobs.js genPowerBanks, processor/intents/_damage.js,
// processor.js): an unowned structure in a highway room holding power, which strikes back at
// whatever damages it and goes when its time is up.

// ResourcePower is RESOURCE_POWER.
const ResourcePower = "power"

const (
	PowerBankHits         = 2000000
	PowerBankCapacityMax  = 5000
	PowerBankCapacityMin  = 500
	PowerBankCapacityCrit = 0.3
	PowerBankDecay        = 5000
	PowerBankRespawnTime  = 50000
	// PowerBankHitBack is the share of the damage a bank takes that it returns to the attacker.
	PowerBankHitBack = 0.5
	// PowerBankGenInterval is how often genPowerBanks runs. The reference cron runs it every five
	// minutes of wall time; this engine counts ticks, as it does for deposits.
	PowerBankGenInterval = 300
)

// genPowerBanksLocked is genPowerBanks: each highway room is given a respawn time the first time
// the run sees it, and a bank once that time has passed, after which it is given the next.
func (w *World) genPowerBanksLocked(roomNames []string) {
	if w.GameTime%PowerBankGenInterval != 0 || !w.HighwayRooms {
		return
	}
	now := w.GameTime - 1
	for _, name := range roomNames {
		room := w.Rooms[name]
		if room == nil || !IsHighwayRoom(name) {
			continue
		}
		rnd := &powerBankRandom{room: name, tick: now}
		respawn := int64(math.Round(rnd.next()*PowerBankRespawnTime/2 + PowerBankRespawnTime*0.75))
		if room.PowerBankTime == 0 {
			room.PowerBankTime = now + respawn
			continue
		}
		if now < room.PowerBankTime {
			continue
		}
		room.PowerBankTime = now + respawn
		x, y, ok := powerBankSpot(room, rnd)
		if !ok {
			continue
		}
		power := int(rnd.next()*(PowerBankCapacityMax-PowerBankCapacityMin) + PowerBankCapacityMin)
		if rnd.next() < PowerBankCapacityCrit {
			power += PowerBankCapacityMax
		}
		w.addPowerBank(room, x, y, power, now+PowerBankDecay)
	}
}

func (w *World) addPowerBank(room *Room, x, y, power int, decayTime int64) string {
	id := w.nextEntityID("powerBank")
	room.Entities[id] = &Entity{
		ID: id, Type: StructurePowerBank, Room: room.Name, X: x, Y: y,
		Hits: PowerBankHits, HitsMax: PowerBankHits, DecayTime: decayTime,
		Store: map[string]int{ResourcePower: power},
	}
	return id
}

// powerBankRandom draws genPowerBanks' random numbers from a hash of its room and tick, so
// replays repeat.
type powerBankRandom struct {
	room string
	tick int64
	n    int
}

func (r *powerBankRandom) next() float64 {
	r.n++
	return mineralRandom("powerbanks:"+r.room, r.tick, r.n)
}

// powerBankSpot is genPowerBanks' search for a place: a wall tile at 5 to 44 with open ground
// beside it. The reference searches until it finds one; this stops after 1000 tries.
func powerBankSpot(room *Room, rnd *powerBankRandom) (x, y int, ok bool) {
	for range 1000 {
		x = int(rnd.next()*40 + 5)
		y = int(rnd.next()*40 + 5)
		if room.TerrainAt(x, y)&TerrainMaskWall == 0 {
			continue
		}
		for dx := -1; dx <= 1; dx++ {
			for dy := -1; dy <= 1; dy++ {
				if room.TerrainAt(x+dx, y+dy)&TerrainMaskWall == 0 {
					return x, y, true
				}
			}
		}
	}
	return 0, 0, false
}

// tickPowerBank is processor.js's removal of a bank on the tick before its decay time. The
// reference's gameTime is GameTime-1.
func tickPowerBank(e *Entity, w *World, id string, room *Room) {
	if w.GameTime-1 >= e.DecayTime-1 {
		delete(room.Entities, id)
	}
}

// powerBankHitBack is _damage.js's attackBackPower for a bank: the attacker takes half the
// damage it dealt, unless it owns the room and its safe mode is on.
func powerBankHitBack(w *World, room *Room, actor, target *Entity, dmg int, deltas *combatDeltas) {
	if target.Type != StructurePowerBank || dmg <= 0 {
		return
	}
	if ctrl := room.FindController(); ctrl != nil && ctrl.User == actor.User && ctrl.SafeMode > w.GameTime {
		return
	}
	deltas.addHalfDamage(actor, dmg)
	room.logEvent(EventAttack, target.ID, map[string]any{
		"targetId": actor.ID, "damage": float64(dmg) * PowerBankHitBack, "attackType": EventAttackTypeHitBack,
	})
}
