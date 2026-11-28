package ui

import (
	"fmt"
	"strings"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/interact"

	"go-screeps/internal/engine"
	"go-screeps/internal/screeps"
	"go-screeps/internal/ui/icons"
	"go-screeps/internal/ui/widgets"
)

func (s *viewerState) dashboardEvents(th *theme.Theme) core.Widget {
	var filters, rows []core.Widget
	for _, item := range []struct{ label, kind string }{{"All", ""}, {"Combat", "combat"}, {"Raid", "raid"}, {"RCL", "rcl"}, {"Build", "build"}, {"Danger", "danger"}, {"Spawn", "spawn"}} {
		filters = append(filters, sbRadioTextItem(item.label, s.eventFilter == item.kind, func() { s.SetState(func() { s.eventFilter = item.kind }) }, th))
	}
	var preview engine.WorldEvent
	for _, ev := range s.session.localRunner.World().RecentEvents(0) {
		if s.selectedColony == "" || ev.Room != s.selectedColony || (s.eventFilter != "" && s.eventFilter != ev.Kind) {
			continue
		}
		if ev.ID == s.previewID {
			preview = ev
		}
		rows = append(rows, s.dashboardEventRow(th, ev))
	}
	if len(rows) == 0 {
		rows = append(rows, widgets.Empty(th, "No matching events."))
	}
	s.previewID = preview.ID
	title := "Colony Event Feed"
	if s.selectedColony != "" {
		title += " · " + s.selectedColony
	}
	return widgets.Panel(th, icons.Glyph("pulse"), title, nil, basic.Row{Children: []core.Widget{sbRadioGroup(th, filters...)}}, basic.Expanded{Child: basic.Scroll{Child: widgets.Column(rows...)}}, s.eventPreview(th, preview))
}

func (s *viewerState) selectDashboardEvent(ev engine.WorldEvent) {
	s.SetState(func() { s.previewID = ev.ID })
}

func (s *viewerState) dashboardEventRow(th *theme.Theme, ev engine.WorldEvent) core.Widget {
	sty := styleOf(th)
	preview := interact.Pressable{Label: fmt.Sprintf("Preview %s in %s at tick %d", ev.Message, ev.Room, ev.Tick), OnPress: func() { s.selectDashboardEvent(ev) }, Child: basic.Container{Padding: geom.Symmetric(7, 5), Child: basic.Row{Cross: layout.CrossCenter, Spacing: 7, Children: []core.Widget{
		widgets.Muted(th, fmt.Sprintf("t%d", ev.Tick)), widgets.RoomTag(th, ev.Room), eventKindIcon(th, ev.Kind, 14), basic.Expanded{Child: basic.Text{Content: ev.Message, Style: th.Text.Caption.WithMaxLines(1)}},
	}}}}
	jump := interact.Pressable{Label: "Jump to " + ev.Room + " in World", OnPress: func() { s.openWorldRoom(ev.Room) }, Child: basic.Container{Padding: geom.Symmetric(7, 5), Child: basic.Text{Content: "Jump →", Style: th.Text.Caption.WithColor(sty.Status.Accent)}}}
	return widgets.Card(th, ev.ID == s.previewID, geom.Insets{}, basic.Row{Cross: layout.CrossCenter, Children: []core.Widget{basic.Expanded{Child: preview}, jump}})
}

func (s *viewerState) eventPreview(th *theme.Theme, ev engine.WorldEvent) core.Widget {
	if ev.ID == 0 {
		return widgets.Panel(th, icons.Glyph("pulse"), "Event Detail", nil, widgets.Empty(th, "Select an event to preview it."))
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
	actions := basic.Wrap{Spacing: 4, RunSpacing: 3, Cross: layout.CrossCenter, Children: []core.Widget{basic.Text{Content: tile, Style: th.Text.Caption}, control.Button{Label: "Center Camera", Size: control.ButtonSmall, OnPress: center}, control.Button{Label: "Open in Viewport", Size: control.ButtonSmall, OnPress: func() { s.openWorldRoom(ev.Room) }}}}
	return eventDetailCard(th, ev, actions)
}

func eventKindIcon(th *theme.Theme, kind string, size float32) core.Widget {
	spec, ok := eventIcon(th, kind)
	if !ok {
		spec = iconSpec{path: icons.Glyph("memory"), color: styleOf(th).Text.Secondary}
	}
	return basic.SizedBox{Width: size, Height: size, Child: control.CustomPaint{Painter: iconPainter{path: spec.path, color: spec.color}}}
}

func eventDetailCard(th *theme.Theme, ev engine.WorldEvent, actions core.Widget) core.Widget {
	sty := styleOf(th)
	title := map[string]string{"spawn": "Creep spawned", "combat": "Combat", "raid": "Room incursion", "rcl": "Controller update", "danger": "Danger", "build": "Structure built"}[ev.Kind]
	if title == "" {
		title = "World event"
	}
	var image core.Widget = basic.Center{Child: eventKindIcon(th, ev.Kind, 48)}
	if ev.SubjectType != "" {
		image = entityIconBadge(th, screeps.RoomObject{Type: ev.SubjectType, Name: ev.SubjectName}, 96, 54)
	}
	if ev.Kind == "danger" && ev.SubjectType == engine.StructureTower {
		title = "Tower destroyed"
		image = basic.Image{Source: colonyImages()["event-tower-destroyed"], Width: 96, Height: 96, Label: title}
	}
	header := basic.Row{Spacing: 6, Cross: layout.CrossCenter, Children: []core.Widget{eventKindIcon(th, ev.Kind, 18), basic.Expanded{Child: basic.Text{Content: title, Style: th.Text.Body.WithWeight(600)}}, sbPill(fmt.Sprintf("t%d", ev.Tick), false, nil, th)}}
	var fields []core.Widget
	for _, f := range []struct{ label, value string }{{"Room", ev.Room}, {"Type", ev.Kind}, {"Actor", ev.Actor}} {
		fields = append(fields, basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 3, Children: []core.Widget{widgets.Muted(th, f.label), sbPill(dashboardValue(strings.TrimSpace(f.value)), false, nil, th)}})
	}
	detail := widgets.Column(header, basic.Wrap{Spacing: 7, RunSpacing: 3, Children: fields}, basic.Container{Color: sty.Surface.Border, Height: 1}, basic.Text{Content: ev.Message, Style: th.Text.Body}, actions)
	return widgets.Box(th, sty.Surface.Card, sty.Surface.Border, basic.Row{Cross: layout.CrossStart, Spacing: 9, Children: []core.Widget{basic.SizedBox{Width: 96, Height: 96, Child: image}, basic.Expanded{Child: detail}}})
}
