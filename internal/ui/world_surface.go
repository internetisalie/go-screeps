package ui

import (
	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/interact"
)

func (s *viewerState) worldSurface() core.Widget {
	return interact.MouseRegion{OnHover: s.hoverWorld, OnExit: s.leaveWorld, Child: interact.Listener{OnPointer: s.handlePointer, Child: control.CustomPaint{Painter: s.painter, Repaint: &s.signal}}}
}

func (s *viewerState) hoverWorld(pos geom.Offset) {
	if s.dragging || s.orbiting || s.painter.LastSize.W <= 0 {
		return
	}
	hitRoom, gx, gy, ok := s.cam.ScreenToWorldTile(pos, s.painter.LastSize, &s.snap, s.painter.Neighbors)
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

func (s *viewerState) leaveWorld() {
	if s.cam.HoverX >= 0 || s.cam.HoverY >= 0 {
		s.SetState(func() {
			s.cam.HoverX = -1
			s.cam.HoverY = -1
			s.hoverRoom = ""
		})
		s.signal.Notify()
	}
}
