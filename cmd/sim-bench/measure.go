package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"

	"go-screeps/internal/engine"
	"go-screeps/internal/lua"
	"go-screeps/internal/presets"
)

// measureWindow is the span, in ticks, of the late income rate: the last ticks of a match,
// when the colonies are grown.
const measureWindow = 1000

// playerMeasure is how one bot did in one match: when it first held each controller level,
// how much energy it harvested and used, and whether it kept a colony.
type playerMeasure struct {
	Name string `json:"name"`
	// Bot is the composition the player ran (bots.Composition).
	Bot string `json:"bot,omitempty"`
	// RCLAt is the match tick at which the bot first owned a controller of each level, by
	// level; 0 where it never did (or held it from the start, level 1).
	RCLAt     [9]int `json:"rclAt"`
	Harvested int64  `json:"harvested"`
	// Late is the energy harvested over the last measureWindow ticks of the match.
	Late int64 `json:"late"`
	// Used is the energy that reached a use: spawning, building, repairing, upgrading and towers
	// (engine.EnergyLedger.Spent). What is harvested and decays on the ground is not in it. LateUsed
	// is that over the last measureWindow ticks.
	Used     int64 `json:"used"`
	LateUsed int64 `json:"lateUsed"`
	Rooms    int   `json:"rooms"`  // rooms whose controller it owned at the end
	Spawns   int   `json:"spawns"` // its spawns at the end
	// LostAt is the match tick at which the bot, having had a spawn, had none; 0 if never. A
	// colony without a spawn is lost even while it still owns the controller.
	LostAt int `json:"lostAt"`

	id         string
	ticks      int
	lateStart  int64 // harvested when the late window began
	usedStart  int64 // used when the late window began
	everSpawn  bool
	levelsHeld int
}

type matchMeasure struct {
	Seed       int64            `json:"seed"`
	Ticks      int              `json:"ticks"`
	NoSafeMode bool             `json:"noSafeMode,omitempty"`
	Players    []*playerMeasure `json:"players"`
}

// measureObserver keeps a matchMeasure up to date tick by tick.
type measureObserver struct {
	m     *matchMeasure
	ctrls map[string]*engine.Entity // room name to its controller, once found
}

func newMeasureObserver(seed int64, ticks int, bots []*lua.BotVM) *measureObserver {
	m := &matchMeasure{Seed: seed, Ticks: ticks}
	for _, vm := range bots {
		m.Players = append(m.Players, &playerMeasure{Name: vm.Username, id: vm.UserID, ticks: ticks})
	}
	return &measureObserver{m: m, ctrls: map[string]*engine.Entity{}}
}

// observe records the world after match tick step.
func (o *measureObserver) observe(w *engine.World, step int) {
	rooms, level, spawns := o.holdings(w)
	for _, p := range o.m.Players {
		for l := p.levelsHeld + 1; l <= level[p.id]; l++ {
			p.RCLAt[l] = step
		}
		p.levelsHeld = max(p.levelsHeld, level[p.id])
		p.Rooms, p.Spawns = rooms[p.id], spawns[p.id]
		if p.Spawns > 0 {
			p.everSpawn = true
		} else if p.everSpawn && p.LostAt == 0 {
			p.LostAt = step
		}
		l := w.EnergyLedger(p.id)
		p.Harvested, p.Used = l.Harvested, l.Spent
		if step == o.m.Ticks-measureWindow {
			p.lateStart, p.usedStart = p.Harvested, p.Used
		}
		p.Late, p.LateUsed = p.Harvested-p.lateStart, p.Used-p.usedStart
	}
}

// holdings counts each user's owned rooms, their highest controller level, and the user's
// spawns in them.
func (o *measureObserver) holdings(w *engine.World) (rooms, level, spawns map[string]int) {
	rooms, level, spawns = map[string]int{}, map[string]int{}, map[string]int{}
	w.RLock()
	defer w.RUnlock()
	for name, r := range w.Rooms {
		c := o.ctrls[name]
		if c == nil {
			if c = r.FindController(); c == nil {
				continue
			}
			o.ctrls[name] = c
		}
		if c.User != "" {
			rooms[c.User]++
			level[c.User] = max(level[c.User], c.Level)
		}
		if c.User == "" {
			continue
		}
		for _, e := range r.Entities {
			if e.Type == engine.StructureSpawn && e.User != "" {
				spawns[e.User]++
			}
		}
	}
	return rooms, level, spawns
}

// playMeasure plays homeBot in home against rivalBot in rival for ticks from a new world on
// seed; with noSafeMode, both starting rooms begin without safe mode, as a room claimed after
// the first does.
func playMeasure(seed int64, ticks int, home, rival, homeBot, rivalBot string, noSafeMode bool) (*matchMeasure, error) {
	world := engine.NewWorld()
	loadMatch(world, "", "", home, seed, presets.WorldShape{})
	if err := inWorld(world, home, rival); err != nil {
		return nil, err
	}
	runner := lua.NewLocalRunner(world, home)
	defer runner.Close()
	homeOwner, _, err := attachBots(world, runner, home, rival, homeBot, rivalBot, nil)
	if err != nil {
		return nil, err
	}
	if noSafeMode {
		endSafeMode(world, home, rival)
	}
	o := newMeasureObserver(seed, ticks, runner.Bots())
	o.m.NoSafeMode = noSafeMode
	for _, p := range o.m.Players {
		p.Bot = rivalBot
		if p.Name == homeOwner {
			p.Bot = homeBot
		}
	}
	o.observe(world, 0)
	for step := 1; step <= ticks; step++ {
		runner.StepTick()
		o.observe(world, step)
	}
	return o.m, nil
}

// endSafeMode ends safe mode in rooms, which SpawnBot starts as a first room's.
func endSafeMode(world *engine.World, rooms ...string) {
	world.Lock()
	defer world.Unlock()
	for _, name := range rooms {
		if r := world.Rooms[strings.ToUpper(name)]; r != nil {
			if c := r.FindController(); c != nil {
				c.SafeMode = 0
			}
		}
	}
}

// parseSeeds reads "1-5" or "1,3,7" (or a mix, "1-3,9").
func parseSeeds(s string) ([]int64, error) {
	var seeds []int64
	for part := range strings.SplitSeq(s, ",") {
		lo, hi, isRange := strings.Cut(strings.TrimSpace(part), "-")
		a, err := strconv.ParseInt(lo, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("seeds %q: %w", s, err)
		}
		b := a
		if isRange {
			if b, err = strconv.ParseInt(hi, 10, 64); err != nil || b < a {
				return nil, fmt.Errorf("seeds %q: bad range %q", s, part)
			}
		}
		for n := a; n <= b; n++ {
			seeds = append(seeds, n)
		}
	}
	return seeds, nil
}

// runMeasure plays a match per seed in parallel, prints the table and, given a path, writes
// the matches as JSON for comparing one bot version with another.
func runMeasure(spec string, ticks int, home, rival, homeBot, rivalBot, jsonPath string, noSafeMode bool) {
	seeds, err := parseSeeds(spec)
	if err != nil {
		log.Fatal(err)
	}
	if ticks < measureWindow {
		log.Fatalf("-measure needs -ticks of at least %d", measureWindow)
	}
	matches := make([]*matchMeasure, len(seeds))
	errs := make([]error, len(seeds))
	var wg sync.WaitGroup
	for i, seed := range seeds {
		wg.Go(func() { matches[i], errs[i] = playMeasure(seed, ticks, home, rival, homeBot, rivalBot, noSafeMode) })
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			log.Fatal(err)
		}
	}
	printMeasure(os.Stdout, matches)
	if jsonPath != "" {
		data, err := json.MarshalIndent(matches, "", "  ")
		if err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(jsonPath, data, 0o644); err != nil {
			log.Fatal(err)
		}
	}
}

func tickCell(t int) string {
	if t == 0 {
		return "-"
	}
	return strconv.Itoa(t)
}

// printMeasure writes one row per match and player, then the medians over the matches.
func printMeasure(w io.Writer, matches []*matchMeasure) {
	if len(matches) == 0 {
		return
	}
	pf := func(format string, a ...any) { _, _ = fmt.Fprintf(w, format, a...) } // a failed write to the report is not worth stopping for
	var bots []string
	for _, p := range matches[0].Players {
		bots = append(bots, cmp.Or(p.Bot, p.Name))
	}
	pf("=== Measure: %d seeds x %d ticks, %s ===\n", len(matches), matches[0].Ticks, strings.Join(bots, " vs "))
	pf("%-6s %-10s %6s %6s %6s %6s %6s %6s %6s %9s %9s %9s %9s %5s %6s %6s\n",
		"seed", "player", "RCL2", "RCL3", "RCL4", "RCL5", "RCL6", "RCL7", "RCL8", "energy/t", "late/t", "used/t", "lateused", "rooms", "spawns", "lost")
	for _, m := range matches {
		for _, p := range m.Players {
			pf("%-6d %-10s", m.Seed, p.Name)
			for l := 2; l <= 8; l++ {
				pf(" %6s", tickCell(p.RCLAt[l]))
			}
			pf(" %9.2f %9.2f %9.2f %9.2f %5d %6d %6s\n", float64(p.Harvested)/float64(m.Ticks),
				float64(p.Late)/measureWindow, float64(p.Used)/float64(m.Ticks), float64(p.LateUsed)/measureWindow, p.Rooms, p.Spawns, tickCell(p.LostAt))
		}
	}
	for _, s := range summarise(matches) {
		pf("%-6s %-10s", "median", s.name)
		for l := 2; l <= 8; l++ {
			pf(" %6s", s.rcl[l])
		}
		pf(" %9.2f %9.2f %9.2f %9.2f %5s %6s %6s\n", s.energy, s.late, s.used, s.lateUsed, "", s.kept, s.lost)
	}
}

type measureSummary struct {
	name           string
	rcl            [9]string // median tick over the matches that reached the level, "n/m" when not all did
	energy, late   float64   // harvested per tick
	used, lateUsed float64
	kept, lost     string // matches it ended with a spawn in, and lost its last spawn in, of all
}

// summarise takes medians per player name over the matches.
func summarise(matches []*matchMeasure) []measureSummary {
	return summariseBy(matches, func(p *playerMeasure) string { return p.Name })
}

// summariseBy takes medians over the matches per key of a player.
func summariseBy(matches []*matchMeasure, key func(*playerMeasure) string) []measureSummary {
	var names []string
	by := map[string][]*playerMeasure{}
	for _, m := range matches {
		for _, p := range m.Players {
			k := key(p)
			if by[k] == nil {
				names = append(names, k)
			}
			by[k] = append(by[k], p)
		}
	}
	out := make([]measureSummary, 0, len(names))
	for _, name := range names {
		ps := by[name]
		s := measureSummary{name: name}
		for l := 2; l <= 8; l++ {
			var at []float64
			for _, p := range ps {
				if p.RCLAt[l] > 0 {
					at = append(at, float64(p.RCLAt[l]))
				}
			}
			s.rcl[l] = "-"
			if len(at) > 0 {
				s.rcl[l] = strconv.Itoa(int(median(at)))
			}
			if len(at) > 0 && len(at) < len(ps) {
				s.rcl[l] += fmt.Sprintf("(%d/%d)", len(at), len(ps))
			}
		}
		var energy, late, used, lateUsed []float64
		kept, lost := 0, 0
		for _, p := range ps {
			energy = append(energy, float64(p.Harvested)/float64(p.ticks))
			late = append(late, float64(p.Late)/measureWindow)
			used = append(used, float64(p.Used)/float64(p.ticks))
			lateUsed = append(lateUsed, float64(p.LateUsed)/measureWindow)
			if p.Spawns > 0 {
				kept++
			}
			if p.LostAt > 0 {
				lost++
			}
		}
		s.energy, s.late, s.used, s.lateUsed = median(energy), median(late), median(used), median(lateUsed)
		s.kept, s.lost = fmt.Sprintf("%d/%d", kept, len(ps)), fmt.Sprintf("%d/%d", lost, len(ps))
		out = append(out, s)
	}
	return out
}

func median(v []float64) float64 {
	s := slices.Clone(v)
	slices.Sort(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}
