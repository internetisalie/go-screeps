package lua

import (
	"context"
	"fmt"
	"io/fs"
	"log"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go-screeps/internal/engine"
	"go-screeps/internal/screeps"
)

// EmpireStats holds high-level telemetry for the top Empire bar (UC-4.2).
type EmpireStats struct {
	Colonies    int
	Rooms       int
	Creeps      int
	GCLLevel    int
	GCLProgress int
	GCLTotal    int
	// EnergyIn and EnergyOut are the primary bot's energy harvested and spent per tick,
	// averaged over the last EnergyTicks ticks (at most energyWindow; 0 before two ticks).
	EnergyIn, EnergyOut float64
	EnergyTicks         int
	// Credits is the primary bot's credits in millicredits, and CreditRate its gain per 100
	// ticks over the last CreditTicks ticks (at most CreditRateWindow; 0 before two samples).
	Credits     int64
	CreditRate  float64
	CreditTicks int64
}

// energyWindow is how many ticks the top bar's energy rates average over.
const energyWindow = 100

// energySample is the primary bot's energy ledger after a tick.
type energySample struct {
	tick   int64
	ledger engine.EnergyLedger
}

// LocalRunner orchestrates an engine.World and one or more sandboxed Lua BotVMs.
type LocalRunner struct {
	world *engine.World

	stepMu  sync.Mutex
	timings atomic.Pointer[tickWindow]
	metrics runnerMetrics
	// bots and npcs change under stepMu and listMu both, so the viewer can read
	// them under listMu alone while a bot stopped in the debugger holds stepMu.
	listMu sync.RWMutex
	bots   []*BotVM
	npcs   []*NPCScript

	// debugMu guards the debugger session (debug.go) and its state.
	debugMu        sync.Mutex
	debug          *debugSession
	debugConnected bool
	debugStop      *DebugStop
	// lastEventID is the newest world event copied into the bot logs.
	lastEventID uint64
	// energy holds the primary bot's ledger after each of the last energyWindow+1 ticks,
	// oldest first, under stateMu.
	energy []energySample
	// finance holds each bot's finance samples by user ID, oldest first, under stateMu.
	finance map[string][]FinanceSample
	// manufacturing holds each bot's producers' samples by user ID and producer key, under
	// stateMu (manufacturing.go).
	manufacturing map[string]map[string]*ProducerHistory
	// traffic is where creeps stood over the last TrafficWindow ticks (Traffic).
	traffic trafficLog
	flows   flowLog

	stateMu     sync.RWMutex
	activeRoom  string
	tickPeriod  time.Duration
	paused      bool
	savePath    string
	saveEvery   int
	summaries   []BotSummary
	viewerState *ViewerState
	loopCancel  context.CancelFunc
	onUpdate    func() // Start's, called when the debugger's state changes
	// embedded holds the built-in script sets by name (SetEmbeddedScripts).
	embedded func(string) fs.FS

	loopWg   sync.WaitGroup
	periodCh chan time.Duration
}

// NewLocalRunner creates a LocalRunner driving world, initially viewing activeRoom.
func NewLocalRunner(world *engine.World, activeRoom string) *LocalRunner {
	if world == nil {
		world = engine.NewWorld()
	}
	return &LocalRunner{
		world:      world,
		activeRoom: strings.ToUpper(strings.TrimSpace(activeRoom)),
		tickPeriod: 200 * time.Millisecond,
		periodCh:   make(chan time.Duration, 1),
	}
}

// World returns the underlying simulation world.
func (r *LocalRunner) World() *engine.World {
	return r.world
}

// Bots returns a copy of the registered BotVM slice.
func (r *LocalRunner) Bots() []*BotVM {
	r.listMu.RLock()
	defer r.listMu.RUnlock()
	out := make([]*BotVM, len(r.bots))
	copy(out, r.bots)
	return out
}

// AddEmbeddedBot spawns username in roomName and loads its Lua scripts from fsys/subdir.
func (r *LocalRunner) AddEmbeddedBot(username, roomName string, fsys fs.FS, subdir string) error {
	r.stepMu.Lock()
	defer r.stepMu.Unlock()

	roomName = strings.ToUpper(strings.TrimSpace(roomName))
	if _, err := r.world.SpawnBot(username, roomName); err != nil {
		return fmt.Errorf("spawn bot %q in %q: %w", username, roomName, err)
	}
	userID := r.world.EnsureUser(username)

	vm := NewBotVM(username, userID)
	if err := vm.LoadFS(fsys, subdir); err != nil {
		vm.Close()
		return fmt.Errorf("load embedded bot %q: %w", username, err)
	}
	r.listMu.Lock()
	r.bots = append(r.bots, vm)
	r.listMu.Unlock()

	r.stateMu.Lock()
	if r.activeRoom == "" {
		r.activeRoom = roomName
	}
	r.stateMu.Unlock()

	return nil
}

// AddDirBot spawns username in roomName and loads its Lua scripts from a local directory with hot-reload.
func (r *LocalRunner) AddDirBot(username, roomName, dir string) error {
	r.stepMu.Lock()
	defer r.stepMu.Unlock()

	roomName = strings.ToUpper(strings.TrimSpace(roomName))
	if _, err := r.world.SpawnBot(username, roomName); err != nil {
		return fmt.Errorf("spawn bot %q in %q: %w", username, roomName, err)
	}
	userID := r.world.EnsureUser(username)

	vm := NewBotVM(username, userID)
	if err := vm.LoadDir(dir); err != nil {
		vm.Close()
		return fmt.Errorf("load dir bot %q: %w", username, err)
	}
	r.listMu.Lock()
	r.bots = append(r.bots, vm)
	r.listMu.Unlock()

	r.stateMu.Lock()
	if r.activeRoom == "" {
		r.activeRoom = roomName
	}
	r.stateMu.Unlock()

	return nil
}

// existingBotUserInRoom checks whether username already owns a spawn or controller in roomName.
func (r *LocalRunner) existingBotUserInRoom(username, roomName string) (string, bool) {
	r.world.RLock()
	defer r.world.RUnlock()

	var userID string
	if r.world.UserByName != nil {
		userID = r.world.UserByName[username]
	}
	if userID == "" {
		for id, name := range r.world.Users {
			if name == username {
				userID = id
				break
			}
		}
	}
	if userID == "" {
		return "", false
	}

	room := r.world.Rooms[roomName]
	if room == nil {
		return "", false
	}
	for _, e := range room.Entities {
		if e.User == userID && (e.Type == engine.StructureSpawn || e.Type == engine.StructureController) {
			return userID, true
		}
	}
	return "", false
}

// AttachEmbeddedBot attaches an embedded Lua bot to an existing owned room/user (e.g. imported via
// ImportFullDBJSON) without overwriting existing structures, or falls back to SpawnBot if unowned.
func (r *LocalRunner) AttachEmbeddedBot(username, roomName string, fsys fs.FS, subdir string) error {
	r.stepMu.Lock()
	defer r.stepMu.Unlock()

	roomName = strings.ToUpper(strings.TrimSpace(roomName))
	userID, exists := r.existingBotUserInRoom(username, roomName)
	if !exists {
		if _, err := r.world.SpawnBot(username, roomName); err != nil {
			return fmt.Errorf("spawn bot %q in %q: %w", username, roomName, err)
		}
		userID = r.world.EnsureUser(username)
	}

	vm := NewBotVM(username, userID)
	if err := vm.LoadFS(fsys, subdir); err != nil {
		vm.Close()
		return fmt.Errorf("load embedded bot %q: %w", username, err)
	}
	r.listMu.Lock()
	r.bots = append(r.bots, vm)
	r.listMu.Unlock()

	r.stateMu.Lock()
	if r.activeRoom == "" {
		r.activeRoom = roomName
	}
	r.stateMu.Unlock()

	return nil
}

// AttachDirBot attaches a disk-loaded Lua bot (with hot-reload) to an existing owned room/user
// without overwriting existing structures, or falls back to SpawnBot if unowned.
func (r *LocalRunner) AttachDirBot(username, roomName, dir string) error {
	r.stepMu.Lock()
	defer r.stepMu.Unlock()

	roomName = strings.ToUpper(strings.TrimSpace(roomName))
	userID, exists := r.existingBotUserInRoom(username, roomName)
	if !exists {
		if _, err := r.world.SpawnBot(username, roomName); err != nil {
			return fmt.Errorf("spawn bot %q in %q: %w", username, roomName, err)
		}
		userID = r.world.EnsureUser(username)
	}

	vm := NewBotVM(username, userID)
	if err := vm.LoadDir(dir); err != nil {
		vm.Close()
		return fmt.Errorf("load dir bot %q: %w", username, err)
	}
	r.listMu.Lock()
	r.bots = append(r.bots, vm)
	r.listMu.Unlock()

	r.stateMu.Lock()
	if r.activeRoom == "" {
		r.activeRoom = roomName
	}
	r.stateMu.Unlock()

	return nil
}

// StepTick runs all bots for the current tick and then advances the simulation world by 1 tick.
func (r *LocalRunner) StepTick() {
	if r.debugStopped() {
		return // the tick in progress holds stepMu until the bot is continued
	}
	r.step(false)
}

// step runs one tick, timing each phase for the profiler (Metrics) and, when
// enabled, the -tick-timings log.
func (r *LocalRunner) step(background bool) bool {
	start := time.Now()
	r.stepMu.Lock()
	defer r.stepMu.Unlock()
	if background && r.Paused() {
		return false
	}
	locked := time.Now()
	r.world.RLock()
	tick := r.world.GameTime
	r.world.RUnlock()
	window := r.timings.Load()
	var samples []botSample
	if window != nil {
		for len(window.perBot) < len(r.bots) {
			window.perBot = append(window.perBot, botSample{})
		}
		samples = window.perBot
	}
	r.runBotsLocked(samples)
	botsDone := time.Now()
	r.world.Step()
	r.logWorldEventsLocked()
	r.recordEnergyLocked()
	r.recordFinanceLocked()
	r.recordManufacturingLocked()
	r.recordTrafficLocked()
	r.recordFlowsLocked()
	worldDone := time.Now()
	r.refreshSummariesLocked()
	summariesDone := time.Now()
	saved := r.autosaveLocked()
	end := time.Now()
	sample := TickSample{Tick: tick, Start: start, End: end, Lock: locked.Sub(start), Bots: botsDone.Sub(locked), World: worldDone.Sub(botsDone), Summaries: summariesDone.Sub(worldDone), Autosave: end.Sub(summariesDone)}
	r.metrics.record(sample, r.bots, r.npcs)
	if window != nil {
		window.add(sample, saved)
	}
	return true
}

func (r *LocalRunner) runBotsLocked(samples []botSample) {
	run := func(i int) {
		vm := r.bots[i]
		if samples == nil {
			_ = vm.RunTick(r.world)
			return
		}
		samples[i].run(vm, r.world)
	}
	if len(r.bots) == 1 {
		run(0)
	} else if len(r.bots) > 1 {
		var wg sync.WaitGroup
		wg.Add(len(r.bots))
		for i := range r.bots {
			go func() {
				defer wg.Done()
				run(i)
			}()
		}
		wg.Wait()
	}
}

func (r *LocalRunner) autosaveLocked() bool {
	r.stateMu.RLock()
	savePath := r.savePath
	saveEvery := r.saveEvery
	r.stateMu.RUnlock()
	if savePath != "" && saveEvery > 0 {
		r.world.RLock()
		tick := r.world.GameTime
		r.world.RUnlock()
		if tick%int64(saveEvery) == 0 {
			if err := r.saveStateLocked(savePath); err != nil {
				log.Printf("save state %q at tick %d: %v", savePath, tick, err)
			}
			return true
		}
	}
	return false
}

// Start launches the background simulation loop, calling onUpdate after each stepped tick.
// The loop stops when ctx is cancelled or Close() is called.
func (r *LocalRunner) Start(ctx context.Context, tickPeriod time.Duration, onUpdate func()) {
	if tickPeriod <= 0 {
		tickPeriod = 200 * time.Millisecond
	}
	r.SetTickPeriod(tickPeriod)

	loopCtx, cancel := context.WithCancel(ctx)
	r.stateMu.Lock()
	if r.loopCancel != nil {
		r.loopCancel()
	}
	r.loopCancel = cancel
	r.onUpdate = onUpdate
	r.stateMu.Unlock()

	r.loopWg.Go(func() {
		defer cancel()

		r.stateMu.RLock()
		period := r.tickPeriod
		r.stateMu.RUnlock()

		ticker := time.NewTicker(period)
		defer ticker.Stop()

		for {
			// Uncapped "Max" mode (period <= 2ms): run as fast as CPU allows without OS timer coalescing.
			if period <= 2*time.Millisecond {
				select {
				case <-loopCtx.Done():
					return
				case newPeriod := <-r.periodCh:
					if newPeriod > 0 {
						period = newPeriod
						ticker.Reset(period)
					}
					continue
				default:
				}
				if r.Paused() {
					if !r.waitPaused(loopCtx, &period, ticker) {
						return
					}
					continue
				}

				r.stepAndNotify(onUpdate)
				continue
			}

			select {
			case <-loopCtx.Done():
				return
			case newPeriod := <-r.periodCh:
				if newPeriod > 0 {
					period = newPeriod
					ticker.Reset(period)
				}
			case <-ticker.C:
				if r.Paused() {
					continue
				}
				r.stepAndNotify(onUpdate)
			}
		}
	})
}

// SetTickPeriod updates the simulation tick interval.
func (r *LocalRunner) SetTickPeriod(d time.Duration) {
	if d <= 0 {
		return
	}
	r.stateMu.Lock()
	r.tickPeriod = d
	r.stateMu.Unlock()

	select {
	case r.periodCh <- d:
	default:
		// Replace any unread pending update.
		select {
		case <-r.periodCh:
		default:
		}
		select {
		case r.periodCh <- d:
		default:
		}
	}
}

// SetPaused pauses or resumes the background simulation loop.
func (r *LocalRunner) SetPaused(paused bool) {
	// Waiting for the tick in progress would wait for a bot stopped in the
	// debugger; the flag alone stops the next tick.
	if r.lockStep() == nil {
		defer r.stepMu.Unlock()
	}
	r.stateMu.Lock()
	r.paused = paused
	r.stateMu.Unlock()
}

// Paused reports whether the background simulation loop is paused.
func (r *LocalRunner) Paused() bool {
	r.stateMu.RLock()
	defer r.stateMu.RUnlock()
	return r.paused
}

// SwitchRoom changes the active room returned by Snapshot().
func (r *LocalRunner) SwitchRoom(room string) {
	r.stateMu.Lock()
	r.activeRoom = strings.ToUpper(strings.TrimSpace(room))
	r.stateMu.Unlock()
}

// EmpireStats returns high-level colony, room, creep, and primary bot GCL telemetry.
func (r *LocalRunner) EmpireStats() EmpireStats {
	r.listMu.RLock()
	var primaryUser string
	if len(r.bots) > 0 {
		primaryUser = r.bots[0].UserID
	}
	r.listMu.RUnlock()

	st := EmpireStats{GCLLevel: 1, GCLTotal: engine.GCLMultiply}
	if primaryUser != "" {
		st.Credits = r.world.Credits(primaryUser)
		st.CreditRate, st.CreditTicks = r.CreditRate(primaryUser)
	}
	r.world.RLock()
	defer r.world.RUnlock()
	st.Rooms = len(r.world.Rooms)
	for _, rm := range r.world.Rooms {
		for _, e := range rm.Entities {
			if e.Type == engine.TypeCreep {
				st.Creeps++
			} else if e.Type == engine.StructureController && e.User != "" {
				st.Colonies++
			}
		}
	}
	if primaryUser != "" {
		st.GCLLevel, st.GCLProgress, st.GCLTotal = r.world.UserGCLInfoLocked(primaryUser)
	}
	r.stateMu.RLock()
	if n := len(r.energy); n >= 2 {
		first, last := r.energy[0], r.energy[n-1]
		ticks := float64(last.tick - first.tick)
		st.EnergyTicks = int(ticks)
		st.EnergyIn = float64(last.ledger.Harvested-first.ledger.Harvested) / ticks
		st.EnergyOut = float64(last.ledger.Spent-first.ledger.Spent) / ticks
	}
	r.stateMu.RUnlock()
	return st
}

// recordEnergyLocked keeps the primary bot's ledger after a tick (caller holds stepMu).
// A ledger lower than the last one means the world was replaced, and starts the window over.
func (r *LocalRunner) recordEnergyLocked() {
	if len(r.bots) == 0 {
		return
	}
	r.world.RLock()
	s := energySample{tick: r.world.GameTime}
	r.world.RUnlock()
	s.ledger = r.world.EnergyLedger(r.bots[0].UserID)
	r.stateMu.Lock()
	defer r.stateMu.Unlock()
	if n := len(r.energy); n > 0 {
		if last := r.energy[n-1]; s.tick <= last.tick || s.ledger.Harvested < last.ledger.Harvested || s.ledger.Spent < last.ledger.Spent {
			r.energy = r.energy[:0]
		}
	}
	r.energy = append(r.energy, s)
	if len(r.energy) > energyWindow+1 {
		r.energy = append(r.energy[:0], r.energy[len(r.energy)-energyWindow-1:]...)
	}
}

// FindEntityRoom returns the room name currently containing entityID (used for cross-room creep following).
func (r *LocalRunner) FindEntityRoom(entityID string) string {
	if entityID == "" {
		return ""
	}
	r.world.RLock()
	defer r.world.RUnlock()
	for name, rm := range r.world.Rooms {
		if _, ok := rm.Entities[entityID]; ok {
			return name
		}
	}
	return ""
}

// Snapshot returns an immutable RoomSnapshot of the currently active room.
func (r *LocalRunner) Snapshot() screeps.RoomSnapshot {
	r.stateMu.RLock()
	room := r.activeRoom
	r.stateMu.RUnlock()
	return r.world.Snapshot(room)
}

// Logs aggregates buffered log lines from all registered bots.
func (r *LocalRunner) Logs() []string {
	r.listMu.RLock()
	bots := make([]*BotVM, len(r.bots))
	copy(bots, r.bots)
	r.listMu.RUnlock()

	var out []string
	for _, vm := range bots {
		out = append(out, vm.Logs()...)
	}
	return out
}

// Close stops any background simulation loop, persists state (if configured), and shuts down all BotVMs.
func (r *LocalRunner) Close() {
	r.DisconnectDebugger() // a stopped bot would hold the loop's last tick
	r.stateMu.Lock()
	cancel := r.loopCancel
	r.loopCancel = nil
	r.stateMu.Unlock()
	if cancel != nil {
		cancel()
	}
	r.loopWg.Wait()

	r.stepMu.Lock()
	defer r.stepMu.Unlock()

	r.stateMu.RLock()
	savePath := r.savePath
	r.stateMu.RUnlock()
	if savePath != "" {
		if err := r.saveStateLocked(savePath); err != nil {
			log.Printf("save state %q on close: %v", savePath, err)
		}
	}

	for _, vm := range r.bots {
		vm.Close()
	}
	r.listMu.Lock()
	r.bots = nil
	r.listMu.Unlock()
	for _, s := range r.npcs {
		s.Close()
	}
	r.listMu.Lock()
	r.npcs = nil
	r.listMu.Unlock()
}

// SetNPCScript drives user's NPC creeps with the Lua script in fsys (see NewNPCScript) in
// place of the engine's own AI; name labels its errors in the log.
func (r *LocalRunner) SetNPCScript(user, name string, fsys fs.FS) error {
	s, err := NewNPCScript(user, fsys)
	if err != nil {
		return err
	}
	s.OnError = func(msg string) { log.Printf("npc script %s: %s", name, msg) }
	r.stepMu.Lock()
	r.listMu.Lock()
	r.npcs = append(r.npcs, s)
	r.listMu.Unlock()
	r.stepMu.Unlock()
	r.world.SetNPCController(user, s)
	return nil
}

func (r *LocalRunner) waitPaused(ctx context.Context, period *time.Duration, ticker *time.Ticker) bool {
	timer := time.NewTimer(25 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case next := <-r.periodCh:
		if next > 0 {
			*period = next
			ticker.Reset(next)
		}
	case <-timer.C:
	}
	return true
}

func (r *LocalRunner) stepAndNotify(onUpdate func()) {
	if r.step(true) && onUpdate != nil {
		onUpdate()
	}
}

// BotLogs returns a copy of username's recent log, oldest first, or nil for a
// bot the runner does not have.
func (r *LocalRunner) BotLogs(username string) []LogEntry {
	r.listMu.RLock()
	defer r.listMu.RUnlock()
	for _, vm := range r.bots {
		if vm != nil && vm.Username == username {
			return vm.LogEntries()
		}
	}
	for _, s := range r.npcs {
		if s.Name() == username {
			return s.LogEntries()
		}
	}
	return nil
}

// NPCScripts are the NPC scripts the runner drives NPCs with.
func (r *LocalRunner) NPCScripts() []*NPCScript {
	r.listMu.RLock()
	defer r.listMu.RUnlock()
	return slices.Clone(r.npcs)
}
