// Package behave watches what bots' creeps do over many ticks, to find behaviour that looks
// wrong from outside: creeps that keep moving and get nowhere.
package behave

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"go-screeps/internal/engine"
)

// Tile is a position in the world.
type Tile struct {
	Room string
	X, Y int
}

func (t Tile) String() string { return fmt.Sprintf("%s %d,%d", t.Room, t.X, t.Y) }

// Config says what counts as oscillating: over the last Window ticks a creep moved at least
// MinMoves times, stood on at most MaxTiles tiles, and did nothing the engine applied (harvest,
// build, transfer, attack, ...).
type Config struct {
	Window, MinMoves, MaxTiles int
}

// DefaultConfig flags a creep that moves on at least 10 of 20 ticks among at most 3 tiles
// without doing anything.
var DefaultConfig = Config{Window: 20, MinMoves: 10, MaxTiles: 3}

// Episode is a run of ticks in which a creep oscillated. It starts at the first tick of the
// first window that met Config and ends at the last tick of the last.
type Episode struct {
	Creep, User string
	Start, End  int64
	Tiles       []Tile // every tile it stood on, sorted
	Moves       int    // moves from Start to End
	// Note is what the Describe callback said about the creep when the episode began, such as
	// its role and task.
	Note string
}

// Ticks is how long the episode lasted.
func (e Episode) Ticks() int64 { return e.End - e.Start + 1 }

// Watcher finds oscillating creeps. Call Observe after every tick.
type Watcher struct {
	Config Config
	// Describe, if set, says what a creep is doing when an episode begins. It runs between
	// ticks, outside the world lock.
	Describe func(user, creep string) string

	creeps   map[string]*creepTrack
	done     []Episode
	opened   []*creepTrack
	lastTick int64
}

type sample struct {
	tick  int64
	tile  Tile
	acted bool
}

type creepTrack struct {
	name, user string
	samples    []sample // the newest Config.Window ticks, oldest first
	open       *Episode
	tiles      map[Tile]bool
	seen       int64
	// last is the creep's most recent closed episode, as an index into done, or -1. A window
	// that qualifies again while overlapping it continues that episode.
	last int
}

// passive actions are logged on the creep acted on, not by it.
var passive = map[string]bool{"healed": true, "receive": true}

// Observe reads every creep in w after a tick.
func (wt *Watcher) Observe(w *engine.World) {
	if wt.Config == (Config{}) {
		wt.Config = DefaultConfig
	}
	if wt.creeps == nil {
		wt.creeps = map[string]*creepTrack{}
	}
	w.RLock()
	tick := w.GameTime
	wt.lastTick = tick
	for _, room := range w.Rooms {
		for _, e := range room.Entities {
			if e.Type != engine.TypeCreep || e.Spawning || e.User == "" {
				continue
			}
			ct := wt.creeps[e.ID]
			if ct == nil {
				ct = &creepTrack{name: e.Name, user: w.Users[e.User], last: -1}
				wt.creeps[e.ID] = ct
			}
			acted := false
			for a := range e.ActionLog {
				if !passive[a] {
					acted = true
					break
				}
			}
			ct.seen = tick
			wt.push(ct, sample{tick: tick, tile: Tile{room.Name, e.X, e.Y}, acted: acted})
		}
	}
	for id, ct := range wt.creeps {
		if ct.seen != tick { // dead, or gone from the world
			wt.close(ct)
			delete(wt.creeps, id)
		}
	}
	w.RUnlock()
	// Describe reads the bot's Memory, which must not wait on the world lock.
	if wt.Describe != nil {
		for _, ct := range wt.opened {
			ct.open.Note = wt.Describe(ct.user, ct.name)
		}
	}
	wt.opened = wt.opened[:0]
}

func (wt *Watcher) push(ct *creepTrack, s sample) {
	n := wt.Config.Window
	ct.samples = append(ct.samples, s)
	if len(ct.samples) > n {
		ct.samples = ct.samples[len(ct.samples)-n:]
	}
	if len(ct.samples) < n || !wt.oscillating(ct.samples) {
		wt.close(ct)
		return
	}
	if ct.open == nil && ct.last >= 0 && wt.done[ct.last].End >= ct.samples[0].tick {
		wt.reopen(ct)
	}
	if ct.open == nil {
		ct.open = &Episode{Creep: ct.name, User: ct.user, Start: ct.samples[0].tick}
		ct.tiles = map[Tile]bool{}
		for i, p := range ct.samples {
			ct.tiles[p.tile] = true
			if i > 0 && p.tile != ct.samples[i-1].tile {
				ct.open.Moves++
			}
		}
		wt.opened = append(wt.opened, ct)
	} else {
		ct.tiles[s.tile] = true
		if prev := ct.samples[len(ct.samples)-2]; prev.tile != s.tile {
			ct.open.Moves++
		}
	}
	ct.open.End = s.tick
}

func (wt *Watcher) oscillating(samples []sample) bool {
	moves := 0
	var tiles []Tile
	for i, s := range samples {
		if s.acted {
			return false
		}
		if i > 0 && s.tile != samples[i-1].tile {
			moves++
		}
		if !slices.Contains(tiles, s.tile) {
			tiles = append(tiles, s.tile)
			if len(tiles) > wt.Config.MaxTiles {
				return false
			}
		}
	}
	return moves >= wt.Config.MinMoves
}

func (wt *Watcher) close(ct *creepTrack) {
	if ct.open == nil {
		return
	}
	ep := *ct.open
	ep.Tiles = sortedTiles(ct.tiles)
	ct.last = len(wt.done)
	wt.done = append(wt.done, ep)
	ct.open, ct.tiles = nil, nil
}

// reopen continues the creep's last episode, which ended inside the current window: the
// ticks between are part of it, and the moves and tiles in them are counted.
func (wt *Watcher) reopen(ct *creepTrack) {
	ep := wt.done[ct.last]
	wt.done = slices.Delete(wt.done, ct.last, ct.last+1)
	for _, other := range wt.creeps {
		if other.last > ct.last {
			other.last--
		}
	}
	ct.last = -1
	ct.tiles = map[Tile]bool{}
	for _, t := range ep.Tiles {
		ct.tiles[t] = true
	}
	// The newest sample is the current tick, which push adds itself.
	gap := ct.samples[:len(ct.samples)-1]
	for i, p := range gap {
		if p.tick <= ep.End {
			continue
		}
		ct.tiles[p.tile] = true
		if i > 0 && p.tile != gap[i-1].tile {
			ep.Moves++
		}
	}
	ct.open = &ep
}

func sortedTiles(set map[Tile]bool) []Tile {
	out := make([]Tile, 0, len(set))
	for t := range set {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Room != b.Room {
			return a.Room < b.Room
		}
		if a.Y != b.Y {
			return a.Y < b.Y
		}
		return a.X < b.X
	})
	return out
}

// Episodes is every episode so far, those still running included, longest first.
func (wt *Watcher) Episodes() []Episode {
	out := slices.Clone(wt.done)
	for _, ct := range wt.creeps {
		if ct.open != nil {
			ep := *ct.open
			ep.Tiles = sortedTiles(ct.tiles)
			out = append(out, ep)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Ticks() != out[j].Ticks() {
			return out[i].Ticks() > out[j].Ticks()
		}
		return out[i].Start < out[j].Start
	})
	return out
}

// Report lists episodes one per line, at most limit of them (all when limit is 0), with a
// count by user first.
func Report(eps []Episode, limit int) string {
	var b strings.Builder
	byUser := map[string]int{}
	var ticks int64
	for _, e := range eps {
		byUser[e.User]++
		ticks += e.Ticks()
	}
	users := make([]string, 0, len(byUser))
	for u := range byUser {
		users = append(users, u)
	}
	sort.Strings(users)
	fmt.Fprintf(&b, "oscillation episodes=%d creep_ticks=%d", len(eps), ticks)
	for _, u := range users {
		fmt.Fprintf(&b, " %s=%d", u, byUser[u])
	}
	b.WriteByte('\n')
	for i, e := range eps {
		if limit > 0 && i == limit {
			fmt.Fprintf(&b, "  ... %d more\n", len(eps)-limit)
			break
		}
		tiles := make([]string, len(e.Tiles))
		for j, t := range e.Tiles {
			tiles[j] = t.String()
		}
		fmt.Fprintf(&b, "  %s/%s ticks %d-%d (%d, %d moves) tiles [%s]", e.User, e.Creep, e.Start, e.End, e.Ticks(), e.Moves, strings.Join(tiles, "; "))
		if e.Note != "" {
			fmt.Fprintf(&b, " %s", e.Note)
		}
		b.WriteByte('\n')
	}
	return b.String()
}
