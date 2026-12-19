package ui

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"strings"
	"time"

	"go-screeps/bots"
	"go-screeps/internal/engine"
	"go-screeps/internal/lua"
	"go-screeps/internal/presets"
	"go-screeps/internal/screeps"
)

type viewerSession struct {
	appCtx      context.Context
	simCancel   context.CancelFunc
	onUpdate    func()
	provider    worldProvider
	localRunner *lua.LocalRunner
	// remote is the server connection when the session is remote, closed by remoteCancel.
	remote       *screeps.Client
	remoteCancel context.CancelFunc
	cancel       context.CancelFunc
	// warnings are the problems the latest local launch hit: a save that
	// could not be read, bots that would not attach. The viewer shows them.
	warnings []string
}

// warn logs a launch problem and keeps it for the viewer to show.
func (s *viewerSession) warn(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	log.Print(msg)
	s.warnings = append(s.warnings, msg)
}

func (s *viewerSession) stopLocal(discard bool) {
	if s.simCancel != nil {
		s.simCancel()
		s.simCancel = nil
	}
	if s.localRunner != nil {
		if discard {
			// Clear savePath before closing so Close() doesn't re-write the old state.
			s.localRunner.SetStatePath("", 0)
		}
		s.localRunner.Close()
		s.localRunner = nil
		s.provider = nil
	}
}

func (s *viewerSession) close() {
	if s.cancel != nil {
		s.cancel()
	}
	s.stopLocal(false)
	s.stopRemote()
}

func (s *viewerSession) startTicks(period time.Duration) {
	ctx, cancel := context.WithCancel(s.appCtx)
	s.simCancel = cancel
	s.localRunner.Start(ctx, period, s.onUpdate)
}

func pickAutoRivalRoom(world *engine.World, homeRoom, primaryOwner string) string {
	r := world.GetRoom(homeRoom)
	if r == nil {
		return ""
	}
	dirs := []struct {
		exitC int
		dx    int
		dy    int
	}{
		{engine.FindExitTop, 0, -1},
		{engine.FindExitRight, 1, 0},
		{engine.FindExitBottom, 0, 1},
		{engine.FindExitLeft, -1, 0},
	}
	var fallbackWithCtrl string
	var fallbackAny string
	for _, d := range dirs {
		if !r.RoomHasExitEdge(d.exitC) {
			continue
		}
		adj, ok := engine.AdjacentRoomName(homeRoom, d.dx, d.dy)
		if !ok {
			continue
		}
		if fallbackAny == "" {
			fallbackAny = adj
		}
		nr := world.GetRoom(adj)
		if nr == nil {
			continue
		}
		_, owner := world.RoomOwner(adj)
		if owner != "" && owner != primaryOwner {
			return adj
		}
		if fallbackWithCtrl == "" {
			world.RLock()
			for _, e := range nr.Entities {
				if e.Type == engine.StructureController {
					fallbackWithCtrl = adj
					break
				}
			}
			world.RUnlock()
		}
	}
	if fallbackWithCtrl != "" {
		return fallbackWithCtrl
	}
	return fallbackAny
}

func (s *viewerSession) openLocal(v localLaunch, room string, ignoreSaved bool) (*lua.LocalRunner, *lua.ViewerState) {
	s.stopRemote()
	s.stopLocal(ignoreSaved)
	s.warnings = nil
	roomName := launchRoomName(room)
	statePath := strings.TrimSpace(v.statePath)
	if ignoreSaved && statePath != "" {
		_ = os.Remove(statePath)
	}

	world, loadedSave := restoreSavedWorld(ignoreSaved, statePath, s.warn)
	if p, ok := newWorldPreset(v, loadedSave); ok {
		return s.openMatch(v, buildMatch(p, roomName, v.seed, v.strongholds, v.shape)), nil
	}

	loadWorldSource(loadedSave, v, world, s.warn)
	if loadedSave == nil {
		world.SetInvaders(true)             // new worlds get raids; a save keeps its own setting
		world.SetStrongholds(v.strongholds) // new worlds get strongholds by default; a save keeps its own setting
	}
	generateWorld(world, roomName, v.seed, v.shape, s.warn)

	runner := s.newRunner(v, world, roomName)
	_, migrated := v.source.(migratedDatabase)
	attachExisting := migrated || loadedSave != nil
	switch roster := v.bots.(type) {
	case embeddedBots:
		s.attachEmbedded(roster, runner, world, loadedSave, roomName, v.seed, attachExisting)
	case directoryBots:
		attachDirectories(roster, runner, world, roomName, v.seed, attachExisting, s.warn)
	}

	if loadedSave != nil {
		runner.ApplySavedBots(loadedSave)
	}
	if statePath != "" {
		runner.SetStatePath(statePath, 100)
	}
	s.localRunner = runner
	s.provider = runner
	if loadedSave != nil {
		return runner, loadedSave.Viewer
	}
	return runner, nil
}

// attachEmbedded starts the built-in bots of a launch that names no preset: the saved bots, or
// the starter at home (its owner's, for a save or migrated database) and the raider beside it.
func (s *viewerSession) attachEmbedded(roster embeddedBots, runner *lua.LocalRunner, world *engine.World, loadedSave *lua.SaveFile, roomName string, seed int64, attachExisting bool) {
	if attachSavedBots(runner, loadedSave, s.warn) {
		return
	}
	primaryOwner := "LuaBot"
	if attachExisting {
		_, ownerName := world.RoomOwner(roomName)
		if ownerName != "" {
			primaryOwner = ownerName
		}
		if err := runner.AttachEmbeddedBot(primaryOwner, roomName, bots.StarterFS, "starter"); err != nil {
			s.warn("failed to attach embedded starter bot for %q in %s: %v", primaryOwner, roomName, err)
		}
	} else {
		if err := runner.AddEmbeddedBot(primaryOwner, roomName, bots.StarterFS, "starter"); err != nil {
			s.warn("failed to spawn embedded starter bot: %v", err)
		}
	}

	// Optional competing Raider Lua bot in an adjacent connected room (default: "auto").
	attachRival(roster.rival, world, roomName, primaryOwner, seed, runner, s.warn)
}

// newWorldPreset is the preset a launch starts a new world as: the one its built-in bots name,
// when there is no save and the world is generated rather than read from a database.
func newWorldPreset(v localLaunch, save *lua.SaveFile) (matchPreset, bool) {
	roster, embedded := v.bots.(embeddedBots)
	_, generated := v.source.(generatedWorld)
	if save != nil || !embedded || !generated || roster.preset == "" {
		return matchPreset{}, false
	}
	return presetNamed(roster.preset)
}

// newRunner is a runner for world as the launch v sets it up: the built-in
// scripts, the timing window and the NPC scripts.
func (s *viewerSession) newRunner(v localLaunch, world *engine.World, room string) *lua.LocalRunner {
	runner := lua.NewLocalRunner(world, room)
	runner.SetEmbeddedScripts(embeddedScripts)
	runner.SetTickTimingWindow(v.timingWindow)
	useNPCScript(runner, engine.KeeperUserID, v.npcKeeper, s.warn)
	useNPCScript(runner, engine.InvaderUserID, v.npcInvader, s.warn)
	return runner
}

// openMatch drops the local simulation and its autosave and runs m's world,
// its bots on their scripts.
func (s *viewerSession) openMatch(v localLaunch, m builtMatch) *lua.LocalRunner {
	m.developColonies()
	s.stopRemote()
	s.stopLocal(true)
	s.warnings = nil
	statePath := strings.TrimSpace(v.statePath)
	if statePath != "" {
		_ = os.Remove(statePath)
	}
	runner := s.newRunner(v, m.world, m.home)
	for _, b := range m.bots {
		var err error
		switch fsys := embeddedScripts(b.script); {
		case b.dir != "":
			err = runner.AttachDirBot(b.name, b.room, b.dir)
		case fsys == nil:
			err = fmt.Errorf("no built-in script %q", b.script)
		default:
			err = runner.AttachEmbeddedBot(b.name, b.room, fsys, b.script)
		}
		if err != nil {
			s.warn("failed to start bot %q in %s: %v", b.name, b.room, err)
		}
	}
	if statePath != "" {
		runner.SetStatePath(statePath, 100)
	}
	s.localRunner, s.provider = runner, runner
	return runner
}

// openScene drops the local simulation and its autosave and runs scene e's world, which the
// scene builds on the new runner, its bots attached as it attaches them. It returns the bots, or
// the scene's error, which also warns: the world is left as far as the scene built it.
func (s *viewerSession) openScene(v localLaunch, e sceneEntry) (*lua.LocalRunner, []lua.SceneBot, error) {
	s.stopRemote()
	s.stopLocal(true)
	s.warnings = nil
	statePath := strings.TrimSpace(v.statePath)
	if statePath != "" {
		_ = os.Remove(statePath)
	}
	runner := s.newRunner(v, engine.NewWorld(), e.Room)
	attached, err := lua.BuildScene(runner, e.path, e.src, e.Func, sceneBots(), nil)
	if err != nil {
		s.warn("scene %q: %v", e.Title, err)
	}
	if statePath != "" {
		runner.SetStatePath(statePath, 100)
	}
	s.localRunner, s.provider = runner, runner
	return runner, attached, err
}

// embeddedScripts is the built-in script set of a name saves and the viewer use, a composition
// (bots.Composition) such as "starter" or "economy+defense+raid", or nil.
func embeddedScripts(name string) fs.FS {
	fsys, sub, err := bots.Composition(name)
	if err != nil || sub != name {
		return nil
	}
	return fsys
}

// restoreSavedWorld loads the save at statePath into a new world, unless
// ignoreSaved. A save that exists but cannot be read or imported is renamed to
// <statePath>.bad-<unix time> before the simulation starts fresh, so the first
// autosave does not overwrite it.
func restoreSavedWorld(ignoreSaved bool, statePath string, warn func(string, ...any)) (*engine.World, *lua.SaveFile) {
	world := engine.NewWorld()
	if ignoreSaved || statePath == "" {
		return world, nil
	}
	sf, err := lua.LoadSaveFile(statePath)
	if errors.Is(err, os.ErrNotExist) {
		return world, nil
	}
	if err == nil {
		if err = world.ImportState(sf.World); err == nil {
			log.Printf("restored world state from %q (tick %d, rooms %d)", statePath, world.GameTime, len(world.Rooms))
			return world, sf
		}
		world = engine.NewWorld() // the import may have stopped part way
	}
	bad := fmt.Sprintf("%s.bad-%d", statePath, time.Now().Unix())
	if mvErr := os.Rename(statePath, bad); mvErr != nil {
		warn("could not read save %q: %v; could not move it aside either (%v), so the next autosave will replace it", statePath, err, mvErr)
	} else {
		warn("could not read save %q: %v; moved it to %q and started a new world", statePath, err, bad)
	}
	return world, nil
}

// generateWorld makes a world with no rooms yet (no save, no db.json) the world of shape, warning
// when the launch room is not in it; a save or db.json without bounds gets the sectors holding its
// rooms.
func generateWorld(world *engine.World, room string, seed int64, shape presets.WorldShape, warn func(string, ...any)) {
	if len(world.RoomNames()) == 0 {
		if err := shape.Generate(world, seed, room); err != nil {
			warn("launch %v", err)
		}
	}
	presets.BoundWorld(world, seed)
	presets.EnsureNeighborhood(world, room, seed, 2)
}

func loadWorldSource(loadedSave *lua.SaveFile, v localLaunch, world *engine.World, warn func(string, ...any)) {
	if loadedSave == nil {
		switch dbPath := v.source.(type) {
		case migratedDatabase:
			if err := world.ImportFullDBJSON(string(dbPath)); err != nil {
				warn("local db migrate %q failed: %v (falling back to generated room)", dbPath, err)
			}
		case roomDatabase:
			if err := world.LoadFromDBJSON(string(dbPath)); err != nil {
				warn("local db load %q failed: %v (falling back to generated room)", dbPath, err)
			}
		}
	}
}

func attachRival(rival string, world *engine.World, roomName, primaryOwner string, seed int64, runner *lua.LocalRunner, warn func(string, ...any)) {
	if rivalSpec := strings.TrimSpace(rival); rivalSpec != "" {
		rivalRoom := ""
		if strings.EqualFold(rivalSpec, "auto") {
			rivalRoom = pickAutoRivalRoom(world, roomName, primaryOwner)
		} else {
			rivalRoom = strings.ToUpper(rivalSpec)
		}
		if err := presets.OutOfBounds(world, "rival room", rivalRoom); rivalRoom != "" && err != nil {
			warn("no competing raider bot: %v", err)
			return
		}
		if rivalRoom != "" && rivalRoom != roomName {
			if world.GetRoom(rivalRoom) == nil {
				world.GenerateRoom(rivalRoom, presets.RoomSeed(seed, rivalRoom))
			}
			_, rivalOwner := world.RoomOwner(rivalRoom)
			if rivalOwner == "" || rivalOwner == primaryOwner {
				rivalOwner = "RaiderBot"
			}
			if err := runner.AttachEmbeddedBot(rivalOwner, rivalRoom, bots.RaiderFS, "raider"); err != nil {
				warn("failed to attach competing raider bot for %q in %s: %v", rivalOwner, rivalRoom, err)
			} else {
				log.Printf("competing raider bot %q active in %s", rivalOwner, rivalRoom)
			}
		}
	}
}

func attachDirectories(roster directoryBots, runner *lua.LocalRunner, world *engine.World, roomName string, seed int64, attachExisting bool, warn func(string, ...any)) {
	for raw := range strings.SplitSeq(string(roster), ",") {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			continue
		}
		eqIdx := strings.IndexByte(entry, '=')
		if eqIdx <= 0 || eqIdx == len(entry)-1 {
			warn("ignoring malformed -bot entry %q (expected Name=Dir@Room)", entry)
			continue
		}
		botName := strings.TrimSpace(entry[:eqIdx])
		rest := strings.TrimSpace(entry[eqIdx+1:])
		botDir := rest
		botRoom := roomName
		if atIdx := strings.LastIndexByte(rest, '@'); atIdx >= 0 {
			botDir = strings.TrimSpace(rest[:atIdx])
			if r := strings.ToUpper(strings.TrimSpace(rest[atIdx+1:])); r != "" {
				botRoom = r
			}
		}
		if err := presets.OutOfBounds(world, "bot room", botRoom); err != nil {
			warn("ignoring -bot %q: %v", botName, err)
			continue
		}
		if world.GetRoom(botRoom) == nil {
			world.GenerateRoom(botRoom, presets.RoomSeed(seed, botRoom))
		}
		if attachExisting {
			if err := runner.AttachDirBot(botName, botRoom, botDir); err != nil {
				warn("failed to attach bot %q (%s@%s): %v", botName, botDir, botRoom, err)
			}
		} else {
			if err := runner.AddDirBot(botName, botRoom, botDir); err != nil {
				warn("failed to add bot %q (%s@%s): %v", botName, botDir, botRoom, err)
			}
		}
	}
}

// useNPCScript drives user's creeps with the Lua script src names, if any; the engine's own AI
// stays when the script cannot load.
func useNPCScript(runner *lua.LocalRunner, user, src string, warn func(string, ...any)) {
	if src == "" {
		return
	}
	fsys, err := bots.NPCScriptFS(user, src)
	if err == nil {
		err = runner.SetNPCScript(user, src, fsys)
	}
	if err != nil {
		warn("npc script %q: %v; using the built-in AI", src, err)
	}
}

// attachSavedBots runs the bots a save lists, as placed, replaced and removed in the viewer, and
// reports whether it listed any. A bot whose script does not load is not replaced by another:
// ApplySavedBots holds its saved state for the next start.
func attachSavedBots(runner *lua.LocalRunner, save *lua.SaveFile, warn func(string, ...any)) bool {
	if save == nil || len(save.Bots) == 0 {
		return false
	}
	for _, b := range save.Bots {
		if err := runner.AttachBot(b.Name, lua.BotScript{Dir: b.Dir, Embedded: b.Embedded}); err != nil {
			warn("failed to restore bot %q: %v; its Memory stays in the save until its script loads", b.Name, err)
		}
	}
	return true
}

// launchRoomName is the room a local simulation opens on: room, or W9N7.
func launchRoomName(room string) string {
	if name := strings.ToUpper(strings.TrimSpace(room)); name != "" {
		return name
	}
	return "W9N7"
}
