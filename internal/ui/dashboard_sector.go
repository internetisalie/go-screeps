package ui

import (
	"slices"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/interact"

	"go-screeps/internal/engine"
	"go-screeps/internal/ui/icons"
	"go-screeps/internal/ui/widgets"
)

type sectorMark struct {
	symbol, label string
	ink           geom.Color
}

func (s *coloniesPaneState) dashboardSector(th *theme.Theme, center string, rooms []dashboardRoom) core.Widget {
	const tileHeight, gap, side = 40, 3, 5
	sty := styleOf(th)
	neutral := sectorMark{"·", "Neutral / unscouted", sty.Text.Secondary}
	owned := sectorMark{"▣", "Owned", sty.Status.Info}
	remote := sectorMark{"◆", "Remote", sty.Status.Raid}
	raid := sectorMark{"⚔", "Hostiles / raid", sty.Status.Danger}
	selected := sectorMark{"□", "Selected", sty.Surface.Focus}
	pinned := sectorMark{"★", "Bookmarked", sty.Status.Warning}
	marks := map[string]sectorMark{}
	for _, bot := range s.Widget().runner.BotSummaries() {
		for _, room := range bot.RemoteRooms {
			marks[room] = remote
		}
		if bot.RaidActive {
			marks[bot.RaidTarget] = raid
		}
	}
	for _, r := range rooms {
		marks[r.name] = owned
		if r.hostiles > 0 {
			marks[r.name] = raid
		}
	}
	var lines, legend []core.Widget
	for _, m := range []sectorMark{selected, owned, neutral, remote, raid, pinned} {
		legend = append(legend, basic.Text{Content: m.symbol + "   " + m.label, Style: th.Text.Caption.WithColor(m.ink)})
	}
	for y := range side {
		var cells []core.Widget
		for x := range side {
			name, _ := engine.AdjacentRoomName(center, x-2, y-2)
			m, ok := marks[name]
			if !ok {
				m = neutral
			}
			indicator := m.symbol
			border := sty.Surface.Border
			fill := sty.Surface.Background
			if ok {
				border = m.ink
				fill = theme.Over(fill, m.ink, .14)
			}
			if name == center {
				border = selected.ink
				fill = theme.Over(fill, border, .25)
			}
			if slices.Contains(s.bookmarks, name) {
				indicator += " ★"
			}
			tile := basic.Container{Height: tileHeight, Radius: 4, Color: fill, Border: paint.Stroke{Color: border, Width: 1}, Child: basic.Center{Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossCenter, Children: []core.Widget{basic.Text{Content: name, Style: th.Text.Caption}, basic.Text{Content: indicator, Style: th.Text.Caption.WithColor(m.ink)}}}}}
			cells = append(cells, basic.Expanded{Child: interact.Pressable{Label: "Select " + name, OnPress: func() { s.focusSectorRoom(name, rooms) }, Child: tile}})
		}
		lines = append(lines, basic.Row{Spacing: gap, Children: cells})
	}
	box := widgets.Box(th, sty.Surface.Background, sty.Surface.Border, widgets.Column(append([]core.Widget{basic.Text{Content: "Legend", Style: th.Text.Body.WithWeight(600)}}, legend...)...))
	var grid core.Widget = basic.Column{Cross: layout.CrossStretch, Spacing: gap, Children: lines}
	if on := s.Widget().shipments; on != nil && *on {
		w := s.Widget().runner.World()
		w.RLock()
		now := w.GameTime
		w.RUnlock()
		shipments := sectorShipments(w.TransactionsSince(now-shipmentWindow), center)
		grid = basic.Stack{Fit: layout.StackExpand, Children: []core.Widget{grid, basic.IgnorePointer{Child: shipmentOverlay(th, shipments, gap)}}}
	}
	return basic.SizedBox{Height: side*tileHeight + (side-1)*gap, Child: basic.Row{Cross: layout.CrossStretch, Spacing: 8, Children: []core.Widget{basic.Expanded{Flex: 2, Child: grid}, basic.Expanded{Child: box}}}}
}

// shipmentsToggle is the sector map header's Shipments switch, the one World's Minimap header
// has: turning it either place turns it in both.
func (s *coloniesPaneState) shipmentsToggle() core.Widget {
	on := s.Widget().shipments
	if on == nil {
		return nil
	}
	return widgets.IconButton("Shipments", "Shipments: terminal sends and deals of the last 300 ticks",
		icons.Glyph("shipments"), *on, func() {
			s.SetState(func() { *on = !*on })
			if saved := s.Widget().saved; saved != nil {
				saved()
			}
		})
}

func (s *coloniesPaneState) focusSectorRoom(name string, rooms []dashboardRoom) {
	s.SetState(func() {
		s.sectorFocus = name
		for i, r := range rooms {
			if r.name == name {
				s.selectedColony = name
				s.cardScroll.JumpTo(float64(i * 72))
				break
			}
		}
	})
}
