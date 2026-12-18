package ui

import (
	"context"
	"slices"
	"time"

	"go-screeps/internal/iso"
	"go-screeps/internal/lua"
	"go-screeps/internal/screeps"

	"github.com/bankai-tensei/gowaku"
	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/widgets/basic"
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
	room   string
	launch launchMode
	// remote and local are the server and the local simulation the Remote Server dialog switches
	// to, from the flags; launch is one of them.
	remote remoteLaunch
	local  localLaunch
}

type viewerState struct {
	core.StateBase
	worldScene // the world shown, which every page reads
	page       viewerPage
	workbench  workbenchModel // the Profiler, Logs and Console pages, kept while another page shows
	colonies   coloniesModel  // the Colonies page, kept while another page shows
	market     marketModel    // the Market page, kept while another page shows
	world      worldModel     // the World page, kept while another page shows
	frames     *frameClock    // animation frames, run only while something moves
	initRoom   string
	launchRoom string
	// doc is the local world as a document: where it was opened from or last saved to, its
	// title, and the tick it was saved at (document.go).
	doc lua.WorldDocument
	// onTick, when set, runs after each tick shown: the Checkpoints dialog follows the tick.
	onTick func()
	// remoteConfig is the server the Remote Server dialog offers, last connected to or from the flags.
	remoteConfig remoteLaunch
	servers      recentServers // the servers the Remote Server dialog offers
	// launched is the local simulation as the flags set it up, which the New World dialog's
	// "As launched" starts again; localConfig follows the world in play.
	launched localLaunch
}

func (v viewerApp) CreateState() core.State {
	initTick := 250 * time.Millisecond
	if local, ok := v.launch.(localLaunch); ok && local.tickPeriod > 0 {
		initTick = local.tickPeriod
	}
	speedIdx := 0
	for i, spd := range localSpeeds {
		if spd.period == initTick {
			speedIdx = i
			break
		}
	}

	s := &viewerState{
		worldScene:   worldScene{cam: iso.NewCamera(), speedIdx: speedIdx, motion: newCreepMotion(initTick), openedAt: time.Now()},
		workbench:    workbenchModel{recent: defaultRecentDirs()},
		initRoom:     v.room,
		launchRoom:   v.room,
		remoteConfig: v.remote,
		servers:      defaultRecentServers(),
	}
	local := v.local
	s.localConfig, s.launched = &local, v.local
	s.painter = &iso.Painter{Snap: &s.snap, Cam: &s.cam, CreepPos: s.motion.creepPos, ShowVisuals: true}
	s.painter.InWorld = s.inWorld
	s.update, s.persist = s.SetState, s.syncViewerState

	ctx, cancel := context.WithCancel(context.Background())
	s.session.appCtx = ctx
	s.session.cancel = cancel

	scheduler := &refreshScheduler{ctx: ctx}
	scheduler.apply = func() {
		// At Max several simulation turns occur per frame. Coalesce expensive
		// world snapshots while keeping camera and animation repaints responsive.
		if s.session.localRunner != nil && s.speedIdx == len(localSpeeds)-1 {
			scheduler.interval.Store(int64(time.Second / 30))
		} else {
			scheduler.interval.Store(0)
		}
		s.SetState(func() {
			if s.session.provider != nil {
				s.applySnapshot(s.session.provider.Snapshot())
			}
		})
		if s.onTick != nil {
			s.onTick()
		}
		s.signal.Notify()
		if len(s.layers.fresh) > 0 && s.wake != nil {
			s.wake() // the pings fade frame by frame
		}
	}
	s.session.onUpdate = scheduler.request

	v.launch.start(s, v.room)

	// 60 FPS frames while creeps ease between tiles, the camera follows one,
	// event pings fade, structures' hits show or the models load. Otherwise
	// the World page still draws 15 a second (ambientEvery), so the map's own
	// animations (sources, spawns, the shaders' time) run on the clock rather
	// than on ticks, paused or not.
	// Other pages draw none (see frameClock).
	s.frames = newFrameClock()
	s.wake = s.frames.Wake
	s.frames.Wake()
	go s.frames.run(ctx, 16*time.Millisecond, gowaku.Post, s.animationFrames())

	return s
}

// ambientEvery is how many frames apart the World page repaints while
// nothing moves: every 4th 16 ms frame, 15 a second, enough for the map's slow
// pulses and glows at a quarter of the GPU time of every frame.
const ambientEvery = 4

// animationFrames is the frame clock's step: it repaints the map every frame
// while something moves, every ambientEvery-th frame while the World page
// shows, and reports whether to keep going.
func (s *viewerState) animationFrames() func() bool {
	var n int
	return func() bool {
		now := time.Now()
		moving := s.motion.advance(now)
		s.painter.FlowRate = s.flowRate()
		loading := s.modelsLoading()
		active := s.centerOnFollowedUnit() || moving || loading || iso.PingsLive(s.painter.Pings, now) || s.painter.HPLive(now)
		ambient := s.page == worldPage && iso.ModelsReady()
		n = (n + 1) % ambientEvery
		if active || (ambient && n == 0) {
			s.signal.Notify()
		}
		return active || ambient
	}
}

func (s *viewerState) startLocalSim(ignoreSaved bool) {
	v := s.localConfig
	runner, vs := s.session.openLocal(*v, s.launchRoom, ignoreSaved)
	s.activateLocal(runner, vs)
}

func (s *viewerState) activateLocal(runner *lua.LocalRunner, vs *lua.ViewerState) {
	c := &s.colonies
	c.bookmarks = nil
	c.selectedColony, c.previewID = "", 0
	c.sectorFocus = ""
	s.blueprintRoom = ""
	s.painter.Blueprints = nil
	if vs != nil {
		c.bookmarks = slices.Clone(vs.Bookmarks)
		slices.Sort(c.bookmarks)
		if vs.Room != "" && runner.World().GetRoom(vs.Room) != nil {
			runner.SwitchRoom(vs.Room)
			s.initRoom = vs.Room
		}
		if vs.SpeedIdx >= 0 && vs.SpeedIdx < len(localSpeeds) {
			s.speedIdx = vs.SpeedIdx
			s.motion.tickPeriod = localSpeeds[vs.SpeedIdx].period
		}
		runner.SetPaused(vs.Paused)
		s.painter.ShowVisuals = vs.ShowVisuals
		s.layers.traffic, s.layers.trafficTicks, s.layers.pings = vs.ShowTraffic, vs.TrafficTicks, vs.ShowPings
		s.layers.energy, s.layers.energyTicks, s.layers.energyRes = vs.ShowEnergy, vs.EnergyTicks, vs.EnergyResource
		s.layers.labs = vs.ShowLabs
		s.layers.factory = vs.ShowFactory
		s.reach.on = vs.ShowReach
		s.layers.shipments = vs.ShowShipments
		s.openCard = vs.OpenCard
		if vs.Zoom > 0 {
			s.cam.PanX = vs.PanX
			s.cam.PanY = vs.PanY
			s.cam.Zoom = vs.Zoom
			s.cam.SetYaw(vs.Yaw)
			s.cam.Fitted = true
		}
	}

	s.cam.SelectedX = -1
	s.cam.SelectedY = -1
	s.cam.FollowID = ""
	s.followCam = false
	s.world.selectedStackIdx = 0
	s.motion.reset()
	s.painter.ClearUnitTracking()

	runner.RefreshSummaries()
	snap := runner.Snapshot()
	// A world new to the viewer has nothing unsaved yet; one resumed from a save that names no
	// document has never been saved, so all of it is.
	s.doc = lua.NewUntitled("", snap.GameTime)
	if vs != nil {
		s.doc = lua.NewUntitled("", 0)
		if vs.Document != nil {
			s.doc = *vs.Document
			if s.doc.HistoryID() == "" {
				s.doc.Untitled = lua.NewUntitled("", 0).Untitled
			}
		}
	}
	s.syncViewerState()
	runner.SetBeforeEdit(func(d lua.SnapshotDraft, what string) { s.keepBeforeEdit(runner, d, what) })
	s.applySnapshot(snap)
	s.simHeld = true
	s.releaseSim()
}

// releaseSim starts the held simulation once the World page has drawn every object model
// (iso.ModelsReady), or when another page is shown, since only the World page draws them.
func (s *viewerState) releaseSim() {
	if s.simHeld && s.session.localRunner != nil && (iso.ModelsReady() || s.page != worldPage) {
		s.simHeld = false
		s.session.startTicks(s.motion.tickPeriod)
	}
}

// modelsLoading rebuilds the World page while it compiles the object models, so the loading notice
// counts up, and releases the simulation when they are done or another page is shown. It reports
// whether the World page is still loading them.
func (s *viewerState) modelsLoading() bool {
	if s.modelsShown {
		return false
	}
	s.releaseSim()
	if s.page != worldPage {
		return false
	}
	ready := iso.ModelsReady()
	s.SetState(func() { s.modelsShown = ready })
	return !ready
}

// openMemory shows bot's Memory on the Console page, the tree open at path.
func (s *viewerState) openMemory(bot string, path lua.MemoryPath) {
	s.SetState(func() {
		s.workbench.bot = bot
		s.workbench.console.showMemory(bot, path)
		s.page = consolePage
	})
}

func (s *viewerState) syncViewerState() {
	if s.session.localRunner == nil {
		return
	}
	room := s.snap.Room
	if room == "" {
		room = s.initRoom
	}
	doc := s.doc
	s.session.localRunner.SetViewerState(lua.ViewerState{
		Bookmarks:      s.colonies.bookmarks,
		Room:           room,
		PanX:           s.cam.PanX,
		PanY:           s.cam.PanY,
		Zoom:           s.cam.Zoom,
		Yaw:            s.cam.YawRadians(),
		SpeedIdx:       s.speedIdx,
		Paused:         s.session.localRunner.Paused(),
		ShowVisuals:    s.painter.ShowVisuals,
		ShowTraffic:    s.layers.traffic,
		TrafficTicks:   s.layers.trafficTicks,
		ShowPings:      s.layers.pings,
		ShowEnergy:     s.layers.energy,
		EnergyTicks:    s.layers.energyTicks,
		EnergyResource: s.layers.energyRes,
		ShowLabs:       s.layers.labs,
		ShowFactory:    s.layers.factory,
		ShowReach:      s.reach.on,
		ShowShipments:  s.layers.shipments,
		OpenCard:       s.openCard,
		Document:       &doc,
	})
}

func (s *viewerState) Dispose() {
	if s.session.localRunner != nil {
		s.syncViewerState()
		if s.localConfig == nil || s.localConfig.statePath == "" {
			old := s.doc // with no autosave, a world never saved ends here
			s.doc = lua.WorldDocument{}
			s.dropUntitled(old)
		}
	}
	s.session.close()
}

func (s *viewerState) Build(ctx core.BuildContext) core.Widget {
	// Any change of state (a new snapshot, following a creep, a page switch)
	// may start an animation.
	if s.frames != nil {
		s.frames.Wake()
	}
	if w := windowOf(ctx); w != nil {
		setMainWindow(w)
	}
	th := basic.ThemeOf(ctx)
	var body core.Widget
	switch {
	case (s.page == coloniesPage || s.page == financesPage || s.page == manufacturingPage) && s.session.localRunner != nil:
		body = coloniesPane{
			model: &s.colonies, runner: s.session.localRunner, room: s.snap.Room, finances: s.page == financesPage,
			manufacturing: s.page == manufacturingPage,
			open:          s.openWorldRoom, openTile: s.openWorldTile, saved: s.syncViewerState,
			shipments: &s.layers.shipments,
		}
	case s.page == marketPage && s.session.localRunner != nil:
		body = marketPane{model: &s.market, runner: s.session.localRunner}
	case s.page.devPage() && s.session.localRunner != nil:
		body = workbenchPane{model: &s.workbench, runner: s.session.localRunner, page: s.page, speed: s.speedIdx}
	default:
		body = worldPane{model: &s.world, scene: &s.worldScene, openConsole: s.openMemory, bookmarks: &s.colonies.bookmarks, saved: s.syncViewerState}
	}
	var failures []lua.TurnFailure
	if s.session.localRunner != nil {
		failures = botFailures(s.session.localRunner.BotSummaries())
	}
	banners := failureBanners{failures: failures, warnings: s.session.warnings, openLogs: s.openLogs}
	var debugStop core.Widget = basic.SizedBox{}
	if runner := s.session.localRunner; runner != nil {
		debugStop = debugStopBanner(th, runner.DebugStatus(), func() { go runner.DisconnectDebugger() })
	}
	return s.viewerShortcuts(basic.Column{Cross: layout.CrossStretch, Children: []core.Widget{s.buildEmpireBar(th, basic.WindowSizeOf(ctx).W), debugStop, banners, basic.Expanded{Child: body}}})
}

// openLogs shows bot's log on the Logs page.
func (s *viewerState) openLogs(bot string) {
	s.SetState(func() {
		s.workbench.bot = bot
		s.page = logsPage
	})
}
