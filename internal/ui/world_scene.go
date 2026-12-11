package ui

import (
	"strings"
	"time"

	"go-screeps/internal/engine"
	"go-screeps/internal/iso"
	"go-screeps/internal/presets"
	"go-screeps/internal/screeps"

	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/widgets/basic"
)

// worldScene is the world the viewer shows: the session that feeds it, the
// room's latest snapshot with its neighbours, the camera, the painter, the
// eased creep positions and the creep the camera follows. The World page
// draws and steers it; the empire bar, the other pages and the save file
// read it, so it belongs to the viewer rather than to a page. Its operations
// redraw through update and save through persist, which the viewer supplies.
type worldScene struct {
	localConfig   *localLaunch // how the local world is launched, from the flags
	session       viewerSession
	snap          screeps.RoomSnapshot
	cam           iso.Camera
	painter       *iso.Painter
	motion        creepMotion
	speedIdx      int  // the requested speed, an index into localSpeeds
	followCam     bool // the camera follows cam.FollowID
	blueprintAt   time.Time
	blueprintRoom string
	signal        layout.RepaintSignal
	// openedAt is when the viewer opened; the loading notice shows its text only after
	// loadingNoticeDelay, so a start with the models already cached does not flash it.
	openedAt time.Time
	// simHeld is set while the simulation waits for the object models (iso.ModelsReady).
	simHeld bool
	// modelsShown is set once the viewer has rebuilt with the models ready, without the notice.
	modelsShown bool
	// layers are the Traffic and Event Pings layers.
	layers mapLayers
	reach  reachLayer // the Reach layer, which needs no local runner
	// openCard is the key of the layer card open in the right column, or
	// empty; layerScroll scrolls it when the column is short of room.
	openCard    string
	layerScroll basic.ScrollController

	update  func(func()) // applies a change and redraws the viewer
	persist func()       // saves the view with the world
	wake    func()       // starts animation frames; nil until the viewer runs them
}

func (s *worldScene) applySnapshot(newSnap screeps.RoomSnapshot) {
	s.snap = newSnap
	if s.session.localRunner != nil {
		s.persist()
		w := s.session.localRunner.World()
		names := iso.NeighborRoomNames(newSnap.Room, 2)
		neighbors := make([]*screeps.RoomSnapshot, 0, len(names))
		for _, rn := range names {
			if rn == newSnap.Room || (!s.session.localRunner.Paused() && !s.cam.RoomInView(newSnap.Room, rn, s.painter.LastSize)) {
				continue
			}
			if w.GetRoom(rn) != nil {
				ns := w.Snapshot(rn)
				neighbors = append(neighbors, &ns)
			}
		}
		s.painter.Neighbors = neighbors
		s.refreshBlueprints(false)
	}
	now := time.Now()
	s.refreshLayers(now)
	s.motion.observe(newSnap, s.painter.Neighbors, now)
	s.motion.advance(now)
	if s.cam.FollowID != "" {
		found := false
		for _, obj := range s.snap.Objects {
			if obj.ID == s.cam.FollowID {
				s.cam.SelectedX = obj.X
				s.cam.SelectedY = obj.Y
				s.centerOnFollowedUnit()
				found = true
				break
			}
		}
		if !found {
			if s.followCam && s.session.localRunner != nil {
				if nextRoom := s.session.localRunner.FindEntityRoom(s.cam.FollowID); nextRoom != "" && nextRoom != s.snap.Room {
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

// Track the same eased coordinates the painter uses, including the last
// frame where advance has reached its destination and reports no motion.
func (s *worldScene) centerOnFollowedUnit() bool {
	if !s.followCam || s.cam.FollowID == "" {
		return false
	}
	x, y := s.cam.PanX, s.cam.PanY
	if pos, ok := s.motion.creepPos[s.cam.FollowID]; ok {
		s.cam.CenterOnPosition(pos[0], pos[1])
	} else if s.cam.SelectedX >= 0 && s.cam.SelectedY >= 0 {
		s.cam.CenterOnTile(s.cam.SelectedX, s.cam.SelectedY)
	}
	return x != s.cam.PanX || y != s.cam.PanY
}

func (s *worldScene) switchRoom(name string) {
	name = strings.ToUpper(strings.TrimSpace(name))
	if name == "" {
		return
	}
	s.cam.SelectedX = -1
	s.cam.SelectedY = -1
	s.cam.FollowID = ""
	s.motion.reset()
	s.painter.ClearUnitTracking()
	s.ensureNeighborhood(name)
	s.session.provider.SwitchRoom(name)
	if s.session.localRunner != nil {
		s.update(func() {
			s.applySnapshot(s.session.provider.Snapshot())
		})
		s.signal.Notify()
	}
}

// ensureNeighborhood generates, in a local world, the rooms within 2 of room that it lacks, so
// the view and the minimap around it have terrain: however the view gets there (a pan over an
// edge, a minimap click, the room field, a bot card or an event).
func (s *worldScene) ensureNeighborhood(room string) {
	if s.session.localRunner == nil || s.localConfig == nil {
		return
	}
	presets.EnsureNeighborhood(s.session.localRunner.World(), room, s.localConfig.seed, 2)
}

// enterRoom makes name, a room on screen beside the one in view, the room in
// view, and pans by the rooms between them so nothing on screen moves.
func (s *worldScene) enterRoom(name string) {
	fx, fy, ok1 := engine.ParseRoomCoords(s.snap.Room)
	tx, ty, ok2 := engine.ParseRoomCoords(name)
	if ok1 && ok2 {
		s.cam.ShiftByRooms(tx-fx, ty-fy)
	}
	s.switchRoom(name)
}

func (s *worldScene) recenterOnPan() {
	if s.session.localRunner == nil || s.snap.Room == "" {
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
	s.ensureNeighborhood(newRoom)
	s.cam.ShiftByRooms(rdx, rdy)
	s.cam.SelectedX = -1
	s.cam.SelectedY = -1
	s.cam.FollowID = ""
	s.session.provider.SwitchRoom(newRoom)
	s.update(func() {
		s.applySnapshot(s.session.provider.Snapshot())
	})
}

func (s *worldScene) zoomAt(factor float32, anchor geom.Offset) {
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
	s.update(func() {
		s.cam.Zoom = newZoom
	})
	s.signal.Notify()
}
