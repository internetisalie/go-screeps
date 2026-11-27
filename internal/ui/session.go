package ui

import (
	"context"
	"errors"
	"log"
	"os"
	"strings"
	"time"

	"go-screeps/bots"
	"go-screeps/internal/engine"
	"go-screeps/internal/iso"
	"go-screeps/internal/lua"
)

type viewerSession struct {
	appCtx      context.Context
	simCancel   context.CancelFunc
	onUpdate    func()
	provider    worldProvider
	localRunner *lua.LocalRunner
	cancel      context.CancelFunc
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
}

func (s *viewerSession) startTicks(period time.Duration) {
	ctx, cancel := context.WithCancel(s.appCtx)
	s.simCancel = cancel
	s.localRunner.Start(ctx, period, s.onUpdate)
}
func roomSeed(baseSeed int64, roomName string) int64 {
	h := baseSeed*1099511628211 ^ 1469598103934665603
	for i := 0; i < len(roomName); i++ {
		h ^= int64(roomName[i])
		h *= 1099511628211
	}
	return h
}

func ensureNeighborhood(w *engine.World, centerRoom string, baseSeed int64, radius int) {
	if w.GetRoom(centerRoom) == nil {
		w.GenerateRoom(centerRoom, roomSeed(baseSeed, centerRoom))
	}
	for _, rn := range iso.NeighborRoomNames(centerRoom, radius) {
		if w.GetRoom(rn) == nil {
			w.GenerateRoom(rn, roomSeed(baseSeed, rn))
		}
	}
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
		{engine.FIND_EXIT_TOP, 0, -1},
		{engine.FIND_EXIT_RIGHT, 1, 0},
		{engine.FIND_EXIT_BOTTOM, 0, 1},
		{engine.FIND_EXIT_LEFT, -1, 0},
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
				if e.Type == engine.STRUCTURE_CONTROLLER {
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
func (s *viewerSession) openLocal(v viewerApp, ignoreSaved bool) (*lua.LocalRunner, *lua.ViewerState) {
	s.stopLocal(ignoreSaved)
	roomName := strings.ToUpper(strings.TrimSpace(v.room))
	if roomName == "" {
		roomName = "W9N7"
	}
	world := engine.NewWorld()
	statePath := strings.TrimSpace(v.statePath)
	if ignoreSaved && statePath != "" {
		_ = os.Remove(statePath)
	}

	var loadedSave *lua.SaveFile
	if !ignoreSaved && statePath != "" {
		sf, err := lua.LoadSaveFile(statePath)
		if err == nil {
			if err := world.ImportState(sf.World); err != nil {
				log.Printf("failed to restore state from %q: %v", statePath, err)
			} else {
				loadedSave = sf
				log.Printf("restored world state from %q (tick %d, rooms %d)", statePath, world.GameTime, len(world.Rooms))
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			log.Printf("failed to load state file %q: %v (starting fresh)", statePath, err)
		}
	}

	if loadedSave == nil {
		dbPath := strings.TrimSpace(v.dbPath)
		if v.migrate {
			if dbPath == "" {
				log.Printf("local -migrate requires an explicit -db path (falling back to generated room)")
			} else if err := world.ImportFullDBJSON(dbPath); err != nil {
				log.Printf("local db migrate %q failed: %v (falling back to generated room)", dbPath, err)
			}
		} else if dbPath != "" {
			if err := world.LoadFromDBJSON(dbPath); err != nil {
				log.Printf("local db load %q failed: %v (falling back to generated room)", dbPath, err)
			}
		}
	}
	if world.GetRoom(roomName) == nil {
		ensureNeighborhood(world, roomName, v.seed, 2)
	} else {
		// Ensure full 5x5 neighborhood exists around the starting room (seamless multi-room rendering).
		ensureNeighborhood(world, roomName, v.seed, 2)
	}

	runner := lua.NewLocalRunner(world, roomName)
	attachExisting := v.migrate || loadedSave != nil
	if strings.TrimSpace(v.botSpec) == "" {
		primaryOwner := "LuaBot"
		if attachExisting {
			_, ownerName := world.RoomOwner(roomName)
			if ownerName != "" {
				primaryOwner = ownerName
			}
			if err := runner.AttachEmbeddedBot(primaryOwner, roomName, bots.StarterFS, "starter"); err != nil {
				log.Printf("failed to attach embedded starter bot for %q in %s: %v", primaryOwner, roomName, err)
			}
		} else {
			if err := runner.AddEmbeddedBot(primaryOwner, roomName, bots.StarterFS, "starter"); err != nil {
				log.Printf("failed to spawn embedded starter bot: %v", err)
			}
		}

		// Optional competing Raider Lua bot in an adjacent connected room (default: "auto").
		if rivalSpec := strings.TrimSpace(v.rival); rivalSpec != "" {
			rivalRoom := ""
			if strings.EqualFold(rivalSpec, "auto") {
				rivalRoom = pickAutoRivalRoom(world, roomName, primaryOwner)
			} else {
				rivalRoom = strings.ToUpper(rivalSpec)
			}
			if rivalRoom != "" && rivalRoom != roomName {
				if world.GetRoom(rivalRoom) == nil {
					world.GenerateRoom(rivalRoom, roomSeed(v.seed, rivalRoom))
				}
				_, rivalOwner := world.RoomOwner(rivalRoom)
				if rivalOwner == "" || rivalOwner == primaryOwner {
					rivalOwner = "RaiderBot"
				}
				if err := runner.AttachEmbeddedBot(rivalOwner, rivalRoom, bots.RaiderFS, "raider"); err != nil {
					log.Printf("failed to attach competing raider bot for %q in %s: %v", rivalOwner, rivalRoom, err)
				} else {
					log.Printf("competing raider bot %q active in %s", rivalOwner, rivalRoom)
				}
			}
		}
	} else {
		for _, raw := range strings.Split(v.botSpec, ",") {
			entry := strings.TrimSpace(raw)
			if entry == "" {
				continue
			}
			eqIdx := strings.IndexByte(entry, '=')
			if eqIdx <= 0 || eqIdx == len(entry)-1 {
				log.Printf("ignoring malformed -bot entry %q (expected Name=Dir@Room)", entry)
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
			if world.GetRoom(botRoom) == nil {
				world.GenerateRoom(botRoom, v.seed)
			}
			if attachExisting {
				if err := runner.AttachDirBot(botName, botRoom, botDir); err != nil {
					log.Printf("failed to attach bot %q (%s@%s): %v", botName, botDir, botRoom, err)
				}
			} else {
				if err := runner.AddDirBot(botName, botRoom, botDir); err != nil {
					log.Printf("failed to add bot %q (%s@%s): %v", botName, botDir, botRoom, err)
				}
			}
		}
	}

	if loadedSave != nil {
		for uname, mem := range loadedSave.Memories {
			runner.ApplyBotMemory(uname, mem)
		}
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
