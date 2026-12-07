package ui

import (
	"math"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/input"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/interact"
)

func (s *worldPaneState) worldSurface() core.Widget {
	return basic.Builder{Content: func(ctx core.BuildContext) core.Widget {
		return interact.MouseRegion{OnHover: s.hoverWorld, OnExit: s.leaveWorld, Child: interact.Listener{
			OnPointer: func(e *core.PointerEvent) { s.handlePointer(ctx, e) },
			Child:     control.CustomPaint{Painter: s.painter, Repaint: &s.signal},
		}}
	}}
}

func (s *worldPaneState) hoverWorld(pos geom.Offset) {
	if s.dragging || s.orbiting || s.painter.LastSize.W <= 0 {
		return
	}
	hitRoom, gx, gy, ok := s.cam.ScreenToWorldTile(pos, s.painter.LastSize, &s.snap, s.painter.Neighbors)
	if !ok || (hitRoom != "" && hitRoom != s.snap.Room) {
		gx, gy, hitRoom = -1, -1, ""
	}
	if gx != s.cam.HoverX || gy != s.cam.HoverY || hitRoom != s.hoverRoom {
		s.update(func() {
			s.cam.HoverX = gx
			s.cam.HoverY = gy
			s.hoverRoom = hitRoom
		})
		s.signal.Notify()
	}
}

func (s *worldPaneState) leaveWorld() {
	if s.cam.HoverX >= 0 || s.cam.HoverY >= 0 {
		s.update(func() {
			s.cam.HoverX = -1
			s.cam.HoverY = -1
			s.hoverRoom = ""
		})
		s.signal.Notify()
	}
}

func (s *worldPaneState) handlePointer(ctx core.BuildContext, e *core.PointerEvent) {
	switch e.Kind {
	case core.PointerDown:
		s.pointerDown(e)

	case core.PointerMove:
		s.pointerMove(e)

	case core.PointerUp, core.PointerCancel:
		if s.orbiting && !s.dragMoved && e.Kind == core.PointerUp {
			s.orbiting = false
			s.openTileMenu(ctx, e.Pos)
			return
		}
		s.pointerUp(e)

	case core.PointerScroll:
		s.pointerScroll(e)

	case core.PointerPinch:
		if e.Modifiers&input.ModControl == 0 && e.Pinch > 0 {
			s.zoomAt(e.Pinch, e.Pos)
		}
	}
}

func (s *worldPaneState) pointerDown(e *core.PointerEvent) {
	s.lastPos = e.Pos
	s.downPos = e.Pos
	s.dragMoved = false
	s.downMods = e.Modifiers
	if e.Button == input.ButtonSecondary {
		s.orbiting = true
		s.dragging = false
	} else {
		s.dragging = true
		s.orbiting = false
	}
}

func (s *worldPaneState) pointerMove(e *core.PointerEvent) {
	if s.orbiting {
		if e.Pos.Sub(s.downPos).Length() > 4 {
			s.dragMoved = true
		}
		dx := e.Pos.X - s.lastPos.X
		s.lastPos = e.Pos
		s.update(func() {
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
	s.update(func() {
		s.cam.PanX += dx
		s.cam.PanY += dy
		s.recenterOnPan()
	})
	s.signal.Notify()
}

func (s *worldPaneState) pointerUp(e *core.PointerEvent) {
	wasClick := s.dragging && !s.dragMoved && e.Kind == core.PointerUp
	s.dragging = false
	s.orbiting = false
	if wasClick && s.painter.LastSize.W > 0 {
		if hitRoom, gx, gy, ok := s.cam.ScreenToWorldTile(e.Pos, s.painter.LastSize, &s.snap, s.painter.Neighbors); ok {
			if s.downMods&input.ModShift != 0 {
				s.measureTo(hitRoom, gx, gy)
				return
			}
			if hitRoom != "" && hitRoom != s.snap.Room {
				s.switchRoom(hitRoom)
			}
			s.update(func() { s.selectTile(gx, gy, true) })
			s.signal.Notify()
		}
	}
}

func (s *worldPaneState) pointerScroll(e *core.PointerEvent) {
	if e.Modifiers&input.ModControl != 0 {
		if e.Scroll.Y > 0 {
			s.update(func() { s.cam.OrbitYaw(math.Pi / 2) })
			s.signal.Notify()
		} else if e.Scroll.Y < 0 {
			s.update(func() { s.cam.OrbitYaw(-math.Pi / 2) })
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

// selectTile selects a tile of the room in view. With follow, a creep on it is
// followed and the camera moves onto it.
func (s *worldPaneState) selectTile(x, y int, follow bool) {
	s.cam.SelectedX = x
	s.cam.SelectedY = y
	s.selectedStackIdx = 0
	s.cam.FollowID = ""
	s.followCam = false
	if !follow {
		return
	}
	for _, obj := range s.snap.Objects {
		if obj.X == x && obj.Y == y && (obj.Type == "creep" || obj.Type == "powerCreep") {
			s.cam.FollowID = obj.ID
			s.followCam = true
			s.centerOnFollowedUnit()
			break
		}
	}
}

// measureTo pins the ruler from the selected tile to a tile of the room in
// view, or takes it away when it already ends there.
func (s *worldPaneState) measureTo(room string, x, y int) {
	if s.cam.SelectedX < 0 || (room != "" && room != s.snap.Room) {
		return
	}
	s.update(func() {
		if r := [2][2]int{{s.cam.SelectedX, s.cam.SelectedY}, {x, y}}; s.ruler == nil || *s.ruler != r {
			s.ruler = &r
		} else {
			s.ruler = nil
		}
	})
	s.signal.Notify()
}
