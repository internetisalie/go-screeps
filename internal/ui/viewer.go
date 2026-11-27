package ui

import (
	"context"
	"errors"
	"log"
	"math"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"go-screeps/bots"
	"go-screeps/internal/engine"
	"go-screeps/internal/iso"
	"go-screeps/internal/lua"
	"go-screeps/internal/screeps"

	"github.com/bankai-tensei/gowaku"
	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/input"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/field"
)

type worldProvider interface {
	Snapshot() screeps.RoomSnapshot
	SwitchRoom(room string)
}

var localSpeeds = []struct {
	label  string
	period time.Duration
}{
	{label: "1x", period: 250 * time.Millisecond},
	{label: "2x", period: 125 * time.Millisecond},
	{label: "5x", period: 50 * time.Millisecond},
	{label: "10x", period: 25 * time.Millisecond},
	{label: "25x", period: 10 * time.Millisecond},
	{label: "Max", period: 1 * time.Millisecond},
}

type viewerApp struct {
	core.StatefulBase
	serverURL  string
	username   string
	password   string
	room       string
	local      bool
	migrate    bool
	dbPath     string
	statePath  string
	botSpec    string
	rival      string
	tickPeriod time.Duration
	seed       int64
}

type creepAnim struct {
	prevX, prevY float32
	curX, curY   float32
}

type viewerState struct {
	core.StateBase
	cfg         viewerApp
	appCtx      context.Context
	simCancel   context.CancelFunc
	onUpdate    func()
	provider    worldProvider
	localRunner *lua.LocalRunner
	cancel      context.CancelFunc
	snap        screeps.RoomSnapshot
	cam         iso.Camera
	painter     *iso.Painter
	signal      layout.RepaintSignal
	roomCtrl    *field.InputController
	initRoom    string
	speedIdx    int

	anims      map[string]creepAnim
	creepPos   map[string][2]float32
	lastTick   int64
	tickAt     time.Time
	tickPeriod time.Duration
	uiPending  atomic.Bool
	uiTrailing atomic.Bool
	uiDirty    atomic.Bool
	lastUISync atomic.Int64 // unix nanos of last UI snapshot apply

	dragging  bool
	orbiting  bool
	dragMoved bool
	lastPos   geom.Offset
	downPos   geom.Offset

	// SB-1 & SB-2 UI state
	zenMode          bool
	followCam        bool
	selectedStackIdx int
	openMemoryID     string
	hoverRoom        string
	hoverMinimapRoom string
	collapseEvents   bool
	collapseMinimap  bool
}

func (v viewerApp) CreateState() core.State {
	initTick := 250 * time.Millisecond
	if v.local && v.tickPeriod > 0 {
		initTick = v.tickPeriod
	}
	speedIdx := 0
	for i, spd := range localSpeeds {
		if spd.period == initTick {
			speedIdx = i
			break
		}
	}

	s := &viewerState{
		cfg:        v,
		cam:        iso.NewCamera(),
		roomCtrl:   &field.InputController{},
		initRoom:   v.room,
		speedIdx:   speedIdx,
		anims:      make(map[string]creepAnim),
		creepPos:   make(map[string][2]float32),
		tickPeriod: initTick,
	}
	s.painter = &iso.Painter{Snap: &s.snap, Cam: &s.cam, CreepPos: s.creepPos, ShowVisuals: true}

	ctx, cancel := context.WithCancel(context.Background())
	s.appCtx = ctx
	s.cancel = cancel

	var scheduleUI func()
	scheduleUI = func() {
		if ctx.Err() != nil {
			return
		}
		// Coalesce UI refreshes (leading + trailing) so high-speed simulation never backlogs
		// Cocoa/Metal VSync while guaranteeing the latest snapshot is never silently dropped.
		const minInterval = int64(16 * time.Millisecond)
		elapsed := time.Now().UnixNano() - s.lastUISync.Load()
		if elapsed < minInterval {
			if s.uiTrailing.CompareAndSwap(false, true) {
				delay := time.Duration(minInterval - elapsed)
				time.AfterFunc(delay, func() {
					s.uiTrailing.Store(false)
					scheduleUI()
				})
			}
			return
		}
		s.uiDirty.Store(true)
		if !s.uiPending.CompareAndSwap(false, true) {
			return
		}
		gowaku.Post(func() {
			if ctx.Err() != nil {
				s.uiPending.Store(false)
				return
			}
			s.uiDirty.Store(false)
			s.lastUISync.Store(time.Now().UnixNano())
			s.SetState(func() {
				if s.provider != nil {
					s.applySnapshot(s.provider.Snapshot())
				}
			})
			s.signal.Notify()
			s.uiPending.Store(false)
			if s.uiDirty.Load() {
				scheduleUI()
			}
		})
	}
	s.onUpdate = scheduleUI

	if v.local {
		s.startLocalSim(false)
	} else {
		client := screeps.NewClient(v.serverURL, v.username, v.password, s.onUpdate)
		s.provider = client
		go client.Start(ctx, v.room)
	}

	// 60 FPS ease ticker when creeps are mid-step
	go func() {
		ticker := time.NewTicker(16 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				gowaku.Post(func() {
					if ctx.Err() != nil {
						return
					}
					if s.updateCreepPositions() {
						s.signal.Notify()
					}
				})
			}
		}
	}()

	return s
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

func (s *viewerState) startLocalSim(ignoreSaved bool) {
	v := s.cfg
	if ignoreSaved && !v.migrate && strings.TrimSpace(v.dbPath) == "" {
		// Fresh procedural reset: advance seed so each Reset creates a new varied world.
		s.cfg.seed = time.Now().UnixNano()
		v = s.cfg
	}

	if s.simCancel != nil {
		s.simCancel()
		s.simCancel = nil
	}
	if s.localRunner != nil {
		if ignoreSaved {
			// Clear savePath before closing so Close() doesn't re-write the old state.
			s.localRunner.SetStatePath("", 0)
		}
		s.localRunner.Close()
		s.localRunner = nil
	}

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
		if vs := loadedSave.Viewer; vs != nil {
			if vs.Room != "" && world.GetRoom(vs.Room) != nil {
				runner.SwitchRoom(vs.Room)
				s.initRoom = vs.Room
			}
			if vs.SpeedIdx >= 0 && vs.SpeedIdx < len(localSpeeds) {
				s.speedIdx = vs.SpeedIdx
				s.tickPeriod = localSpeeds[vs.SpeedIdx].period
			}
			runner.SetPaused(vs.Paused)
			s.painter.ShowVisuals = vs.ShowVisuals
			if vs.Zoom > 0 {
				s.cam.PanX = vs.PanX
				s.cam.PanY = vs.PanY
				s.cam.Zoom = vs.Zoom
				s.cam.SetYaw(vs.Yaw)
				s.cam.Fitted = true
			}
		}
	}
	if statePath != "" {
		runner.SetStatePath(statePath, 100)
	}

	s.cam.SelectedX = -1
	s.cam.SelectedY = -1
	s.cam.FollowID = ""
	s.anims = make(map[string]creepAnim)
	s.creepPos = make(map[string][2]float32)
	s.painter.CreepPos = s.creepPos
	s.painter.ClearUnitTracking()
	s.lastTick = 0
	s.tickAt = time.Time{}

	simCtx, simCancel := context.WithCancel(s.appCtx)
	s.simCancel = simCancel
	s.localRunner = runner
	s.provider = runner
	runner.RefreshSummaries()
	s.syncViewerState()
	s.applySnapshot(runner.Snapshot())
	runner.Start(simCtx, s.tickPeriod, s.onUpdate)
}

func (s *viewerState) syncViewerState() {
	if s.localRunner == nil {
		return
	}
	room := s.snap.Room
	if room == "" {
		room = s.initRoom
	}
	s.localRunner.SetViewerState(lua.ViewerState{
		Room:        room,
		PanX:        s.cam.PanX,
		PanY:        s.cam.PanY,
		Zoom:        s.cam.Zoom,
		Yaw:         s.cam.YawRadians(),
		SpeedIdx:    s.speedIdx,
		Paused:      s.localRunner.Paused(),
		ShowVisuals: s.painter.ShowVisuals,
	})
}

func (s *viewerState) applySnapshot(newSnap screeps.RoomSnapshot) {
	s.snap = newSnap
	if s.localRunner != nil {
		s.syncViewerState()
		w := s.localRunner.World()
		names := iso.NeighborRoomNames(newSnap.Room, 2)
		neighbors := make([]*screeps.RoomSnapshot, 0, len(names))
		for _, rn := range names {
			if rn == newSnap.Room {
				continue
			}
			if w.GetRoom(rn) != nil {
				ns := w.Snapshot(rn)
				neighbors = append(neighbors, &ns)
			}
		}
		s.painter.Neighbors = neighbors
	}
	if newSnap.GameTime != s.lastTick && newSnap.GameTime > 0 {
		now := time.Now()
		if !s.tickAt.IsZero() && s.lastTick > 0 && newSnap.GameTime > s.lastTick {
			deltaTicks := newSnap.GameTime - s.lastTick
			dt := now.Sub(s.tickAt)
			perTick := dt / time.Duration(deltaTicks)
			if perTick >= 500*time.Microsecond && perTick <= 2*time.Second {
				s.tickPeriod = (s.tickPeriod*3 + perTick) / 4
			}
		}
		s.tickAt = now
		s.lastTick = newSnap.GameTime

		nextAnims := make(map[string]creepAnim, len(newSnap.Objects))
		addRoomCreeps := func(objs []screeps.RoomObject) {
			for _, obj := range objs {
				if obj.Type != "creep" && obj.Type != "powerCreep" {
					continue
				}
				nx, ny := float32(obj.X), float32(obj.Y)
				if old, ok := s.anims[obj.ID]; ok && math.Abs(float64(nx-old.curX)) <= 1 && math.Abs(float64(ny-old.curY)) <= 1 {
					nextAnims[obj.ID] = creepAnim{prevX: old.curX, prevY: old.curY, curX: nx, curY: ny}
				} else {
					nextAnims[obj.ID] = creepAnim{prevX: nx, prevY: ny, curX: nx, curY: ny}
				}
			}
		}
		addRoomCreeps(newSnap.Objects)
		for _, nb := range s.painter.Neighbors {
			if nb != nil {
				addRoomCreeps(nb.Objects)
			}
		}
		s.anims = nextAnims
		for id := range s.creepPos {
			if _, alive := nextAnims[id]; !alive {
				delete(s.creepPos, id)
			}
		}
	}
	s.updateCreepPositions()
	if s.cam.FollowID != "" {
		found := false
		for _, obj := range s.snap.Objects {
			if obj.ID == s.cam.FollowID {
				s.cam.SelectedX = obj.X
				s.cam.SelectedY = obj.Y
				if s.followCam {
					s.cam.CenterOnTile(obj.X, obj.Y)
				}
				found = true
				break
			}
		}
		if !found {
			if s.followCam && s.localRunner != nil {
				if nextRoom := s.localRunner.FindEntityRoom(s.cam.FollowID); nextRoom != "" && nextRoom != s.snap.Room {
					followID := s.cam.FollowID
					s.switchRoom(nextRoom)
					s.cam.FollowID = followID
					s.followCam = true
					return
				}
			}
			s.cam.FollowID = ""
			s.followCam = false
		}
	}
}

func (s *viewerState) updateCreepPositions() bool {
	if len(s.anims) == 0 || s.tickAt.IsZero() {
		return false
	}
	rawT := float32(time.Since(s.tickAt)) / float32(s.tickPeriod)
	if rawT > 1 {
		rawT = 1
	}
	// Smoothstep easing
	ease := rawT * rawT * (3 - 2*rawT)
	moving := false
	for id, a := range s.anims {
		if a.prevX != a.curX || a.prevY != a.curY {
			if rawT < 1 {
				moving = true
			}
			s.creepPos[id] = [2]float32{
				a.prevX + (a.curX-a.prevX)*ease,
				a.prevY + (a.curY-a.prevY)*ease,
			}
		} else {
			s.creepPos[id] = [2]float32{a.curX, a.curY}
		}
	}
	return moving
}

func (s *viewerState) Dispose() {
	if s.localRunner != nil {
		s.syncViewerState()
	}
	if s.simCancel != nil {
		s.simCancel()
	}
	if s.cancel != nil {
		s.cancel()
	}
	if s.localRunner != nil {
		s.localRunner.Close()
	}
}

func (s *viewerState) switchRoom(name string) {
	name = strings.ToUpper(strings.TrimSpace(name))
	if name == "" {
		return
	}
	s.cam.SelectedX = -1
	s.cam.SelectedY = -1
	s.cam.FollowID = ""
	s.anims = make(map[string]creepAnim)
	s.creepPos = make(map[string][2]float32)
	s.painter.CreepPos = s.creepPos
	s.painter.ClearUnitTracking()
	s.provider.SwitchRoom(name)
	if s.localRunner != nil {
		s.SetState(func() {
			s.applySnapshot(s.provider.Snapshot())
		})
		s.signal.Notify()
	}
}

func (s *viewerState) recenterOnPan() {
	if s.localRunner == nil || s.snap.Room == "" {
		return
	}
	rdx, rdy := s.cam.ViewportRoomShift()
	if rdx == 0 && rdy == 0 {
		return
	}
	newRoom, ok := engine.AdjacentRoomName(s.snap.Room, rdx, rdy)
	if !ok || newRoom == "" || newRoom == s.snap.Room {
		return
	}
	w := s.localRunner.World()
	ensureNeighborhood(w, newRoom, s.cfg.seed, 2)
	s.cam.ShiftByRooms(rdx, rdy)
	s.cam.SelectedX = -1
	s.cam.SelectedY = -1
	s.cam.FollowID = ""
	s.provider.SwitchRoom(newRoom)
	s.SetState(func() {
		s.applySnapshot(s.provider.Snapshot())
	})
}

func (s *viewerState) handlePointer(e *core.PointerEvent) {
	switch e.Kind {
	case core.PointerDown:
		s.lastPos = e.Pos
		s.downPos = e.Pos
		s.dragMoved = false
		if e.Button == input.ButtonSecondary {
			s.orbiting = true
			s.dragging = false
		} else {
			s.dragging = true
			s.orbiting = false
		}
	case core.PointerMove:
		if s.orbiting {
			dx := e.Pos.X - s.lastPos.X
			s.lastPos = e.Pos
			s.SetState(func() {
				s.cam.OrbitYaw(-dx * 0.008)
			})
			s.signal.Notify()
			return
		}
		if !s.dragging {
			// Live tile hover tracking for Hover Quick-Inspect card (UC-3.1).
			if s.painter.LastSize.W > 0 {
				hitRoom, gx, gy, ok := s.cam.ScreenToWorldTile(e.Pos, s.painter.LastSize, &s.snap, s.painter.Neighbors)
				if !ok || (hitRoom != "" && hitRoom != s.snap.Room) {
					gx, gy, hitRoom = -1, -1, ""
				}
				if gx != s.cam.HoverX || gy != s.cam.HoverY || hitRoom != s.hoverRoom {
					s.SetState(func() {
						s.cam.HoverX = gx
						s.cam.HoverY = gy
						s.hoverRoom = hitRoom
					})
					s.signal.Notify()
				}
			}
			return
		}
		dx := e.Pos.X - s.lastPos.X
		dy := e.Pos.Y - s.lastPos.Y
		s.lastPos = e.Pos
		if e.Pos.Sub(s.downPos).Length() > 4 {
			s.dragMoved = true
			s.followCam = false
		}
		s.SetState(func() {
			s.cam.PanX += dx
			s.cam.PanY += dy
			s.recenterOnPan()
		})
		s.signal.Notify()
	case core.PointerUp, core.PointerCancel:
		wasClick := s.dragging && !s.dragMoved && e.Kind == core.PointerUp
		s.dragging = false
		s.orbiting = false
		if wasClick && s.painter.LastSize.W > 0 {
			if hitRoom, gx, gy, ok := s.cam.ScreenToWorldTile(e.Pos, s.painter.LastSize, &s.snap, s.painter.Neighbors); ok {
				if hitRoom != "" && hitRoom != s.snap.Room {
					s.switchRoom(hitRoom)
				}
				s.SetState(func() {
					s.cam.SelectedX = gx
					s.cam.SelectedY = gy
					s.selectedStackIdx = 0
					s.cam.FollowID = ""
					s.followCam = false
					for _, obj := range s.snap.Objects {
						if obj.X == gx && obj.Y == gy && (obj.Type == "creep" || obj.Type == "powerCreep") {
							s.cam.FollowID = obj.ID
							s.followCam = true
							s.cam.CenterOnTile(gx, gy)
							break
						}
					}
				})
				s.signal.Notify()
			}
		}
	case core.PointerScroll:
		if e.Modifiers&input.ModControl != 0 {
			if e.Scroll.Y > 0 {
				s.SetState(func() { s.cam.OrbitYaw(math.Pi / 2) })
				s.signal.Notify()
			} else if e.Scroll.Y < 0 {
				s.SetState(func() { s.cam.OrbitYaw(-math.Pi / 2) })
				s.signal.Notify()
			}
			return
		}
		factor := float32(1.0)
		if e.Scroll.Y > 0 {
			factor = 1.12
		} else if e.Scroll.Y < 0 {
			factor = 1 / 1.12
		}
		if factor != 1.0 {
			s.zoomAt(factor, e.Pos)
		}
	case core.PointerPinch:
		if e.Modifiers&input.ModControl == 0 && e.Pinch > 0 {
			s.zoomAt(e.Pinch, e.Pos)
		}
	}
}

func (s *viewerState) zoomAt(factor float32, anchor geom.Offset) {
	oldZoom := s.cam.Zoom
	newZoom := geom.Clamp32(oldZoom*factor, 0.4, 4.0)
	if newZoom == oldZoom {
		return
	}
	sz := s.painter.LastSize
	if sz.W > 0 && sz.H > 0 {
		cx := sz.W/2 + s.cam.PanX
		cy := sz.H/2 + s.cam.PanY
		scale := newZoom / oldZoom
		s.cam.PanX = anchor.X - (anchor.X-cx)*scale - sz.W/2
		s.cam.PanY = anchor.Y - (anchor.Y-cy)*scale - sz.H/2
	}
	s.SetState(func() {
		s.cam.Zoom = newZoom
	})
	s.signal.Notify()
}

func (s *viewerState) Build(ctx core.BuildContext) core.Widget {
	if w := gowaku.WindowOf(ctx); w != nil {
		setMainWindow(w)
	}
	th := basic.ThemeOf(ctx)
	return s.buildSB1(th)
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
