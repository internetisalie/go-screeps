package ui

import (
	"fmt"
	"strings"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"

	"go-screeps/internal/iso"
	"go-screeps/internal/lua"
	"go-screeps/internal/screeps"
	"go-screeps/internal/ui/icons"
	"go-screeps/internal/ui/style"
	"go-screeps/internal/ui/widgets"
)

// pathSearchButton opens the selected creep's last path search in place of
// its card, lit while it is open.
func (s *worldPaneState) pathSearchButton() core.Widget {
	return widgets.IconButton("Last path search", "Last path search: what moveTo searched with", icons.Glyph("route"), s.searchView, func() {
		s.update(func() { s.searchView = !s.searchView })
	})
}

// searchedCreep is the creep the path search view is open on: the selected
// entity, when the view is open, the simulation local and it is a creep.
func (s *worldPaneState) searchedCreep() (screeps.RoomObject, bool) {
	if !s.searchView || s.session.localRunner == nil || s.cam.SelectedX < 0 || s.cam.SelectedY < 0 {
		return screeps.RoomObject{}, false
	}
	objs := selectionStack(s)
	if len(objs) == 0 {
		return screeps.RoomObject{}, false
	}
	o := objs[min(max(s.selectedStackIdx, 0), len(objs)-1)]
	return o, o.Type == "creep"
}

// pathSearchOf is creep's last path search, from the last read of its bot, or
// nil when its bot keeps none.
func (s *worldPaneState) pathSearchOf(creep screeps.RoomObject) *lua.PathSearch {
	r := &s.creepMem
	if r.who != s.snap.Users[creep.User]+"\x00"+creep.Name || !r.searchOK {
		return nil
	}
	return &r.search
}

// searchTally counts the tiles a search priced off their terrain: cheaper,
// dearer or blocked; and those its costCallback changed.
type searchTally struct{ cheaper, dearer, blocked, byCallback int }

func tallySearch(ps *lua.PathSearch) searchTally {
	var t searchTally
	for i, c := range ps.Costs {
		switch tr := ps.Terrain[i]; {
		case c == tr:
		case c == 255:
			t.blocked++
		case c < tr:
			t.cheaper++
		default:
			t.dearer++
		}
		if ps.Base != nil && ps.Base[i] != c {
			t.byCallback++
		}
	}
	return t
}

// pathCostLayer tints tiles by a search's costs. With full off it shows only
// the tiles priced off their terrain; with full on every open tile, by what
// entering it cost against a plain tile. Tiles off their terrain are outlined
// in their colour, above the objects on them, and those the costCallback
// changed in its colour.
func pathCostLayer(ps *lua.PathSearch, full bool, sty *style.Style, out *iso.PathCosts) {
	pc := sty.PathCost
	*out = iso.PathCosts{Dim: pc.Dim}
	tint := func(c geom.Color, a float32) geom.Color { return c.WithAlpha(a) }
	for i, c := range ps.Costs {
		tr := ps.Terrain[i]
		switch {
		case c != tr && c == 255:
			out.Tint[i], out.Outline[i] = tint(pc.Blocked, .6), pc.Blocked
		case c != tr && c < tr:
			out.Tint[i], out.Outline[i] = tint(pc.Cheaper, .55), pc.Cheaper
		case c != tr:
			out.Tint[i], out.Outline[i] = tint(pc.Dearer, .55), pc.Dearer
		case !full || c == 255:
		case c < ps.PlainCost:
			out.Tint[i] = tint(pc.Cheaper, .3)
		case c == ps.PlainCost:
			out.Tint[i] = tint(pc.Plain, .12)
		default:
			out.Tint[i] = tint(pc.Dearer, .3)
		}
		if ps.Base != nil && ps.Base[i] != c {
			out.Outline[i] = pc.Callback
		}
	}
}

// paintPathCosts hands the painter the path search view's layer, worked out
// again only when the search or the choice of full matrix changes.
func (s *worldPaneState) paintPathCosts(sty *style.Style) {
	s.painter.PathCosts = nil
	creep, ok := s.searchedCreep()
	if !ok {
		return
	}
	ps := s.pathSearchOf(creep)
	if ps == nil || ps.Room != s.snap.Room {
		return
	}
	key := fmt.Sprintf("%s\x00%d\x00%d\x00%t", creep.ID, ps.Tick, ps.Ops, s.searchFull)
	if s.searchLayerKey != key {
		pathCostLayer(ps, s.searchFull, sty, &s.searchLayer)
		s.searchLayerKey = key
	}
	s.painter.PathCosts = &s.searchLayer
}

// pathSearchCard stands in for the selection card while the path search view
// is open: the search moveTo last made for creep, and the key to the map.
func (s *worldPaneState) pathSearchCard(th *theme.Theme, creep screeps.RoomObject) core.Widget {
	sty := styleOf(th)
	s.creepAssignment(creep) // keeps the creep's bot read each tick
	ps := s.pathSearchOf(creep)
	title := "Last path search"
	if ps != nil {
		title = fmt.Sprintf("Last path search · tick %d", ps.Tick)
	}
	close := widgets.IconButton("Close path search", "Close", icons.Glyph("close"), false, func() {
		s.update(func() { s.searchView = false })
	})
	header := basic.Row{Cross: layout.CrossCenter, Spacing: 8, Children: []core.Widget{
		basic.Icon{Path: icons.Glyph("route"), Size: 20, Color: sty.Status.Info},
		basic.Expanded{Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 1, Children: []core.Widget{
			basic.Text{Content: title, Style: th.Text.Body.WithColor(sty.Text.Primary).WithMaxLines(1)},
			widgets.Muted(th, creep.Name),
		}}},
		close,
	}}
	rows := []core.Widget{header, widgets.Divider(th)}
	if ps == nil {
		rows = append(rows, widgets.Empty(th, "No search kept: this creep's bot hasn't searched with moveTo for it."))
	} else {
		rows = append(rows, s.searchRows(th, ps)...)
	}
	return basic.SizedBox{
		Width: viewportCardWidth,
		Child: widgets.Box(th, sty.Surface.Panel, sty.Surface.Focus, basic.Column{
			Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 6, Children: rows,
		}),
	}
}

// searchRows describe a search: its goal, result, callback and options; then
// what it priced off the terrain, the map's key, and the full matrix switch.
func (s *worldPaneState) searchRows(th *theme.Theme, ps *lua.PathSearch) []core.Widget {
	sty := styleOf(th)
	ink := th.Color.Ink
	goal := fmt.Sprintf("(%d, %d) range %d", ps.DestX, ps.DestY, ps.Range)
	if ps.DestRoom != ps.Room {
		goal = ps.DestRoom + " " + goal
	}
	result := fmt.Sprintf("%d steps · cost %d · %d ops", ps.Steps, ps.Cost, ps.Ops)
	if ps.Steps == 1 {
		result = fmt.Sprintf("1 step · cost %d · %d ops", ps.Cost, ps.Ops)
	}
	switch {
	case ps.Steps == 0:
		result = fmt.Sprintf("no path · %d ops", ps.Ops)
	case ps.Incomplete:
		result += " · incomplete"
	}
	callback := "none"
	if ps.Callback != "" {
		callback = "costCallback (" + ps.Callback + ")"
	}
	rows := []core.Widget{
		labelledLine(th, "Goal:", goal, ink),
		labelledLine(th, "Result:", result, ink),
		labelledLine(th, "Callback:", callback, ink),
	}
	var opts []string
	if ps.IgnoreCreeps {
		opts = append(opts, "ignoreCreeps")
	}
	if ps.IgnoreRoads {
		opts = append(opts, "ignoreRoads")
	}
	if ps.ThroughCreeps {
		opts = append(opts, "through creeps: none round them")
	}
	if len(opts) > 0 {
		rows = append(rows, labelledLine(th, "Options:", strings.Join(opts, " · "), ink))
	}
	if ago := s.snap.GameTime - ps.Tick; ago > 1 {
		rows = append(rows, widgets.Note(th, fmt.Sprintf("%d ticks ago; moveTo has reused its path since.", ago)))
	}

	t := tallySearch(ps)
	changes := fmt.Sprintf("%d tiles off terrain: %d cheaper, %d dearer, %d blocked", t.cheaper+t.dearer+t.blocked, t.cheaper, t.dearer, t.blocked)
	rows = append(rows, widgets.Divider(th),
		basic.Text{Content: "Matrix changes", Style: th.Text.Control.WithColor(sty.Text.Primary)},
		basic.Text{Content: changes, Style: th.Text.Caption.WithColor(ink)},
	)
	if ps.Callback != "" {
		rows = append(rows, basic.Text{Content: fmt.Sprintf("costCallback changed %d of them", t.byCallback), Style: th.Text.Caption.WithColor(ink)})
	}
	rows = append(rows, searchKey(th, ps.Callback != ""))
	if ps.Room != s.snap.Room {
		rows = append(rows, widgets.Note(th, "Searched in "+ps.Room+": view that room to see its costs."))
	}
	rows = append(rows, basic.Row{Cross: layout.CrossCenter, Spacing: 8, Children: []core.Widget{
		basic.Expanded{Child: basic.Text{Content: "Show full matrix", Style: th.Text.Body.WithColor(sty.Text.Primary)}},
		control.Switch{Value: s.searchFull, Label: "Show full matrix", OnChange: func(on bool) {
			s.update(func() { s.searchFull = on })
		}},
	}})
	return rows
}

// searchKey keys the map's tints, and the outline of what a callback changed.
func searchKey(th *theme.Theme, callback bool) core.Widget {
	pc := styleOf(th).PathCost
	swatch := func(fill, line geom.Color, label string) core.Widget {
		return basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 4, Children: []core.Widget{
			basic.Container{Width: 10, Height: 10, Radius: 2, Color: fill, Border: paint.Stroke{Width: 1, Color: line}},
			widgets.Muted(th, label),
		}}
	}
	items := []core.Widget{
		swatch(pc.Cheaper.WithAlpha(.55), pc.Cheaper, "cheaper"),
		swatch(pc.Dearer.WithAlpha(.55), pc.Dearer, "dearer"),
		swatch(pc.Blocked.WithAlpha(.6), pc.Blocked, "blocked"),
	}
	if callback {
		items = append(items, swatch(geom.Color{}, pc.Callback, "by callback"))
	}
	return basic.Wrap{Spacing: 10, RunSpacing: 4, Children: items}
}
