package engine

// TypeRuin is what a structure destroyed by damage leaves (structures/_destroy.js).
const TypeRuin = "ruin"

// RuinDecay is RUIN_DECAY; RuinDecayStructures holds the types that decay sooner.
const RuinDecay = 500

var RuinDecayStructures = map[string]int64{"powerBank": 10}

// RuinInfo is the structure a ruin was.
type RuinInfo struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	HitsMax int    `json:"hitsMax"`
	User    string `json:"user,omitempty"`
}

func cloneRuinInfo(r *RuinInfo) *RuinInfo {
	if r == nil {
		return nil
	}
	c := *r
	return &c
}

// destroyStructure follows structures/_destroy.js for a structure damage destroyed: it leaves
// a ruin holding its store, then goes. Decay and collapse remove structures without one.
func destroyStructure(w *World, room *Room, e *Entity) {
	if e.Type == StructureInvaderCore {
		destroyInvaderCore(w, room, e)
	}
	leaveRuin(w, room, e)
	removeDestroyedStructure(w, room, e, e.ID)
}

// leaveRuin puts a ruin holding e's store on its tile, as structures/_destroy.js does.
func leaveRuin(w *World, room *Room, e *Entity) {
	now := w.GameTime - 1
	decay := RuinDecayStructures[e.Type]
	if decay == 0 {
		decay = RuinDecay
	}
	ruin := &Entity{
		Type:        TypeRuin,
		Room:        room.Name,
		X:           e.X,
		Y:           e.Y,
		User:        e.User,
		Ruin:        &RuinInfo{ID: e.ID, Type: e.Type, HitsMax: e.HitsMax, User: e.User},
		DestroyTime: now,
		DecayTime:   max(now+decay, e.EffectEnd(EffectCollapseTimer)),
		Store:       cloneIntMap(e.Store),
	}
	ruin.ID = w.nextEntityID("ruin")
	room.Entities[ruin.ID] = ruin
	e.Store = nil
}

// tickRuin follows ruins/tick.js: at its decay time a ruin drops what it holds.
func tickRuin(e *Entity, w *World, id string, room *Room) {
	if e.DecayTime == 0 || w.GameTime >= e.DecayTime {
		for _, res := range sortedStoreKeys(e.Store) {
			if amt := e.Store[res]; amt > 0 {
				dropResource(w, room, e.X, e.Y, res, amt)
			}
		}
		delete(room.Entities, id)
	}
}
