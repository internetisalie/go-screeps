package engine

// Flow kinds: where a tick's energy, minerals and compounds came from and went.
const (
	// FlowHarvest is energy taken from a source, or a mineral from a mineral,
	// into a creep or onto the ground or container under it.
	FlowHarvest = "harvest"
	// FlowMove is a resource put into a store, a link or the ground: To is
	// where it went, and From where the creep that carried it got it.
	FlowMove    = "move"
	FlowUpgrade = "upgrade"
	FlowBuild   = "build"
	FlowRepair  = "repair"
	// FlowSpawn is energy spent spawning or renewing a creep; From and To are
	// the spawn.
	FlowSpawn = "spawn"
	// FlowTower is energy a tower spent attacking, healing or repairing.
	FlowTower = "tower"
	// FlowReact is a reagent a reaction used, From the lab that held it To
	// the lab that reacted; for a reverse reaction, the compound split, From
	// and To its lab.
	FlowReact = "react"
	// FlowProduce is what a reaction made, From the lab that reacted To the
	// lab that took it (the same lab for a reaction).
	FlowProduce = "produce"
	// FlowBoost is a mineral and the energy a lab spent boosting a creep,
	// From the lab To the creep.
	FlowBoost = "boost"
	// FlowBuy and FlowSell are a deal's resource into and out of a terminal,
	// FlowReceive and FlowSend a terminal send's; From and To are the
	// terminal. FlowTerminal is the energy a terminal paid to deal or send.
	FlowBuy      = "buy"
	FlowSell     = "sell"
	FlowReceive  = "receive"
	FlowSend     = "send"
	FlowTerminal = "terminal"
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

// EnergyFlow is a resource that moved in a room in a tick: energy, a mineral
// or a compound (Resource, "" for energy).
type EnergyFlow struct {
	Room     string
	Kind     string
	Resource string
	From, To FlowEnd
	Amount   int
}

// ResourceType is the flow's resource: Resource, or energy when that is "".
func (f EnergyFlow) ResourceType() string {
	if f.Resource == "" {
		return ResourceEnergy
	}
	return f.Resource
}

// EnergyFlows are the resource flows of the last tick, in every room.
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

// carried is where the res creep holds came from: the source, mineral, store
// or ground it last took it from, or the creep itself when unknown. A creep
// remembers where it got its energy and, apart, its last other resource.
func carried(creep *Entity, res string) FlowEnd {
	from := creep.energyFrom
	if res != ResourceEnergy {
		from = creep.mineralFrom
	}
	if from.Type != "" {
		return from
	}
	return endOf(creep)
}

// noteCarried records that creep got res from from.
func noteCarried(creep *Entity, res string, from FlowEnd) {
	if res == ResourceEnergy {
		creep.energyFrom = from
	} else {
		creep.mineralFrom = from
	}
}

// noteFlow records amount of res, of kind, moving in room from one end to the
// other this tick.
func (w *World) noteFlow(room, kind, res string, from, to FlowEnd, amount int) {
	if amount > 0 {
		w.flows = append(w.flows, EnergyFlow{Room: room, Kind: kind, Resource: res, From: from, To: to, Amount: amount})
	}
}
