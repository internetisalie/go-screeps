package ui

import (
	"strings"
	"time"

	"go-screeps/internal/engine"
	"go-screeps/internal/iso"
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

// switchRoom shows the room name, unless it is outside the local world: the view never adds
// rooms. It reports whether the room is now in view.
func (s *worldScene) switchRoom(name string) bool {
	name = strings.ToUpper(strings.TrimSpace(name))
	if name == "" || !s.inWorld(name) {
		return false
	}
	s.cam.SelectedX = -1
	s.cam.SelectedY = -1
	s.cam.FollowID = ""
	s.motion.reset()
	s.session.provider.SwitchRoom(name)
	if s.session.localRunner != nil {
		s.update(func() {
			s.applySnapshot(s.session.provider.Snapshot())
		})
		s.signal.Notify()
	}
	return true
}

// inWorld reports whether room is inside the local world's bounds; a remote server's world
// has no edge here.
func (s *worldScene) inWorld(room string) bool {
	if s.session.localRunner == nil {
		return true
	}
	return s.session.localRunner.World().InBounds(room)
}

// enterRoom makes name, a room on screen beside the one in view, the room in
// view, and pans by the rooms between them so nothing on screen moves.
func (s *worldScene) enterRoom(name string) {
	if !s.inWorld(name) {
		return
	}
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
	newRoom := ""
	// Past the world's edge the view recentres along the axis that stays inside, if either does.
	for _, d := range [][2]int{{rdx, rdy}, {rdx, 0}, {0, rdy}} {
		if rn, ok := engine.AdjacentRoomName(s.snap.Room, d[0], d[1]); ok && rn != s.snap.Room && s.inWorld(rn) {
			newRoom, rdx, rdy = rn, d[0], d[1]
			break
		}
	}
	if newRoom == "" {
		return
	}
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
	newZoom := geom.Clamp32(oldZoom*factor, iso.MinZoom, iso.MaxZoom)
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
