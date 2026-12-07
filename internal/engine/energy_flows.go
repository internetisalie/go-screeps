package engine

// Energy flow kinds: where a tick's energy came from and went.
const (
	// FlowHarvest is energy taken from a source, into a creep or onto the
	// ground or container under it.
	FlowHarvest = "harvest"
	// FlowMove is energy put into a store, a link or the ground: To is where
	// it went, and From where the creep that carried it got it.
	FlowMove    = "move"
	FlowUpgrade = "upgrade"
	FlowBuild   = "build"
	FlowRepair  = "repair"
	// FlowSpawn is energy spent spawning or renewing a creep; From and To are
	// the spawn.
	FlowSpawn = "spawn"
	// FlowTower is energy a tower spent attacking, healing or repairing.
	FlowTower = "tower"
)

// EndExit is the type of a flow's start where a creep carried its energy in
// from another room: the tile it entered on.
const EndExit = "exit"

// FlowEnd is where energy left or arrived: a tile, and the type of what was
// there (a structure type, TypeSource, TypeResource for the ground, EndExit
// for the edge energy came in at, or TypeCreep for a creep whose energy came
// from nowhere known).
type FlowEnd struct {
	X, Y int
	Type string
}

// EnergyFlow is energy that moved in a room in a tick.
type EnergyFlow struct {
	Room     string
	Kind     string
	From, To FlowEnd
	Amount   int
}

// EnergyFlows are the energy flows of the last tick, in every room.
func (w *World) EnergyFlows() []EnergyFlow {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return append([]EnergyFlow(nil), w.flows...)
}

// endOf is e's tile and type.
func endOf(e *Entity) FlowEnd { return FlowEnd{X: e.X, Y: e.Y, Type: e.Type} }

// groundEnd is where energy dropped on (x, y) lands: the container there, or
// the ground.
func groundEnd(room *Room, x, y int) FlowEnd {
	for _, e := range room.Entities {
		if e.Type == StructureContainer && e.X == x && e.Y == y && e.Hits > 0 {
			return endOf(e)
		}
	}
	return FlowEnd{X: x, Y: y, Type: TypeResource}
}

// carried is where the energy creep holds came from: the source, store or
// ground it last took energy from, or the creep itself when unknown.
func carried(creep *Entity) FlowEnd {
	if creep.energyFrom.Type != "" {
		return creep.energyFrom
	}
	return endOf(creep)
}

// noteFlow records amount energy of kind moving in room from one end to the
// other this tick.
func (w *World) noteFlow(room, kind string, from, to FlowEnd, amount int) {
	if amount > 0 {
		w.flows = append(w.flows, EnergyFlow{Room: room, Kind: kind, From: from, To: to, Amount: amount})
	}
}
