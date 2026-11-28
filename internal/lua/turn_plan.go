package lua

import (
	"time"

	rt "github.com/arnodel/golua/runtime"

	"go-screeps/internal/engine"
)

// A bot may opt in to a short lease on its revalidatable orders. Lua owns
// policy and durable orders; this disposable executor avoids rebuilding an
// identical object graph just to submit them again. No spawn, construction,
// claim, safe-mode or raw directional move is ever replayed.
type turnPlan struct {
	horizon int64
	world   *engine.World
	last    int64
	actions []engine.CreepAction
	// Last successful supply and delivery endpoints from the bot's policy.
	pairs   map[string]energyPair
	towers  []engine.TowerAction
	moves   []plannedMove
	wake    bool
	cursor  int
	threats map[string]int
}

type plannedMove struct {
	id, room, target string
	x, y, rng, reuse int
	hasRange         bool
	opts             engine.PathOpts
	retry            int64
}

type energyPair struct {
	supply, sink engine.CreepAction
	seen         int64
}

func (p *turnPlan) rememberEnergy(a engine.CreepAction, now int64) {
	var id string
	var supply bool
	switch r := a.(type) {
	case engine.HarvestRequest:
		id, supply = r.ActorID, true
	case engine.WithdrawRequest:
		id, supply = r.ActorID, true
	case engine.TransferRequest:
		id = r.ActorID
	case engine.UpgradeControllerRequest:
		id = r.ActorID
	case engine.BuildRequest:
		id = r.ActorID
	default:
		return
	}
	if p.pairs == nil {
		p.pairs = map[string]energyPair{}
	}
	v := p.pairs[id]
	if supply {
		v.supply = a
	} else {
		v.sink = a
	}
	v.seen = now
	p.pairs[id] = v
}

func (p *turnPlan) alternative(a engine.CreepAction, code int) engine.CreepAction {
	switch r := a.(type) {
	case engine.UpgradeControllerRequest:
		if code == engine.ErrNotEnoughResources {
			return p.pairs[r.ActorID].supply
		}
	case engine.BuildRequest:
		if code == engine.ErrNotEnoughResources {
			return p.pairs[r.ActorID].supply
		}
	case engine.TransferRequest:
		if code == engine.ErrNotEnoughResources {
			return p.pairs[r.ActorID].supply
		}
	case engine.WithdrawRequest:
		if code == engine.ErrFull {
			return p.pairs[r.ActorID].sink
		}
	}
	return nil
}

func (p *turnPlan) reset() {
	p.horizon = 0
	p.actions = p.actions[:0]
	p.towers = p.towers[:0]
	p.moves = p.moves[:0]
	p.wake = false
}

func (p *turnPlan) routeBudget(opts *engine.PathOpts, reuse int) int {
	if p.horizon == 0 {
		return reuse
	}
	if opts.MaxOps == 0 || opts.MaxOps > 500 {
		opts.MaxOps = 500
	}
	return max(reuse, 8)
}

func (vm *BotVM) requestContinuations(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	interval := min(6, optInt(c, 0))
	if interval > 0 && vm.tickContext != nil && vm.world != nil && vm.plan.horizon == 0 {
		p := &vm.plan
		p.world = vm.world
		p.world.RLock()
		p.last = p.world.GameTime
		for id, v := range p.pairs {
			if v.seen+50 < p.last || v.seen > p.last {
				delete(p.pairs, id)
			}
		}
		p.horizon = p.last + int64(interval)
		p.threats = map[string]int{}
		for room := range vm.visibleRooms {
			r := p.world.Rooms[room]
			if r != nil {
				if ctrl := r.FindController(); ctrl != nil && ctrl.User == vm.UserID {
					p.threats[room] = hostileCount(r, vm.UserID)
				}
			}
		}
		p.world.RUnlock()
	}
	return c.Next(), nil
}

func hostileCount(r *engine.Room, user string) int {
	n := 0
	for _, e := range r.Entities {
		if e.Type == engine.TypeCreep && e.User != "" && e.User != user {
			n++
		}
	}
	return n
}

func (p *turnPlan) addTarget(r any) {
	if len(p.actions)+len(p.towers) >= 256 {
		p.wake = true
		return
	}
	switch v := r.(type) {
	case engine.ClaimControllerRequest:
		p.wake = true
	case engine.CreepAction:
		p.actions = append(p.actions, v)
	case engine.TowerAction:
		p.towers = append(p.towers, v)
	}
}

func (p *turnPlan) addMove(m plannedMove) {
	if len(p.moves) >= 256 {
		p.wake = true
		return
	}
	p.moves = append(p.moves, m)
}

func (vm *BotVM) queueContinuable(a engine.CreepAction) int {
	code := vm.world.QueueCreepAction(vm.UserID, a)
	if vm.plan.horizon > 0 && (code == engine.OK || code == engine.ErrNotInRange) {
		vm.plan.addTarget(a)
	}
	return code
}

func (p *turnPlan) valid(w *engine.World, user string) bool {
	if p.wake || p.world != w || p.horizon <= p.last || len(p.actions)+len(p.moves)+len(p.towers) == 0 {
		return false
	}
	w.RLock()
	defer w.RUnlock()
	if w.GameTime != p.last+1 {
		return false
	}
	for name, n := range p.threats {
		r := w.Rooms[name]
		if r == nil || hostileCount(r, user) != n {
			return false
		}
	}
	p.last = w.GameTime
	return true
}

func (vm *BotVM) continueTurn(w *engine.World) bool {
	p := &vm.plan
	if !p.valid(w, vm.UserID) {
		return false
	}
	for _, a := range p.actions {
		if code := w.QueueCreepAction(vm.UserID, a); code == engine.OK {
			p.rememberEnergy(a, p.last)
		} else if next := p.alternative(a, code); next != nil {
			w.QueueCreepAction(vm.UserID, next)
		}
	}
	for _, a := range p.towers {
		w.QueueTowerAction(vm.UserID, a)
	}
	for range len(p.moves) {
		if time.Since(vm.tickStart) >= 2*time.Millisecond {
			break
		}
		i := p.cursor % len(p.moves)
		p.cursor = i + 1
		vm.continueMove(w, &p.moves[i])
	}
	return true
}

func (vm *BotVM) continueMove(w *engine.World, m *plannedMove) {
	w.RLock()
	r := w.Rooms[m.room]
	if r == nil {
		w.RUnlock()
		return
	}
	a := r.Entities[m.id]
	if a == nil || a.User != vm.UserID || a.Fatigue > 0 || w.GameTime < m.retry {
		w.RUnlock()
		return
	}
	if m.target != "" {
		target := r.Entities[m.target]
		if target == nil {
			w.RUnlock()
			return
		}
		m.x, m.y = target.X, target.Y
	}
	// The Lua review paid for a route. Follow its verified next step; if
	// traffic interrupts it, try a short local repair rather than repeating
	// a whole-room search on each continuation turn.
	rng := m.rng
	if !m.hasRange && !r.IsWalkableFor(m.x, m.y, vm.UserID, true) {
		rng = 1
	}
	if engine.ChebyshevDist(a.X, a.Y, m.x, m.y) <= rng {
		w.RUnlock()
		return
	}
	key := routeKey{r.Name, engine.Goal{X: m.x, Y: m.y, Range: rng}, m.opts}
	dir := vm.nextRouteStep(a, r, key, m.reuse)
	if dir == 0 {
		dir = vm.repairStep(m, key, a, r, w.GameTime)
	}
	w.RUnlock()
	if dir != 0 {
		w.QueueMove(vm.UserID, engine.MoveRequest{ActorID: m.id, Direction: dir})
	}
}

func (vm *BotVM) repairStep(m *plannedMove, key routeKey, a *engine.Entity, r *engine.Room, now int64) int {
	var dir int
	opts := m.opts
	opts.MaxOps = min(100, opts.MaxOps)
	res := engine.SearchPath(r, a.X, a.Y, []engine.Goal{key.goal}, opts)
	if len(res.Path) > 0 {
		dir = res.Path[0].Direction
		if len(res.Path) > 1 {
			vm.rememberRoute(a.ID, key, m.reuse, res.Path)
		}
	} else {
		m.retry = now + 2
	}
	if vm.MoveTrace != nil {
		vm.MoveTrace(MoveSample{Name: a.Name, Room: r.Name, X: a.X, Y: a.Y, TargetX: m.x, TargetY: m.y, Range: key.goal.Range, Incomplete: res.Incomplete, Steps: len(res.Path)})
	}
	return dir
}
