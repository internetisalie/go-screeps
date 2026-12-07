package ui

import (
	"fmt"
	"slices"
	"strings"

	"go-screeps/internal/engine"
	"go-screeps/internal/lua"
	"go-screeps/internal/ui/icons"
	"go-screeps/internal/ui/widgets"

	gicons "github.com/bankai-tensei/gowaku/icons"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/field"
)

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

func (s *coloniesPaneState) roomDirectory(th *theme.Theme, rooms []dashboardRoom, bots []lua.BotSummary) core.Widget {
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
		rows = append(rows, widgets.Heading(th, icon, 13, basic.Text{Content: title, Style: th.Text.Body.WithWeight(600)}))
	}
	section(icons.Glyph("star"), "Bookmarked Rooms")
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
	section(icons.Glyph("colonies"), fmt.Sprintf("%s (%d)", heading, len(owned)))
	rows = append(rows, owned...)
	names := s.Widget().runner.World().RoomNames()
	reasons := directoryReasons(s.selectedColony, bots)
	names = slices.DeleteFunc(names, func(name string) bool { return status[name] != "" || reasons[name] == "" })
	section(icons.Glyph("eye"), fmt.Sprintf("Scouted / Nearby (%d)", len(names)))
	for _, n := range names {
		rows = append(rows, row(n, reasons[n]))
	}
	jump := func(name string) {
		name = strings.ToUpper(strings.TrimSpace(name))
		if s.Widget().runner.World().GetRoom(name) != nil {
			focus(name)
		}
	}
	search := basic.Row{Spacing: 3, Children: []core.Widget{basic.Expanded{Child: field.Input{
		Controller: &s.directoryInput, Label: "Jump to Room", HideLabel: true, Placeholder: "Room name",
		Value: s.directoryText, OnChange: func(v string) { s.SetState(func() { s.directoryText = v }) }, OnSubmit: jump,
	}}, widgets.Pill(th, nil, "Go", false, func() { jump(s.directoryText) })}}
	return widgets.Panel(th, icons.Glyph("world"), "Jump to Room", nil, search, basic.Expanded{Child: basic.Scroll{Child: widgets.Column(rows...)}})
}

func (s *coloniesPaneState) directoryRow(th *theme.Theme, name, status string, active bool, focus func(string)) core.Widget {
	pinned := slices.Contains(s.bookmarks, name)
	label := "Bookmark " + name
	if pinned {
		label = "Unpin " + name
	}
	return basic.Row{Cross: layout.CrossCenter, Spacing: 5, Children: []core.Widget{widgets.IconButton(label, "", gicons.Star(), pinned, func() { s.toggleBookmark(name) }), basic.Expanded{Child: widgets.Pill(th, nil, name, active, func() { focus(name) })}, basic.Text{Content: status, Style: th.Text.Caption}}}
}

func (s *coloniesPaneState) toggleBookmark(name string) {
	s.SetState(func() {
		toggleBookmark(&s.bookmarks, name)
		s.Widget().saved()
	})
}

// toggleBookmark adds name to the sorted list, or takes it out when it is there.
func toggleBookmark(list *[]string, name string) {
	i, found := slices.BinarySearch(*list, name)
	if found {
		*list = slices.Delete(*list, i, i+1)
	} else {
		*list = slices.Insert(*list, i, name)
	}
}
