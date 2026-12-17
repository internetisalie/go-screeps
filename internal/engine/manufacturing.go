package engine

import (
	"maps"
	"slices"
	"strings"
)

// Manufacturing: what each player's factories, labs and deposits make, and why one stands idle.
// The counters (Entity.Made, Used, HarvestedBy) are kept as the engine runs; Producers reads
// them with each producer's state after the last tick, for the viewer's Manufacturing page.

// addCount adds n to (*m)[key], making the map on first use.
func addCount(m *map[string]int, key string, n int) {
	if *m == nil {
		*m = map[string]int{}
	}
	(*m)[key] += n
}

// ProducerState is what a producer did on the last tick.
type ProducerState uint8

const (
	// ProducerWorking is a factory or lab cooling down from a run, or a deposit with one of the
	// player's harvesters at it.
	ProducerWorking ProducerState = iota
	// ProducerNoInput is a factory short of a component other than energy for its product, or
	// labs whose product's reagents are not in labs in range.
	ProducerNoInput
	// ProducerNoEnergy is a factory short of energy alone.
	ProducerNoEnergy
	// ProducerOutputFull is a factory or lab with no room for another run's product.
	ProducerOutputFull
	// ProducerInactive is a structure beyond its controller's allowance.
	ProducerInactive
	// ProducerNotRun is a producer that could run but that its bot did not run, or that has
	// never run.
	ProducerNotRun
	// ProducerUnworked is a deposit with none of the player's harvesters at it.
	ProducerUnworked
	// ProducerStates is how many states there are.
	ProducerStates
)

var producerStateNames = [ProducerStates]string{"working", "no input", "no energy", "output full", "inactive", "not run", "no harvester"}

func (s ProducerState) String() string {
	if s < ProducerStates {
		return producerStateNames[s]
	}
	return "unknown"
}

// The kinds of producer.
const (
	ProducerFactory = "factory"
	ProducerLabs    = "labs"
	ProducerDeposit = "deposit"
)

// ProducerStatus is one producer of a player's after the last tick: a factory, the labs of a room
// together, or a deposit the player's creeps have harvested.
type ProducerStatus struct {
	Key    string // the factory's or deposit's ID, or "labs:" and the room
	Kind   string // ProducerFactory, ProducerLabs or ProducerDeposit
	Room   string
	Making string // the product last made, or the deposit's resource; "" before the first
	Labs   int    // the room's labs, for ProducerLabs
	Crew   int    // the player's creeps with a working WORK part beside a ProducerDeposit
	State  ProducerState
	// Made is the units made of each product since the producer was built (for a deposit, the
	// player's harvest), Used the units used of each input; copies, when Producers is asked.
	Made, Used map[string]int
}

// Producers are user's producers after the last tick, by kind (factories, labs, deposits) and
// room; with counts, each with copies of its counters.
func (w *World) Producers(user string, counts bool) []ProducerStatus {
	w.RLock()
	defer w.RUnlock()
	now := w.GameTime - 1 // the tick last run, as the processors see it
	var out []ProducerStatus
	for _, room := range w.Rooms {
		ctrl := room.FindController()
		if ctrl != nil && ctrl.User == user {
			out = append(out, roomProducers(room, user, now, counts)...)
		}
		for _, e := range room.Entities {
			if e.Type == TypeDeposit && e.HarvestedBy[user] > 0 {
				out = append(out, depositStatus(room, e, user, counts))
			}
		}
	}
	rank := map[string]int{ProducerFactory: 0, ProducerLabs: 1, ProducerDeposit: 2}
	slices.SortFunc(out, func(a, b ProducerStatus) int {
		if d := rank[a.Kind] - rank[b.Kind]; d != 0 {
			return d
		}
		return strings.Compare(a.Room+a.Key, b.Room+b.Key)
	})
	return out
}

// roomProducers are an owned room's factories and, together, its labs.
func roomProducers(room *Room, user string, now int64, counts bool) []ProducerStatus {
	var out []ProducerStatus
	var labs []*Entity
	for _, e := range room.Entities {
		if e.User != user {
			continue
		}
		switch e.Type {
		case StructureFactory:
			st := ProducerStatus{Key: e.ID, Kind: ProducerFactory, Room: room.Name, Making: e.LabProduct, State: factoryState(room, e, now)}
			if counts {
				st.Made, st.Used = maps.Clone(e.Made), maps.Clone(e.Used)
			}
			out = append(out, st)
		case StructureLab:
			labs = append(labs, e)
		}
	}
	if len(labs) == 0 {
		return out
	}
	slices.SortFunc(labs, func(a, b *Entity) int { return strings.Compare(a.ID, b.ID) })
	st := ProducerStatus{
		Key: "labs:" + room.Name, Kind: ProducerLabs, Room: room.Name, Labs: len(labs),
		Making: labsMaking(labs), State: labsState(room, labs, now),
	}
	if counts {
		st.Made, st.Used = map[string]int{}, map[string]int{}
		for _, l := range labs {
			for k, v := range l.Made {
				st.Made[k] += v
			}
			for k, v := range l.Used {
				st.Used[k] += v
			}
		}
	}
	return append(out, st)
}

// factoryState is a factory's state after the tick now: working while it cools down from a run;
// else why its last product cannot run again, or not run when it could.
func factoryState(room *Room, f *Entity, now int64) ProducerState {
	if f.CooldownTime > now {
		return ProducerWorking
	}
	if !structureActive(room, f) {
		return ProducerInactive
	}
	recipe, ok := Commodities[f.LabProduct]
	if !ok {
		return ProducerNotRun
	}
	switch produceStoreCode(f, recipe, now) {
	case ErrNotEnoughResources:
		for res, n := range recipe.Components {
			if res != ResourceEnergy && f.Store[res] < n {
				return ProducerNoInput
			}
		}
		return ProducerNoEnergy
	case ErrFull:
		return ProducerOutputFull
	}
	return ProducerNotRun
}

// labsMaking is the product most of a room's labs last made, the first by name on a tie.
func labsMaking(labs []*Entity) string {
	n := map[string]int{}
	for _, l := range labs {
		if l.LabProduct != "" {
			n[l.LabProduct]++
		}
	}
	best := ""
	for _, p := range slices.Sorted(maps.Keys(n)) {
		if n[p] > n[best] {
			best = p
		}
	}
	return best
}

// labsState is a room's labs' state after the tick now: working while a lab that reacts cools
// down; else not run when one could react again, no input when one lacks its reagents in range,
// output full when every one is full.
func labsState(room *Room, labs []*Entity, now int64) ProducerState {
	var outputs []*Entity
	for _, l := range labs {
		if l.LabProduct == "" {
			continue
		}
		if l.CooldownTime > now {
			return ProducerWorking
		}
		outputs = append(outputs, l)
	}
	if len(outputs) == 0 {
		return ProducerNotRun
	}
	state := ProducerOutputFull
	for _, l := range outputs {
		switch {
		case !structureActive(room, l):
			if state == ProducerOutputFull {
				state = ProducerInactive
			}
		case labMineralAmount(l)+LabReactionAmount > LabMineralCapacity:
		case !reagentsInRange(l, labs, l.LabProduct):
			state = ProducerNoInput
		default:
			return ProducerNotRun
		}
	}
	return state
}

// reagentsInRange reports whether two labs in range of lab hold a run's worth of each reagent
// of product.
func reagentsInRange(lab *Entity, labs []*Entity, product string) bool {
	holds := func(res string) bool {
		for _, o := range labs {
			if o != lab && labInRange(lab, o) && o.LabMineral() == res && labMineralAmount(o) >= LabReactionAmount {
				return true
			}
		}
		return false
	}
	for _, v := range ReactionVariants(product) {
		if holds(v[0]) && holds(v[1]) {
			return true
		}
	}
	return false
}

// depositStatus is a deposit as one player's producer: working while one of the player's
// creeps with a WORK part stands beside it.
func depositStatus(room *Room, d *Entity, user string, counts bool) ProducerStatus {
	st := ProducerStatus{Key: d.ID, Kind: ProducerDeposit, Room: room.Name, Making: d.DepositType, State: ProducerUnworked}
	for _, c := range room.Entities {
		if c.Type == TypeCreep && c.User == user && ChebyshevDist(c.X, c.Y, d.X, d.Y) <= 1 && c.CountActiveParts(PartWork) > 0 {
			st.State = ProducerWorking
			st.Crew++
		}
	}
	if counts {
		st.Made = map[string]int{d.DepositType: d.HarvestedBy[user]}
	}
	return st
}
