package behave

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"go-screeps/internal/engine"
)

// IdleConfig says what counts as an idle worker: a creep with WORK or CARRY parts, and no
// part for fighting or claiming, that has done no work for Window ticks.
type IdleConfig struct {
	Window int
}

// DefaultIdleConfig allows a worker 300 ticks between pieces of work: a remote hauler's round
// trip through a neighbour fits, a creep that has lost its job does not.
var DefaultIdleConfig = IdleConfig{Window: 300}

// work is the engine actions that count as a worker doing its job. Being handed energy counts:
// a hauler filled by a miner has worked.
var work = map[string]bool{
	"harvest": true, "build": true, "repair": true, "upgradeController": true, "dismantle": true,
	"transfer": true, "withdraw": true, "pickup": true, "receive": true,
}

// notWorker is the body parts that make a creep something other than a worker.
var notWorker = map[string]bool{
	engine.PartAttack: true, engine.PartRangedAttack: true, engine.PartHeal: true, engine.PartClaim: true,
}

// IdleEpisode is a stretch of at least Window ticks in which a worker did no work. Start is the
// first tick without work, End the last tick seen without work.
type IdleEpisode struct {
	Creep, User string
	Start, End  int64
	Moves       int // tile changes from Start to End
	Tiles       int // distinct tiles stood on
	// Note is what the Describe callback said when the episode reached Window ticks.
	Note string
}

// Ticks is how long the episode lasted.
func (e IdleEpisode) Ticks() int64 { return e.End - e.Start + 1 }

// moving is whether the creep moved while idle on at least one tick in ten.
func (e IdleEpisode) moving() bool { return int64(e.Moves)*10 >= e.Ticks() }

// Travelling is whether the creep kept moving while idle and kept reaching new tiles: four
// moves in five onto a tile it had not stood on in the episode. A long journey is slow, not
// lost.
func (e IdleEpisode) Travelling() bool { return e.moving() && e.Tiles*5 >= e.Moves*4 }

// Wandering is whether the creep kept moving while idle among tiles it had stood on before.
// Waiting with nothing to do can be right; walking in circles that long without working
// rarely is.
func (e IdleEpisode) Wandering() bool { return e.moving() && !e.Travelling() }

// IdleWatcher finds workers that have stopped working. Call Observe after every tick.
type IdleWatcher struct {
	Config IdleConfig
	// Describe, if set, says what a creep is doing. It runs between ticks, outside the world lock.
	Describe func(user, creep string) string

	creeps map[string]*idleTrack
	done   []IdleEpisode
	opened []*idleTrack
}

type idleTrack struct {
	name, user string
	since      int64 // first tick without work
	last       Tile
	moves      int
	tiles      map[Tile]bool
	open       *IdleEpisode
	seen       int64
}

func isWorker(e *engine.Entity) bool {
	worker := false
	for _, p := range e.Body {
		if notWorker[p.Type] {
			return false
		}
		if p.Type == engine.PartWork || p.Type == engine.PartCarry {
			worker = true
		}
	}
	return worker
}

// Observe reads every worker in w after a tick.
func (iw *IdleWatcher) Observe(w *engine.World) {
	if iw.Config == (IdleConfig{}) {
		iw.Config = DefaultIdleConfig
	}
	if iw.creeps == nil {
		iw.creeps = map[string]*idleTrack{}
	}
	w.RLock()
	tick := w.GameTime
	for _, room := range w.Rooms {
		for _, e := range room.Entities {
			if e.Type != engine.TypeCreep || e.Spawning || e.User == "" || !isWorker(e) {
				continue
			}
			tile := Tile{room.Name, e.X, e.Y}
			it := iw.creeps[e.ID]
			if it == nil {
				it = &idleTrack{name: e.Name, user: w.Users[e.User]}
				iw.creeps[e.ID] = it
				it.reset(tick, tile)
			}
			it.seen = tick
			iw.step(it, tick, tile, worked(e))
		}
	}
	for id, it := range iw.creeps {
		if it.seen != tick {
			iw.close(it)
			delete(iw.creeps, id)
		}
	}
	w.RUnlock()
	if iw.Describe != nil {
		for _, it := range iw.opened {
			it.open.Note = iw.Describe(it.user, it.name)
		}
	}
	iw.opened = iw.opened[:0]
}

func worked(e *engine.Entity) bool {
	for a := range e.ActionLog {
		if work[a] {
			return true
		}
	}
	return false
}

func (it *idleTrack) reset(tick int64, tile Tile) {
	it.since, it.last, it.moves = tick, tile, 0
	it.tiles = map[Tile]bool{tile: true}
}

func (iw *IdleWatcher) step(it *idleTrack, tick int64, tile Tile, didWork bool) {
	if didWork {
		iw.close(it)
		it.reset(tick+1, tile)
		return
	}
	if tile != it.last {
		it.moves++
		it.last = tile
		it.tiles[tile] = true
	}
	if tick-it.since+1 < int64(iw.Config.Window) {
		return
	}
	if it.open == nil {
		it.open = &IdleEpisode{Creep: it.name, User: it.user, Start: it.since}
		iw.opened = append(iw.opened, it)
	}
	it.open.End, it.open.Moves, it.open.Tiles = tick, it.moves, len(it.tiles)
}

func (iw *IdleWatcher) close(it *idleTrack) {
	if it.open != nil {
		iw.done = append(iw.done, *it.open)
		it.open = nil
	}
}

// Episodes is every idle episode so far, those still running included, longest first.
func (iw *IdleWatcher) Episodes() []IdleEpisode {
	out := slices.Clone(iw.done)
	for _, it := range iw.creeps {
		if it.open != nil {
			out = append(out, *it.open)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Ticks() != out[j].Ticks() {
			return out[i].Ticks() > out[j].Ticks()
		}
		if out[i].Start != out[j].Start {
			return out[i].Start < out[j].Start
		}
		return out[i].Creep < out[j].Creep
	})
	return out
}

// IdleReport lists idle episodes one per line, at most limit of them (all when limit is 0),
// with counts first: all episodes, the wandering ones, and wandering ones by user.
func IdleReport(eps []IdleEpisode, limit int) string {
	var b strings.Builder
	byUser := map[string]int{}
	wandering := 0
	var ticks int64
	for _, e := range eps {
		ticks += e.Ticks()
		if e.Wandering() {
			wandering++
			byUser[e.User]++
		}
	}
	users := make([]string, 0, len(byUser))
	for u := range byUser {
		users = append(users, u)
	}
	sort.Strings(users)
	fmt.Fprintf(&b, "idle workers episodes=%d creep_ticks=%d wandering=%d", len(eps), ticks, wandering)
	for _, u := range users {
		fmt.Fprintf(&b, " %s=%d", u, byUser[u])
	}
	b.WriteByte('\n')
	for i, e := range eps {
		if limit > 0 && i == limit {
			fmt.Fprintf(&b, "  ... %d more\n", len(eps)-limit)
			break
		}
		kind := "waiting"
		switch {
		case e.Wandering():
			kind = "wandering"
		case e.Travelling():
			kind = "travelling"
		}
		fmt.Fprintf(&b, "  %s/%s ticks %d-%d (%d) %s, %d moves over %d tiles", e.User, e.Creep, e.Start, e.End, e.Ticks(), kind, e.Moves, e.Tiles)
		if e.Note != "" {
			fmt.Fprintf(&b, " %s", e.Note)
		}
		b.WriteByte('\n')
	}
	return b.String()
}
