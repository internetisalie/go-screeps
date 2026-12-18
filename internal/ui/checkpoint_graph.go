package ui

import (
	"slices"

	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/paint"

	"go-screeps/internal/lua"
)

// graphLine is a line in half a row of the checkpoint graph, from one lane at its top to another
// at its bottom. live marks the line that leads to the world now.
type graphLine struct {
	from, to int
	live     bool
}

// graphRow is a row of the checkpoint graph: the lane of its dot, and the lines above the dot's
// middle, which are all straight, and below it.
type graphRow struct {
	lane         int
	above, below []graphLine
}

// graphLaneState is a lane between two rows: the checkpoint its line leads down to, if any.
type graphLaneState struct {
	to   string
	live bool
}

// layOutCheckpoints lays out the graph of the world now, whose lineage is given, and its
// checkpoints, newest first: a row for each and how many lanes they take. A branch joins the
// line it left right below its oldest checkpoint, so many branches share a lane.
func layOutCheckpoints(lineage []string, all []lua.SnapshotInfo) ([]graphRow, int) {
	rowOf := make(map[string]int, len(all))
	for i, p := range all {
		rowOf[p.ID] = i + 1
	}
	var lanes []graphLaneState
	count := 1
	rows := make([]graphRow, 0, len(all)+1)
	add := func(id string, ancestors []string) {
		row := graphRow{}
		for i, l := range lanes {
			if l.to != "" {
				row.above = append(row.above, graphLine{i, i, l.live})
			}
		}
		row.lane = slices.IndexFunc(lanes, func(l graphLaneState) bool { return id != "" && l.to == id })
		live := id == ""
		if row.lane >= 0 {
			live = lanes[row.lane].live
		} else if row.lane = slices.IndexFunc(lanes, func(l graphLaneState) bool { return l.to == "" }); row.lane < 0 {
			row.lane = len(lanes)
			lanes = append(lanes, graphLaneState{})
		}
		count = max(count, len(lanes))

		// The parent is the nearest ancestor still there, and in a row below.
		lanes[row.lane] = graphLaneState{}
		if i := slices.IndexFunc(ancestors, func(a string) bool { return rowOf[a] > len(rows) }); i >= 0 {
			lanes[row.lane] = graphLaneState{ancestors[i], live}
		}
		next := slices.Clone(lanes)
		for i, l := range lanes {
			if l.to == "" {
				continue
			}
			to := slices.IndexFunc(lanes, func(o graphLaneState) bool { return o.to == l.to })
			if to != i {
				next[to].live = next[to].live || l.live
				next[i] = graphLaneState{}
			}
			row.below = append(row.below, graphLine{i, to, l.live})
		}
		lanes = next
		rows = append(rows, row)
	}
	add("", lineage)
	for _, p := range all {
		add(p.ID, p.Ancestors)
	}
	return rows, count
}

// The kinds of dot on the timeline: the world now, a checkpoint of the player's and an automatic
// one.
type timelineDot int

const (
	dotNow timelineDot = iota
	dotOwn
	dotAuto
)

// graphLane is the width of a lane of the checkpoint graph.
const graphLane = 14

// checkpointGraph paints a row of the checkpoint graph.
type checkpointGraph struct {
	row                      graphRow
	lanes                    int
	dot                      timelineDot
	live, other, now, hollow geom.Color
}

func (g checkpointGraph) Paint(cv *paint.Canvas, sz geom.Size) {
	x := func(lane int) float32 { return 3 + graphLane*(float32(lane)+.5) }
	mid := sz.H / 2
	// The live line goes over the others.
	for _, live := range []bool{false, true} {
		ink := g.other
		if live {
			ink = g.live
		}
		draw := func(l graphLine, top, bottom float32) {
			if l.live != live {
				return
			}
			var p paint.Path
			p.MoveTo(x(l.from), top)
			if l.from == l.to {
				p.LineTo(x(l.to), bottom)
			} else {
				h := bottom - top
				p.CubeTo(x(l.from), top+h*.5, x(l.to), top+h*.5, x(l.to), bottom)
			}
			cv.DrawPath(&p, paint.Paint{Stroke: &paint.Stroke{Width: 2, Color: ink}})
		}
		for _, l := range g.row.above {
			draw(l, 0, mid)
		}
		for _, l := range g.row.below {
			draw(l, mid, sz.H)
		}
	}
	at := geom.Offset{X: x(g.row.lane), Y: mid}
	disc := func(radius float32, ink geom.Color) {
		var p paint.Path
		p.AddArc(at, radius, 0, 6.283185)
		cv.DrawPath(&p, paint.Paint{Color: ink})
	}
	switch g.dot {
	case dotNow:
		disc(5.5, g.now)
	case dotOwn:
		disc(5.5, g.live)
	case dotAuto:
		disc(5.5, g.other)
		disc(3.5, g.hollow)
	}
}
