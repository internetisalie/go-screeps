package ui

import (
	"fmt"
	"slices"
	"strings"

	"go-screeps/internal/engine"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/field"
	"github.com/bankai-tensei/gowaku/widgets/interact"
	"github.com/bankai-tensei/gowaku/widgets/overlay"
)

func dashboardColumn(children ...core.Widget) core.Widget {
	return basic.Column{Cross: layout.CrossStretch, Spacing: 6, Children: children}
}

func dashboardPanel(th *theme.Theme, title string, children ...core.Widget) core.Widget {
	sty := styleOf(th)
	return basic.Container{Color: sty.Surface.Panel, Radius: 6, Border: paint.Stroke{Color: sty.Surface.Border, Width: 1}, Padding: geom.All(9), Child: dashboardColumn(append([]core.Widget{basic.Text{Content: title, Style: th.Text.Title}}, children...)...)}
}

func (s *viewerState) roomDirectory(th *theme.Theme, rooms []dashboardRoom) core.Widget {
	status := map[string]string{}
	for _, r := range rooms {
		status[r.name] = fmt.Sprintf("RCL %d", r.level)
	}
	var rows []core.Widget
	section := func(title string) {
		rows = append(rows, basic.Text{Content: title, Style: th.Text.Body.WithWeight(600)})
	}
	section("Bookmarked Rooms")
	if len(s.bookmarks) == 0 {
		rows = append(rows, basic.Text{Content: "Star a room to pin it here.", Style: th.Text.Caption})
	}
	for _, n := range s.bookmarks {
		rows = append(rows, s.directoryRow(th, n, status[n]))
	}
	section(fmt.Sprintf("Owned Rooms (%d)", len(rooms)))
	for _, r := range rooms {
		rows = append(rows, s.directoryRow(th, r.name, status[r.name]))
	}
	names := s.session.localRunner.World().RoomNames()
	section(fmt.Sprintf("Scouted / Nearby (%d)", len(names)-len(rooms)))
	for _, n := range names {
		if status[n] == "" {
			rows = append(rows, s.directoryRow(th, n, "Neutral"))
		}
	}
	jump := func(name string) {
		name = strings.ToUpper(strings.TrimSpace(name))
		if s.session.localRunner.World().GetRoom(name) != nil {
			s.openWorldRoom(name)
		}
	}
	search := basic.Row{Spacing: 3, Children: []core.Widget{basic.Expanded{Child: field.Input{Controller: &s.directoryInput, Label: "Jump to Room", HideLabel: true, Placeholder: "Room name", OnSubmit: jump}}, sbPill("Go", false, func() { jump(s.directoryInput.Text()) }, th)}}
	return dashboardPanel(th, "Jump to Room", search, basic.Expanded{Child: basic.Scroll{Child: dashboardColumn(rows...)}})
}

func (s *viewerState) directoryRow(th *theme.Theme, name, status string) core.Widget {
	pinned := slices.Contains(s.bookmarks, name)
	star, label := "☆", "Bookmark "+name
	if pinned {
		star, label = "★", "Unpin "+name
	}
	return basic.Row{Cross: layout.CrossCenter, Spacing: 5, Children: []core.Widget{overlay.Tooltip{Message: label, Child: control.Button{Label: star, Style: control.ButtonQuiet, Size: control.ButtonSmall, OnPress: func() { s.toggleBookmark(name) }}}, basic.Expanded{Child: sbPill(name, s.snap.Room == name, func() { s.openWorldRoom(name) }, th)}, basic.Text{Content: status, Style: th.Text.Caption}}}
}

func (s *viewerState) toggleBookmark(name string) {
	s.SetState(func() {
		i, found := slices.BinarySearch(s.bookmarks, name)
		if found {
			s.bookmarks = slices.Delete(s.bookmarks, i, i+1)
		} else {
			s.bookmarks = slices.Insert(s.bookmarks, i, name)
		}
		s.syncViewerState()
	})
}

func (s *viewerState) sectorLegend(th *theme.Theme, sector sectorMinimap) core.Widget {
	palette := styleOf(th).Map
	var labels []core.Widget
	for _, item := range []struct {
		name  string
		color geom.Color
	}{{"Selected", palette.CenterTick}, {"Owned", palette.HomeBuilding}, {"Rival", palette.RivalBuilding}, {"Neutral", palette.NeutralBuilding}, {"Source", palette.Source}} {
		labels = append(labels, basic.Text{Content: "■  " + item.name, Style: th.Text.Caption.WithColor(item.color)})
	}
	labels = append(labels, basic.Text{Content: "★  Bookmarked", Style: th.Text.Caption})
	tiles := []core.Widget{sector}
	cw, ch := sector.width/5, sector.height/5
	for row := range 5 {
		for col := range 5 {
			name, ok := engine.AdjacentRoomName(sector.sector.center, col-2, row-2)
			if !ok {
				continue
			}
			label := name
			if slices.Contains(s.bookmarks, name) {
				label = "★" + label
			}
			tiles = append(tiles, basic.Positioned{Left: float32(col) * cw, Top: float32(row) * ch, Width: cw, Height: ch, Child: interact.Pressable{Label: "Open " + name, OnPress: func() { s.openWorldRoom(name) }, Child: basic.Center{Child: basic.Container{Color: styleOf(th).Surface.Panel, Radius: 3, Padding: geom.Symmetric(2, 1), Child: basic.Text{Content: label, Style: th.Text.Caption.WithMaxLines(1)}}}}})
		}
	}
	return basic.Row{Cross: layout.CrossCenter, Spacing: 8, Children: []core.Widget{basic.SizedBox{Width: sector.width, Height: sector.height, Child: basic.Stack{Children: tiles}}, basic.Expanded{Child: dashboardColumn(labels...)}}}
}
