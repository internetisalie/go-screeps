package ui

import (
	"fmt"
	"strings"

	"go-screeps/internal/iso"
	"go-screeps/internal/ui/style"
	"go-screeps/internal/ui/widgets"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
)

// reachLabelLimit is the most basins the Reach layer names, on the map and in
// its legend; the rest are counted.
const reachLabelLimit = 6

// reachLayer is the Reach layer's state: whether it is on, and the room it
// was last worked out for.
type reachLayer struct {
	on    bool
	key   string // room and tick the rest are for
	data  *roomReach
	tints iso.TileTints
}

// paintReach hands the painter the Reach layer's tints, worked out again when
// the room or the tick changes.
func (s *worldPaneState) paintReach(sty *style.Style) {
	s.painter.Reach = nil
	r := s.roomReach(sty)
	if r == nil {
		return
	}
	s.painter.Reach = &s.reach.tints
}

// roomReach is the room in view's reach while the layer is on, or nil.
func (s *worldPaneState) roomReach(sty *style.Style) *roomReach {
	if !s.reach.on || len(s.snap.Terrain) < roomTiles {
		return nil
	}
	key := fmt.Sprintf("%s\x00%d", s.snap.Room, s.snap.GameTime)
	if s.reach.key != key {
		s.reach.data = reachOf(&s.snap)
		reachTints(s.reach.data, sty, &s.reach.tints)
		s.reach.key = key
	}
	return s.reach.data
}

// reachTints fills out with the Reach layer: each basin tinted its colour,
// and each exit run filled and outlined, in Exit when it reaches a basin and
// Blocked when it does not.
func reachTints(r *roomReach, sty *style.Style, out *iso.TileTints) {
	*out = iso.TileTints{}
	for i, b := range r.basin {
		if b > 0 {
			out.Tint[i] = basinColor(sty, int(b)).WithAlpha(.22)
		}
	}
	for _, e := range r.exits {
		ink := exitInk(sty, e)
		for k := e.from; k <= e.to; k++ {
			t := e.side.edgeTile(k)
			out.Tint[t], out.Outline[t] = ink.WithAlpha(.55), ink
		}
	}
}

// basinColor is basin b's colour, b counted from 1.
func basinColor(sty *style.Style, b int) geom.Color {
	return sty.Reach.Basins[(b-1)%len(sty.Reach.Basins)]
}

func exitInk(sty *style.Style, e reachExit) geom.Color {
	if e.basin == 0 {
		return sty.Reach.Blocked
	}
	return sty.Reach.Exit
}

// reachLabels name the room's exits, and its basins but the largest.
func (s *worldPaneState) reachLabels(sty *style.Style, r *roomReach) []mapLabel {
	var out []mapLabel
	for _, e := range r.exits {
		x, y := e.mid%iso.GridSize, e.mid/iso.GridSize
		out = append(out, mapLabel{at: s.tilePoint(float32(x), float32(y)), text: exitText(e), ink: exitInk(sty, e), place: labelAbove})
	}
	for i, b := range r.basins {
		if i == 0 || i >= reachLabelLimit {
			continue
		}
		x, y := b.centre%iso.GridSize, b.centre/iso.GridSize
		out = append(out, mapLabel{at: s.tilePoint(float32(x), float32(y)), text: basinText(i+1, b), ink: basinColor(sty, i+1), place: labelAbove})
	}
	return out
}

// exitText names an exit run: where it leads and how wide it is.
func exitText(e reachExit) string {
	to := "Exit"
	if e.room != "" {
		to = "→ " + e.room
	}
	text := fmt.Sprintf("%s · %s", to, plural(e.tiles, "tile"))
	if e.basin == 0 {
		text += " · blocked"
	}
	return text
}

// basinText names basin n: its size and the exits it reaches.
func basinText(n int, b reachBasin) string {
	exits := "sealed"
	if b.exits > 0 {
		exits = plural(b.exits, "exit")
	}
	return fmt.Sprintf("Basin %d · %s · %s", n, plural(b.tiles, "tile"), exits)
}

// reachLegend is the Reach layer's card body: the basins, largest first, and the exits
// on each side.
func reachLegend(th *theme.Theme, r *roomReach) core.Widget {
	sty := styleOf(th)
	var rows []core.Widget
	for i, b := range r.basins {
		if i >= reachLabelLimit {
			rows = append(rows, widgets.Muted(th, fmt.Sprintf("%s more", plural(len(r.basins)-reachLabelLimit, "basin"))))
			break
		}
		rows = append(rows, basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: theme.Space6, Children: []core.Widget{
			basic.Container{Width: 12, Height: 12, Radius: 3, Color: basinColor(sty, i+1)},
			basic.Text{Content: basinText(i+1, b), Style: th.Text.Caption.WithColor(sty.Text.Primary)},
		}})
	}
	if len(r.basins) == 0 {
		rows = append(rows, widgets.Muted(th, "No tile here can be walked"))
	}
	rows = append(rows, widgets.Divider(th), widgets.Muted(th, exitSummary(r.exits)))
	return basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: theme.Space6, Children: rows}
}

// reachSummary sums the Reach layer up in its folded card: the largest
// basin, or how many there are.
func reachSummary(r *roomReach) string {
	switch len(r.basins) {
	case 0:
		return "nothing walkable"
	case 1:
		return "Basin 1 · " + plural(r.basins[0].tiles, "tile")
	}
	return plural(len(r.basins), "basin")
}

// exitSummary counts the exit runs on each side, and those blocked.
func exitSummary(exits []reachExit) string {
	if len(exits) == 0 {
		return "No exits"
	}
	var per [4]int
	blocked := 0
	for _, e := range exits {
		per[e.side]++
		if e.basin == 0 {
			blocked++
		}
	}
	var parts []string
	for side := exitTop; side <= exitLeft; side++ {
		if per[side] > 0 {
			parts = append(parts, fmt.Sprintf("%s %d", side, per[side]))
		}
	}
	line := "Exits: " + strings.Join(parts, " · ")
	if blocked > 0 {
		line += fmt.Sprintf(" · %d blocked", blocked)
	}
	return line
}
