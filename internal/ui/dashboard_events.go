package ui

import (
	"fmt"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"

	"go-screeps/internal/engine"
)

func (s *viewerState) dashboardEvents(th *theme.Theme) core.Widget {
	var filters, rows []core.Widget
	for _, item := range []struct{ label, kind string }{{"All", ""}, {"Combat", "combat"}, {"Raid", "raid"}, {"RCL", "rcl"}, {"Build", "build"}, {"Danger", "danger"}, {"Spawn", "spawn"}} {
		filters = append(filters, sbPill(item.label, s.eventFilter == item.kind, func() { s.SetState(func() { s.eventFilter = item.kind }) }, th))
	}
	var preview engine.WorldEvent
	for _, ev := range s.session.localRunner.World().RecentEvents(0) {
		if s.eventFilter != "" && s.eventFilter != ev.Kind {
			continue
		}
		if ev.ID == s.previewID {
			preview = ev
		}
		rows = append(rows, basic.Row{Cross: layout.CrossCenter, Spacing: 3, Children: []core.Widget{basic.Expanded{Child: eventRow{event: ev, onSelect: s.selectDashboardEvent, th: th, selected: ev.ID == s.previewID}}, sbPill("Jump", false, func() { s.openWorldRoom(ev.Room) }, th)}})
	}
	if len(rows) == 0 {
		rows = append(rows, basic.Text{Content: "No matching events.", Style: th.Text.Caption})
	}
	s.previewID = preview.ID
	return dashboardPanel(th, "Colony Event Feed", basic.Wrap{Spacing: 4, RunSpacing: 4, Children: filters}, basic.Expanded{Child: basic.Scroll{Child: dashboardColumn(rows...)}}, s.eventPreview(th, preview))
}

func (s *viewerState) selectDashboardEvent(ev engine.WorldEvent) {
	s.SetState(func() { s.previewID = ev.ID })
}

func (s *viewerState) eventPreview(th *theme.Theme, ev engine.WorldEvent) core.Widget {
	if ev.ID == 0 {
		return dashboardPanel(th, "Event Detail", basic.Text{Content: "Select an event to preview it.", Style: th.Text.Caption})
	}
	detail := dashboardColumn(basic.Text{Content: ev.Message, Style: th.Text.Body.WithWeight(600)}, basic.Text{Content: fmt.Sprintf("%s   ·   %s   ·   tick %d", ev.Room, ev.Kind, ev.Tick), Style: th.Text.Caption}, basic.Text{Content: "Owner   " + dashboardValue(ev.Actor), Style: th.Text.Caption})
	image := detail
	if ev.Kind == "danger" && ev.SubjectType == engine.StructureTower {
		image = basic.Row{Cross: layout.CrossCenter, Children: []core.Widget{basic.Image{Source: colonyImages()["event-tower-destroyed"], Width: 96, Height: 96}, basic.Expanded{Child: detail}}}
	}
	var center func()
	tile := "No tile recorded"
	if ev.HasTile {
		tile = fmt.Sprintf("Tile (%d, %d)", ev.X, ev.Y)
		center = func() {
			s.openWorldRoom(ev.Room)
			s.cam.CenterOnTile(ev.X, ev.Y)
			s.cam.Fitted = true
			s.syncViewerState()
			s.signal.Notify()
		}
	}
	return dashboardPanel(th, "Event Detail", image, basic.Text{Content: tile, Style: th.Text.Caption}, basic.Wrap{Spacing: 4, RunSpacing: 3, Children: []core.Widget{control.Button{Label: "Center Camera", Size: control.ButtonSmall, OnPress: center}, control.Button{Label: "Open in Viewport", Size: control.ButtonSmall, OnPress: func() { s.openWorldRoom(ev.Room) }}}})
}
