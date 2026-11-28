package ui

import (
	"context"
	"math"
	"slices"
	"time"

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
	room   string
	launch launchMode
}

type viewerState struct {
	core.StateBase
	worldScene // the world shown, which every page reads
	page       viewerPage
	workbench  workbenchModel // the Profiler, Logs and Console pages, kept while another page shows
	colonies   coloniesModel  // the Colonies page, kept while another page shows
	roomCtrl   *field.InputController
	initRoom   string
	launchRoom string

	dragging  bool
	orbiting  bool
	dragMoved bool
	lastPos   geom.Offset
	downPos   geom.Offset

	// SB-1 & SB-2 UI state
	zenMode          bool
	selectedStackIdx int
	openMemoryID     string
	hoverRoom        string
	hoverMinimapRoom string
	collapseEvents   bool
	collapseMinimap  bool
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
		worldScene: worldScene{cam: iso.NewCamera(), speedIdx: speedIdx, motion: newCreepMotion(initTick)},
		roomCtrl:   &field.InputController{},
		initRoom:   v.room,
		launchRoom: v.room,
	}
	s.painter = &iso.Painter{Snap: &s.snap, Cam: &s.cam, CreepPos: s.motion.creepPos, ShowVisuals: true}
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
		s.signal.Notify()
	}
	s.session.onUpdate = scheduler.request

	v.launch.start(s, v.room)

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
					moving := s.motion.advance(time.Now())
					if s.centerOnFollowedUnit() || moving {
						s.signal.Notify()
					}
				})
			}
		}
	}()

	return s
}

func (s *viewerState) startLocalSim(ignoreSaved bool) {
	v := s.localConfig
	if _, procedural := v.source.(generatedWorld); ignoreSaved && procedural {
		// Fresh procedural reset: advance seed so each Reset creates a new varied world.
		v.seed = time.Now().UnixNano()
	}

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
	s.selectedStackIdx = 0
	s.openMemoryID = ""
	s.motion.reset()
	s.painter.ClearUnitTracking()

	runner.RefreshSummaries()
	s.syncViewerState()
	s.applySnapshot(runner.Snapshot())
	s.session.startTicks(s.motion.tickPeriod)
}

func (s *viewerState) syncViewerState() {
	if s.session.localRunner == nil {
		return
	}
	room := s.snap.Room
	if room == "" {
		room = s.initRoom
	}
	s.session.localRunner.SetViewerState(lua.ViewerState{
		Bookmarks:   s.colonies.bookmarks,
		Room:        room,
		PanX:        s.cam.PanX,
		PanY:        s.cam.PanY,
		Zoom:        s.cam.Zoom,
		Yaw:         s.cam.YawRadians(),
		SpeedIdx:    s.speedIdx,
		Paused:      s.session.localRunner.Paused(),
		ShowVisuals: s.painter.ShowVisuals,
	})
}

func (s *viewerState) Dispose() {
	if s.session.localRunner != nil {
		s.syncViewerState()
	}
	s.session.close()
}

func (s *viewerState) handlePointer(e *core.PointerEvent) {
	switch e.Kind {
	case core.PointerDown:
		s.pointerDown(e)

	case core.PointerMove:
		s.pointerMove(e)

	case core.PointerUp, core.PointerCancel:
		s.pointerUp(e)

	case core.PointerScroll:
		s.pointerScroll(e)

	case core.PointerPinch:
		if e.Modifiers&input.ModControl == 0 && e.Pinch > 0 {
			s.zoomAt(e.Pinch, e.Pos)
		}
	}
}

func (s *viewerState) Build(ctx core.BuildContext) core.Widget {
	if w := gowaku.WindowOf(ctx); w != nil {
		setMainWindow(w)
	}
	th := basic.ThemeOf(ctx)
	var body core.Widget
	switch {
	case s.page == coloniesPage && s.session.localRunner != nil:
		body = coloniesPane{model: &s.colonies, runner: s.session.localRunner, room: s.snap.Room,
			open: s.openWorldRoom, openTile: s.openWorldTile, saved: s.syncViewerState}
	case s.page.devPage() && s.session.localRunner != nil:
		body = workbenchPane{model: &s.workbench, runner: s.session.localRunner, page: s.page, speed: s.speedIdx}
	default:
		body = s.buildSB1(th)
	}
	return s.snapshotShortcuts(basic.Column{Cross: layout.CrossStretch, Children: []core.Widget{s.buildEmpireBar(th), basic.Expanded{Child: body}}})
}

func (s *viewerState) pointerDown(e *core.PointerEvent) {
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
}

func (s *viewerState) pointerMove(e *core.PointerEvent) {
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
		s.hoverWorld(e.Pos)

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
}

func (s *viewerState) pointerUp(e *core.PointerEvent) {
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
						s.centerOnFollowedUnit()
						break
					}
				}
			})
			s.signal.Notify()
		}
	}
}

func (s *viewerState) pointerScroll(e *core.PointerEvent) {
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
}
