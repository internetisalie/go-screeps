package ui

import (
	"fmt"
	"slices"
	"strings"

	"go-screeps/internal/engine"
	"go-screeps/internal/lua"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/field"
	"github.com/bankai-tensei/gowaku/widgets/overlay"
)

func dashboardColumn(children ...core.Widget) core.Widget {
	return basic.Column{Cross: layout.CrossStretch, Spacing: 6, Children: children}
}

var (
	sectorGlyph = mustSVGPath("M2 2 H7 V7 H2 Z M9.5 2 H14.5 V7 H9.5 Z M17 2 H22 V7 H17 Z M2 9.5 H7 V14.5 H2 Z M9.5 9.5 H14.5 V14.5 H9.5 Z M17 9.5 H22 V14.5 H17 Z M2 17 H7 V22 H2 Z M9.5 17 H14.5 V22 H9.5 Z M17 17 H22 V22 H17 Z")
	pulseGlyph  = mustSVGPath("M1 12 H6 L9 3 L13 17 L16 9 L18 12 H23 V14 H17 L16 13 L13 22 L9 9 L8 14 H1 Z")
	starGlyph   = mustSVGPath("M12 1 L15 8 L23 9 L17 15 L19 23 L12 19 L5 23 L7 15 L1 9 L9 8 Z")
)

func dashboardPanel(th *theme.Theme, icon *paint.Path, title string, children ...core.Widget) core.Widget {
	sty := styleOf(th)
	header := dashboardHeading(th, icon, 16, basic.Text{Content: title, Style: th.Text.Title})
	return basic.Container{Color: sty.Surface.Panel, Radius: 6, Border: paint.Stroke{Color: sty.Surface.Border, Width: 1}, Padding: geom.All(9), Child: dashboardColumn(append([]core.Widget{header}, children...)...)}
}

func dashboardHeading(th *theme.Theme, icon *paint.Path, size float32, title basic.Text) core.Widget {
	return basic.Row{Cross: layout.CrossCenter, Spacing: 6, Children: []core.Widget{basic.Icon{Path: icon, Size: size, Color: styleOf(th).Text.Secondary}, basic.Expanded{Child: title}}}
}

func directoryReasons(colony string, bots []lua.BotSummary) map[string]string {
	reasons := map[string]string{}
	for dy := -2; dy <= 2; dy++ {
		for dx := -2; dx <= 2; dx++ {
			if name, ok := engine.AdjacentRoomName(colony, dx, dy); ok {
				reasons[name] = "Nearby"
			}
		}
	}
	for _, bot := range bots {
		for _, name := range bot.ScoutedRooms {
			reasons[name] = "Scouted"
		}
	}
	return reasons
}

func (s *viewerState) roomDirectory(th *theme.Theme, rooms []dashboardRoom, bots []lua.BotSummary) core.Widget {
	status := map[string]string{}
	owner := ""
	for _, r := range rooms {
		status[r.name] = fmt.Sprintf("RCL %d", r.level)
		if r.name == s.selectedColony {
			owner = r.owner
		}
	}
	focus := func(name string) { s.focusSectorRoom(name, rooms) }
	active := s.sectorFocus
	if active == "" {
		active = s.selectedColony
	}
	row := func(name, detail string) core.Widget { return s.directoryRow(th, name, detail, active == name, focus) }
	var rows []core.Widget
	section := func(icon *paint.Path, title string) {
		rows = append(rows, dashboardHeading(th, icon, 13, basic.Text{Content: title, Style: th.Text.Body.WithWeight(600)}))
	}
	section(starGlyph, "Bookmarked Rooms")
	if len(s.bookmarks) == 0 {
		rows = append(rows, basic.Text{Content: "Star a room to pin it here.", Style: th.Text.Caption})
	}
	for _, n := range s.bookmarks {
		rows = append(rows, row(n, status[n]))
	}
	var owned []core.Widget
	for _, r := range rooms {
		if r.owner == owner {
			owned = append(owned, row(r.name, status[r.name]))
		}
	}
	heading := "Owned Rooms"
	if owner != "" {
		heading = owner + "’s Rooms"
	}
	section(coloniesGlyph, fmt.Sprintf("%s (%d)", heading, len(owned)))
	rows = append(rows, owned...)
	names := s.session.localRunner.World().RoomNames()
	reasons := directoryReasons(s.selectedColony, bots)
	names = slices.DeleteFunc(names, func(name string) bool { return status[name] != "" || reasons[name] == "" })
	section(sbIconEye, fmt.Sprintf("Scouted / Nearby (%d)", len(names)))
	for _, n := range names {
		rows = append(rows, row(n, reasons[n]))
	}
	jump := func(name string) {
		name = strings.ToUpper(strings.TrimSpace(name))
		if s.session.localRunner.World().GetRoom(name) != nil {
			focus(name)
		}
	}
	search := basic.Row{Spacing: 3, Children: []core.Widget{basic.Expanded{Child: field.Input{Controller: &s.directoryInput, Label: "Jump to Room", HideLabel: true, Placeholder: "Room name", OnSubmit: jump}}, sbPill("Go", false, func() { jump(s.directoryInput.Text()) }, th)}}
	return dashboardPanel(th, worldGlyph, "Jump to Room", search, basic.Expanded{Child: basic.Scroll{Child: dashboardColumn(rows...)}})
}

func (s *viewerState) directoryRow(th *theme.Theme, name, status string, active bool, focus func(string)) core.Widget {
	pinned := slices.Contains(s.bookmarks, name)
	star, label := "☆", "Bookmark "+name
	if pinned {
		star, label = "★", "Unpin "+name
	}
	return basic.Row{Cross: layout.CrossCenter, Spacing: 5, Children: []core.Widget{overlay.Tooltip{Message: label, Child: control.Button{Label: star, Style: control.ButtonQuiet, Size: control.ButtonSmall, OnPress: func() { s.toggleBookmark(name) }}}, basic.Expanded{Child: sbPill(name, active, func() { focus(name) }, th)}, basic.Text{Content: status, Style: th.Text.Caption}}}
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
