package main

import (
	"cmp"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"sort"
	"strings"
	"time"

	"go-screeps/bots"
	"go-screeps/internal/engine"
	"go-screeps/internal/lua"
	"go-screeps/internal/presets"
)

func main() {
	dbPath := flag.String("db", "", "Optional path to Screeps db.json (empty generates a procedural 5x5 world)")
	state := flag.String("state", "", "Replay a viewer save including bot memories (read-only; use -home and -rival for bot rooms)")
	seed := flag.Int64("seed", 42, "Procedural world seed when -db is empty")
	ticks := flag.Int("ticks", 10000, "Number of ticks to simulate")
	profile := flag.String("cpuprofile", "", "Write a CPU profile of the simulation loop to this file")
	timings := flag.Int("tick-timings", 0, "Log elapsed time by phase every N ticks")
	autosave := flag.Int("autosave-every", 0, "Simulate viewer autosaves every N ticks to a temporary directory under the user cache directory")
	reportEvery := flag.Int("report", 2000, "Print status summary every N ticks")
	homeRoom := flag.String("home", "W9N7", "Starter bot room")
	rivalRoom := flag.String("rival", "W9N8", "Raider bot room")
	legacy := flag.Bool("legacy-raid", false, "Use Raider's original squad policy for comparison")
	knownTarget := flag.Bool("known-raid-target", false, "Initialize Raider with intel naming the starter room as its target")
	trace := flag.String("trace-creep", "", "Measure one creep's route searches, actual movement and productive actions during replay")
	outcomes := flag.Bool("outcomes", false, "Report per-bot turn percentiles, errors and applied creep action counts")
	oscillation := flag.Int("oscillation", 0, "Report creeps that keep moving among a few tiles without acting, the N longest episodes (0 disables, -1 all)")
	idle := flag.Int("idle", 0, "Report workers (WORK or CARRY, no combat or claim parts) that go 300 ticks without working, the N longest episodes (0 disables, -1 all)")
	snapEvery := flag.Int("snapshot-every", 0, "Write a save to -snapshot-dir every N game ticks, named tick-<game time>.json, to start later runs and tests from")
	snapDir := flag.String("snapshot-dir", "", "Directory for -snapshot-every saves")
	grow := flag.String("grow", "", "Extend a line of snapshots: start from the newest tick-<N>.json in this directory (a new world for -seed when there is none) and write -snapshot-every saves back to it")
	regrow := flag.Bool("regrow", false, "With -grow, delete the line's snapshots and start it again from its seed, for bots that have changed")
	invaders := flag.Bool("invaders", false, "Send invader raids into rooms that harvest enough energy (a save keeps its own setting unless this is given)")
	strongholds := flag.Bool("strongholds", false, "Generate invader strongholds in keeper rooms and gate raids on sector cores (a save keeps its own setting unless this is given)")
	npcKeeper := flag.String("npc-keeper", "", "Run source keepers with a Lua NPC script: a directory holding main.lua, or \"lua\" for the bundled port")
	npcInvader := flag.String("npc-invader", "", "Run invaders with a Lua NPC script: a directory holding main.lua, or \"lua\" for the bundled port")
	preset := flag.String("preset", "", "Start from a preset world instead of a fresh one: \"industry\" develops starter colonies in -home and a room diagonal to it (which replaces -rival) to RCL 7 with stocked storages")
	measure := flag.String("measure", "", "Play the starter against the raider from a new world on each of these seeds (\"1-5\", \"1,3,7\") in parallel, for -ticks each, and print a table of when each bot reached each controller level, its energy income, and whether it kept its rooms")
	measureJSON := flag.String("measure-json", "", "With -measure, also write the matches to this file as JSON")
	noSafeMode := flag.Bool("no-safe-mode", false, "With -measure or -round-robin, start both rooms without safe mode, as a room claimed after the first")
	homeBot := flag.String("home-bot", "", "Bot in -home: a composition (starter, raider, merchant) or strategy modules joined by '+' (economy+defense+raid); default starter, or the bot a save has there")
	rivalBot := flag.String("rival-bot", "", "Bot in -rival, as -home-bot (default raider, starter with -preset, or the bot a save has there)")
	var worldSize presets.WorldSize
	flag.Var(&worldSize, "world-size", "Size of a new world in sectors across and down, WxH (default 1x1), grown north-west from W0N0; -home must lie inside")
	highways := flag.Bool("highways", true, "Lay out rooms on the 0 and 10 lines of a new world as highways, with no controller, sources or mineral")
	roundRobin := flag.String("round-robin", "", "Play every pair of these compositions (comma-separated, each as -home-bot) in both seats on each -measure seed, and print a table of their results")
	flag.Parse()
	if *roundRobin != "" {
		runRoundRobin(*roundRobin, *measure, *ticks, *homeRoom, *rivalRoom, *measureJSON, *noSafeMode)
		return
	}
	if *measure != "" {
		runMeasure(*measure, *ticks, *homeRoom, *rivalRoom, cmp.Or(*homeBot, "starter"), cmp.Or(*rivalBot, "raider"), *measureJSON, *noSafeMode)
		return
	}
	line := snapshotsFor(*grow, *regrow, *snapDir, *ticks, snapEvery, state, seed)

	world := engine.NewWorld()
	saved := loadMatch(world, *state, *dbPath, *homeRoom, *seed, presets.WorldShape{Size: worldSize, NoHighways: !*highways})
	rivalScript := applyPreset(world, *preset, saved != nil, *dbPath, *homeRoom, rivalRoom, *seed, *rivalBot)
	setNPCs(world, saved != nil, *invaders, *strongholds)

	runner := lua.NewLocalRunner(world, *homeRoom)
	runner.SetTickTimingWindow(*timings)
	useNPCScript(runner, engine.KeeperUserID, *npcKeeper)
	useNPCScript(runner, engine.InvaderUserID, *npcInvader)

	err := inWorld(world, *homeRoom, *rivalRoom)
	var homeOwner, rivalOwner string
	if err == nil {
		homeOwner, rivalOwner, err = attachBots(world, runner, *homeRoom, *rivalRoom, *homeBot, rivalScript, saved)
	}
	if err != nil {
		runner.Close()
		log.Fatal(err)
	}
	defer runner.Close()
	if *autosave > 0 {
		defer configureAutosave(runner, *autosave)()
	}

	startTick := world.GameTime
	seedRaiderPolicy(runner, rivalOwner, legacy, knownTarget, homeRoom)
	if *profile != "" {
		defer startCPUProfile(*profile)()
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	startWall := time.Now()
	fmt.Printf("=== Headless Match: %s vs %s ===\n", seatLabel(runner, homeOwner, *homeRoom), seatLabel(runner, rivalOwner, *rivalRoom))
	fmt.Printf("Start tick: %d | Target ticks: %d\n\n", startTick, *ticks)

	printSnapshot := matchReporter(startWall, world, runner, rivalOwner)
	probe := startProbe(runner, *trace)
	defer probe.report()
	metrics := startOutcomes(runner, *outcomes)
	defer metrics.report()
	osc := startOscillation(runner, *oscillation != 0)
	defer reportOscillation(osc, max(*oscillation, 0))
	idler := startIdle(runner, *idle != 0)
	defer reportIdle(idler, max(*idle, 0))

	for i := 1; i <= *ticks; i++ {
		runner.StepTick()
		probe.observe(world)
		metrics.observe(world)
		observeOscillation(osc, world)
		observeIdle(idler, world)
		line.snapshot(runner, world, *snapEvery)
		if *reportEvery > 0 && (i == 1 || i%*reportEvery == 0 || i == *ticks) {
			printSnapshot(i)
		}
	}

	elapsed := time.Since(startWall)
	runtime.ReadMemStats(&after)
	if *ticks > 0 {
		fmt.Printf("Allocated %.1f KiB/tick\n", float64(after.TotalAlloc-before.TotalAlloc)/1024/float64(*ticks))
	}
	fmt.Printf("\n=== Finished %d ticks in %s (%.0f t/s) ===\n", *ticks, elapsed.Round(time.Millisecond), float64(*ticks)/elapsed.Seconds())

	printFinalMatchEvents(world, runner)
}

// setNPCs turns invader raids and strongholds on or off as their flags say; a world restored from a
// save keeps its own settings but for the flags given.
func setNPCs(world *engine.World, restored, invaders, strongholds bool) {
	given := map[string]bool{}
	flag.Visit(func(f *flag.Flag) { given[f.Name] = true })
	if !restored || given["invaders"] {
		world.SetInvaders(invaders)
	}
	if !restored || given["strongholds"] {
		world.SetStrongholds(strongholds)
	}
}

// inWorld is the error for a bot room outside the world's bounds, if any.
func inWorld(world *engine.World, home, rival string) error {
	if err := presets.OutOfBounds(world, "-home", home); err != nil {
		return err
	}
	return presets.OutOfBounds(world, "-rival", rival)
}

// attachBots runs homeBot in home and rivalBot in rival (bots.Composition), "" for the starter and
// the raider, or the bots of saved, the save world came from, in which a bot named here runs in place
// of the saved script (presets.StartBots, presets.RestoreBots). It returns the players of the two
// seats, "" for one that lost its room in the save.
func attachBots(world *engine.World, runner *lua.LocalRunner, home, rival, homeBot, rivalBot string, saved *lua.SaveFile) (homeOwner, rivalOwner string, err error) {
	seats := []presets.Seat{
		{Name: presets.HomePlayer, Room: home, Script: lua.BotScript{Embedded: cmp.Or(homeBot, "starter")}, Chosen: homeBot != ""},
		{Name: presets.RivalPlayer, Room: rival, Script: lua.BotScript{Embedded: cmp.Or(rivalBot, "raider")}, Chosen: rivalBot != ""},
	}
	var errs []error
	if saved != nil {
		errs = presets.RestoreBots(runner, saved, seats)
	} else {
		errs = presets.StartBots(runner, seats)
	}
	if err := errors.Join(errs...); err != nil {
		return "", "", err
	}
	if len(runner.Bots()) == 0 {
		return "", "", fmt.Errorf("the save has no bots, and none of its players own %s or %s", home, rival)
	}
	_, homeOwner = world.RoomOwner(home)
	_, rivalOwner = world.RoomOwner(rival)
	if rivalOwner == homeOwner {
		rivalOwner = ""
	}
	return homeOwner, rivalOwner, nil
}

// seatLabel is a seat for the match's title: its player, room and script, or that its player lost it.
func seatLabel(runner *lua.LocalRunner, player, room string) string {
	if player == "" {
		return "nobody (" + room + ", lost)"
	}
	return fmt.Sprintf("%s (%s, %s)", player, room, scriptOf(runner, player))
}

// scriptOf names the script player's bot runs, "" for a player with no bot.
func scriptOf(runner *lua.LocalRunner, player string) string {
	for _, vm := range runner.Bots() {
		if vm.Username == player {
			s := vm.Script()
			return cmp.Or(s.Dir, s.Embedded)
		}
	}
	return ""
}

// useNPCScript drives user's creeps with the Lua script src names, if any.
func useNPCScript(runner *lua.LocalRunner, user, src string) {
	if src == "" {
		return
	}
	fsys, err := bots.NPCScriptFS(user, src)
	if err == nil {
		err = runner.SetNPCScript(user, src, fsys)
	}
	if err != nil {
		log.Fatalf("npc script %q: %v", src, err)
	}
}

// configureAutosave saves every N ticks to a fresh directory under the user cache directory
// (not os.TempDir, which is often RAM-backed tmpfs), removed when the run ends.
func configureAutosave(r *lua.LocalRunner, every int) func() {
	cache, err := os.UserCacheDir()
	if err != nil {
		log.Fatal(err)
	}
	parent := filepath.Join(cache, "go-screeps")
	if err := os.MkdirAll(parent, 0o750); err != nil {
		log.Fatal(err)
	}
	dir, err := os.MkdirTemp(parent, "sim-bench-save-")
	if err != nil {
		log.Fatal(err)
	}
	r.SetStatePath(filepath.Join(dir, "world_state.json"), every)
	return func() {
		if err := os.RemoveAll(dir); err != nil {
			log.Print(err)
		}
	}
}

func loadMatch(world *engine.World, state, db, home string, seed int64, shape presets.WorldShape) *lua.SaveFile {
	switch {
	case state != "":
		if db != "" {
			log.Fatal("choose either -state or -db")
		}
		sf, err := lua.LoadSaveFile(state)
		if err != nil {
			log.Fatal(err)
		}
		if err := world.ImportState(sf.World); err != nil {
			log.Fatal(err)
		}
		if err := presets.PrepareWorld(world, shape, seed, home); err != nil {
			log.Fatal(err)
		}
		return sf
	case strings.TrimSpace(db) != "":
		if err := world.ImportFullDBJSON(db); err != nil {
			log.Fatal(err)
		}
	}
	if err := presets.PrepareWorld(world, shape, seed, home); err != nil {
		log.Fatalf("-home: %v", err)
	}
	return nil
}

func startCPUProfile(path string) func() {
	f, err := os.Create(path)
	if err != nil {
		log.Fatal(err)
	}
	if err := pprof.StartCPUProfile(f); err != nil {
		log.Fatal(err)
	}
	return func() {
		pprof.StopCPUProfile()
		if err := f.Close(); err != nil {
			log.Print(err)
		}
	}
}

func seedRaiderPolicy(runner *lua.LocalRunner, rivalOwner string, legacy *bool, knownTarget *bool, homeRoom *string) {
	if scriptOf(runner, rivalOwner) != "raider" {
		return
	}
	for _, vm := range runner.Bots() {
		if vm.Username == rivalOwner {
			if *legacy {
				if err := vm.DoString(`require('screeps').Memory.legacyRaid=true`); err != nil {
					log.Fatal(err)
				}
			}
			if *knownTarget {
				if err := vm.DoString(fmt.Sprintf(`require('screeps').Memory.raidTarget=%q`, *homeRoom)); err != nil {
					log.Fatal(err)
				}
			}
		}
	}
}

func matchReporter(startWall time.Time, world *engine.World, runner *lua.LocalRunner, rivalOwner string) func(step int) {
	ids := map[string]string{}
	for _, vm := range runner.Bots() {
		ids[vm.Username] = vm.UserID
	}
	printSnapshot := func(step int) {
		elapsed := time.Since(startWall).Seconds()
		tps := 0.0
		if elapsed > 0 {
			tps = float64(step) / elapsed
		}
		fmt.Printf("--- Tick %d (+%d, %.0f t/s) ---\n", world.GameTime, step, tps)
		for _, bs := range runner.BotSummaries() {
			spawnHP, extCount, twrCount, ctrlProg := roomStats(world, bs.HomeRoom)
			roles := formatRoles(bs.RoleCounts, bs.DesiredRoles)
			fmt.Printf("  %-10s [%s] RCL %d (%s) | SpawnHP:%d Ext:%d Twr:%d | En:%d/%d | %s\n",
				bs.Username, bs.HomeRoom, bs.RCL, ctrlProg, spawnHP, extCount, twrCount,
				bs.EnergyAvail, bs.EnergyCap, bs.NextSpawn)
			fmt.Printf("             Roles: %s", roles)
			if len(bs.RemoteRooms) > 0 {
				fmt.Printf(" | Remote:%s", strings.Join(bs.RemoteRooms, ","))
			}
			if bs.ThreatLevel > 0 || bs.Hostiles > 0 {
				fmt.Printf(" | THREAT L%d (%d)", bs.ThreatLevel, bs.Hostiles)
			}
			if bs.RaidTarget != "" {
				fmt.Printf(" | Raid->%s (active=%v)", bs.RaidTarget, bs.RaidActive)
			}
			if c := world.Credits(ids[bs.Username]); c != 0 {
				fmt.Printf(" | Credits:%s", formatCredits(c))
			}
			fmt.Println()
			if bs.Username == rivalOwner || bs.Planning.Calls > 0 {
				fmt.Printf("             HTN calls:%d cpu:%d methods:%d budget stops:%d | waves:%d harvester shortfalls:%d\n", bs.Planning.Calls, bs.Planning.Units, bs.Planning.Methods, bs.Planning.BudgetStops, bs.WaveLaunches, bs.HarvesterShortfalls)
			}
		}
	}
	return printSnapshot
}

func printFinalMatchEvents(world *engine.World, runner *lua.LocalRunner) {
	events := world.RecentEvents(30)
	if len(events) > 0 {
		fmt.Println("\n=== Recent Colony Events (newest first, up to 30) ===")
		for _, ev := range events {
			fmt.Printf("  t%d [%s] (%s) %s\n", ev.Tick, ev.Room, ev.Kind, ev.Message)
		}
	}

	logs := runner.Logs()
	if len(logs) > 0 {
		fmt.Printf("\n=== Console Logs (%d total, showing last 10) ===\n", len(logs))
		start := 0
		if len(logs) > 10 {
			start = len(logs) - 10
		}
		for _, line := range logs[start:] {
			fmt.Println(" ", line)
		}
	} else {
		fmt.Println("\n=== Console Logs: 0 errors ===")
	}
}

func roomStats(w *engine.World, roomName string) (spawnHP, extCount, twrCount int, ctrlProg string) {
	w.RLock()
	defer w.RUnlock()
	r := w.Rooms[roomName]
	if r == nil {
		return 0, 0, 0, "-"
	}
	for _, e := range r.Entities {
		switch e.Type {
		case engine.StructureSpawn:
			spawnHP += e.Hits
		case engine.StructureExtension:
			extCount++
		case engine.StructureTower:
			twrCount++
		case engine.StructureController:
			if e.ProgressTotal > 0 {
				ctrlProg = fmt.Sprintf("%d/%d", e.Progress, e.ProgressTotal)
			} else {
				ctrlProg = fmt.Sprintf("%d", e.Progress)
			}
		}
	}
	return spawnHP, extCount, twrCount, ctrlProg
}

func formatRoles(cur, want map[string]int) string {
	set := make(map[string]struct{})
	for k := range cur {
		set[k] = struct{}{}
	}
	for k, v := range want {
		if v > 0 {
			set[k] = struct{}{}
		}
	}
	names := make([]string, 0, len(set))
	for k := range set {
		names = append(names, k)
	}
	sort.Strings(names)
	var parts []string
	for _, k := range names {
		if w, ok := want[k]; ok && w > 0 {
			parts = append(parts, fmt.Sprintf("%s:%d/%d", k, cur[k], w))
		} else if cur[k] > 0 {
			parts = append(parts, fmt.Sprintf("%s:%d", k, cur[k]))
		}
	}
	return strings.Join(parts, " ")
}

// developPreset builds preset's colonies in world around home and returns the second
// colony's room, for the rival bot.
func developPreset(world *engine.World, preset, home string, seed int64) string {
	if preset != "industry" {
		log.Fatalf("unknown -preset %q (want industry)", preset)
	}
	return developIndustry(world, home, seed, presets.Industry)
}

// developIndustry lays out the industry preset's colonies near home and develops them as d says,
// returning the second colony's room.
func developIndustry(world *engine.World, home string, seed int64, d presets.Development) string {
	presets.EnsureNeighborhood(world, home, seed, 2)
	colonies := presets.IndustryColonies(world, home)
	if len(colonies) < 2 {
		log.Fatalf("no room for a second colony near %s", home)
	}
	for _, c := range colonies {
		if _, err := world.SpawnBot(c.Name, c.Room); err != nil {
			log.Fatal(err)
		}
	}
	if err := presets.Develop(world, colonies, d); err != nil {
		log.Fatal(err)
	}
	return colonies[1].Room
}

// applyPreset develops preset's world, if any, putting the rival bot in its second colony,
// and returns the rival's composition: rivalBot, or starter in a preset when it is unset.
func applyPreset(world *engine.World, preset string, restored bool, db, home string, rival *string, seed int64, rivalBot string) string {
	if preset == "" {
		return rivalBot
	}
	if restored || db != "" {
		log.Fatal("-preset starts a new world: drop -state, -db and -grow")
	}
	*rival = developPreset(world, preset, home, seed)
	return cmp.Or(rivalBot, "starter")
}

// snapshotsFor is the line of saves the run writes to, if any: the line in grow, which also sets
// the run's state and seed and, when unset, the snapshot interval; or snapDir with -snapshot-every.
func snapshotsFor(grow string, regrow bool, snapDir string, ticks int, snapEvery *int, state *string, seed *int64) *snapshotLine {
	switch {
	case grow != "":
		line, err := openLine(grow, *seed, regrow)
		if err != nil {
			log.Fatal(err)
		}
		*state, *seed = line.newest(), line.Seed
		if *snapEvery <= 0 {
			*snapEvery = ticks
		}
		return line
	case *snapEvery > 0:
		return &snapshotLine{dir: snapDir, Seed: *seed, Snapshots: map[string]snapshotInfo{}}
	}
	return nil
}
