package ui

import (
	"fmt"
	"math"
	"strings"

	"go-screeps/internal/engine"
	"go-screeps/internal/iso"
	"go-screeps/internal/ui/widgets"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
)

// The Labs card's diagram, as the Factory card's, top to bottom: each reaction's two reagents
// side by side, the product under them and the creeps boosted with it at the bottom, joined
// by connectors in the colour of what runs along them.
const (
	pipeReagentH = 58
	pipeProductW = 132
	pipeProductH = 104
	pipeDialSize = 24
)

// labPipelineCard is the Labs layer's card body: the room's reactions as a flow from reagents
// through the product to the creeps it boosts.
type labPipelineCard struct {
	core.StatelessBase
	room string
	p    labPipelines
	th   *theme.Theme
}

func (c labPipelineCard) Build(core.BuildContext) core.Widget {
	th := c.th
	if len(c.p.rows) == 0 && len(c.p.boostOnly) == 0 {
		msg := "No labs in " + c.room
		if c.p.labs > 0 {
			msg = fmt.Sprintf("No reaction in %s's %d labs lately", c.room, c.p.labs)
		}
		return widgets.Muted(th, msg)
	}
	var rows []core.Widget
	for _, p := range c.p.rows {
		rows = append(rows, c.reaction(p))
		rows = append(rows, basic.Center{Child: widgets.Muted(th, plural(p.outputs, "output lab"))})
	}
	for _, u := range c.p.boostOnly {
		rows = append(rows, c.boostOnly(u))
	}
	return basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: theme.Space8, Children: rows}
}

// reaction is a reaction's diagram: the reagents, the product and the boosts it is in.
func (c labPipelineCard) reaction(p labPipeline) core.Widget {
	children := []core.Widget{
		basic.Row{Spacing: pipeInputsGap, Children: []core.Widget{
			basic.Expanded{Child: c.reagent(p.a, p.stockA, p.inA)},
			basic.Expanded{Child: c.reagent(p.b, p.stockB, p.inB)},
		}},
		c.join(pipeJoinV{from: []geom.Color{mineralInk(p.a), mineralInk(p.b)}, n: 2}),
		basic.Center{Child: c.product(p)},
	}
	if len(p.boosts) > 0 {
		children = append(children, c.join(pipeJoinV{from: []geom.Color{mineralInk(p.product)}, n: 1}), c.boosts(p.boosts))
	}
	return basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Children: children}
}

// boostOnly is a row for a compound the room is not making that its creeps are boosted with.
func (c labPipelineCard) boostOnly(u labBoostUse) core.Widget {
	th := c.th
	ink := mineralInk(u.compound)
	node := c.node(ink, pipeProductW, 0, []core.Widget{
		basic.Text{Content: u.compound, Style: th.Text.Body.WithWeight(700).WithColor(ink)},
		c.small(fmt.Sprintf("stock %s", groupThousands(u.stock))),
	})
	return basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Children: []core.Widget{
		basic.Center{Child: node},
		c.join(pipeJoinV{from: []geom.Color{ink}, n: 1}),
		c.boosts([]labBoostUse{u}),
	}}
}

// reagent is a reagent's node: its symbol, the room's stock and what the input labs hold.
func (c labPipelineCard) reagent(res string, stock, inLabs int) core.Widget {
	sty, th := styleOf(c.th), c.th
	ink := mineralInk(res)
	share := float32(0)
	if stock > 0 {
		share = float32(inLabs) / float32(stock)
	}
	pie := basic.SizedBox{Width: pipePieSize, Height: pipePieSize, Child: control.CustomPaint{Painter: pieShare{
		fraction: share, rest: theme.Over(sty.Surface.Card, ink, .3), slice: ink,
	}}}
	return c.node(ink, 0, pipeReagentH, []core.Widget{
		basic.Text{Content: res, Style: th.Text.Body.WithWeight(700).WithColor(ink)},
		basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 4, Children: []core.Widget{
			pie, c.small(groupThousands(stock)),
		}},
	})
}

// pipePieSize is a reagent's pie's side in pixels.
const pipePieSize = 14

// pieShare is a disc in the rest colour with a slice in the slice colour from twelve o'clock,
// clockwise, for fraction of a turn: a reagent's stock, and the share of it in the input labs.
type pieShare struct {
	fraction    float32
	rest, slice geom.Color
}

func (p pieShare) Paint(cv *paint.Canvas, sz geom.Size) {
	r := min(sz.W, sz.H) / 2
	center := geom.Offset{X: sz.W / 2, Y: sz.H / 2}
	var disc paint.Path
	disc.AddArc(center, r, 0, 2*math.Pi)
	cv.DrawPath(&disc, paint.Paint{Color: p.rest})
	f := min(max(p.fraction, 0), 1)
	if f <= 0 {
		return
	}
	var slice paint.Path
	if f >= 1 {
		slice.AddArc(center, r, 0, 2*math.Pi)
	} else {
		slice.MoveTo(center.X, center.Y)
		slice.LineTo(center.X, center.Y-r)
		slice.ArcTo(center, r, -math.Pi/2, f*2*math.Pi)
		slice.Close()
	}
	cv.DrawPath(&slice, paint.Paint{Color: p.slice})
}

// product is the product's node: its rate, a dial of the cooldown, what the output labs hold
// of their capacity, and the room's stock.
func (c labPipelineCard) product(p labPipeline) core.Widget {
	sty, th := styleOf(c.th), c.th
	ink := mineralInk(p.product)
	dial := basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 5, Children: []core.Widget{
		basic.SizedBox{Width: pipeDialSize, Height: pipeDialSize, Child: control.CustomPaint{Painter: stopwatch{
			fraction: cooldownLeft(p.cooldown, p.cycle), track: theme.Over(sty.Surface.Card, sty.Text.Secondary, .25), fill: ink,
		}}},
		c.small(cooldownText(p.cooldown)),
	}}
	return c.node(ink, pipeProductW, pipeProductH, []core.Widget{
		basic.Text{Content: p.product, Style: th.Text.Body.WithWeight(700).WithColor(ink)},
		c.small(fmt.Sprintf("%.1f/t", p.rate)),
		dial,
		c.small(fmt.Sprintf("%s / %s", groupThousands(p.made), groupThousands(p.outputs*engine.LabMineralCapacity))),
		c.small("stock " + groupThousands(p.stock)),
	})
}

// boosts are the nodes of the creeps boosted with a compound, one per role and part.
func (c labPipelineCard) boosts(uses []labBoostUse) core.Widget {
	sty, th := styleOf(c.th), c.th
	var nodes []core.Widget
	for _, u := range uses {
		title := []core.Widget{basic.Text{Content: roleName(u.role, u.creeps), Style: th.Text.Caption.WithWeight(600).WithColor(sty.Text.Primary).WithMaxLines(1)}}
		if spec, ok := entityIcon(th, u.role); ok {
			title = append([]core.Widget{basic.Icon{Path: spec.path, Size: 14, Color: spec.color}}, title...)
		}
		nodes = append(nodes, c.node(sty.Text.Secondary, 0, 0, []core.Widget{
			basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 4, Children: title},
			c.small(plural(u.creeps, "creep") + " · " + fmt.Sprintf("%d %s", u.parts, strings.ToUpper(u.part))),
			c.small(u.effect()),
			c.small(fmt.Sprintf("%s %s used", groupThousands(u.used()), u.compound)),
		}))
	}
	return basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: theme.Space4, Children: nodes}
}

// node is a rounded box outlined in ink, its lines centred; a zero width or height is the
// content's.
func (c labPipelineCard) node(ink geom.Color, w, h float32, lines []core.Widget) core.Widget {
	sty := styleOf(c.th)
	var box core.Widget = basic.Container{
		Radius: 6, Padding: geom.Symmetric(4, 4),
		Color:  theme.Over(sty.Surface.Card, ink, .08),
		Border: paint.Stroke{Width: 1, Color: theme.Over(sty.Surface.Card, ink, .7)},
		Child: basic.Center{Child: basic.Column{
			Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 1, Children: lines,
		}},
	}
	if w > 0 || h > 0 {
		box = basic.SizedBox{Width: w, Height: h, Child: box}
	}
	return box
}

func (c labPipelineCard) small(text string) core.Widget {
	return basic.Text{Content: text, Style: widgets.MutedStyle(c.th).WithMaxLines(1)}
}

// join is the space between two tiers of nodes, with the connectors drawn down it.
func (c labPipelineCard) join(j pipeJoinV) core.Widget {
	return basic.SizedBox{Height: pipeJoinH, Child: control.CustomPaint{Painter: j}}
}

// roleName is a creep role's name for n creeps, e.g. "haulers"; an unknown role is "creeps".
func roleName(role string, n int) string {
	if n != 1 {
		role += "s"
	}
	return role
}

// mineralInk is a resource's colour as the map's labs show it, so the card and the drums agree.
// cooldownLeft is the share of a cycle of full ticks still to run with left ticks left.
func cooldownLeft(left, full int) float32 {
	if full <= 0 {
		return 0
	}
	return min(max(float32(left)/float32(full), 0), 1)
}

func mineralInk(res string) geom.Color { return iso.MineralColor(res) }

// stopwatch is the cooldown as a stopwatch: a crown on top, and a face whose rim shows
// clockwise the fraction of the cycle left, with a hand where it ends, so it empties as the
// cooldown counts down.
type stopwatch struct {
	fraction    float32
	track, fill geom.Color
}

func (w stopwatch) Paint(cv *paint.Canvas, sz geom.Size) {
	const crown = 3
	r := min(sz.W, sz.H-crown)/2 - 1.5
	if r <= 0 {
		return
	}
	center := geom.Offset{X: sz.W / 2, Y: crown + (sz.H-crown)/2}
	var stem paint.Path
	stem.MoveTo(center.X, center.Y-r)
	stem.LineTo(center.X, center.Y-r-crown)
	stem.MoveTo(center.X-2.5, center.Y-r-crown)
	stem.LineTo(center.X+2.5, center.Y-r-crown)
	cv.DrawPath(&stem, paint.Paint{Stroke: &paint.Stroke{Width: 1.5, Color: w.fill}})
	ringGauge(w).paintAt(cv, center, r, 2.5)
	f := min(max(w.fraction, 0), 1)
	angle := float64(f)*2*math.Pi - math.Pi/2
	var hand paint.Path
	hand.MoveTo(center.X, center.Y)
	hand.LineTo(center.X+float32(math.Cos(angle))*(r-3), center.Y+float32(math.Sin(angle))*(r-3))
	cv.DrawPath(&hand, paint.Paint{Stroke: &paint.Stroke{Width: 1.5, Color: w.fill}})
}
