package ui

import (
	"fmt"

	"go-screeps/internal/engine"
	"go-screeps/internal/screeps"
	"go-screeps/internal/ui/icons"
	"go-screeps/internal/ui/widgets"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
)

// factoryPipeline is the room's factory and its product: the components it is fed from, what
// it has made, and where the product goes.
type factoryPipeline struct {
	factory         bool
	product         string
	perRun, energy  int // units a run makes, and energy a run takes
	cooldown, cycle int // ticks of cooldown left, of the product's COMMODITIES cooldown
	made            int // units of the product since the factory began it
	inputs          []factoryInput
	stock, sold     int  // the product in the room's storage, terminal and factory; sold from its terminal lately
	market          bool // sold is known: the viewer runs the world
}

// factoryInput is a component other than energy: what the room holds of it and, for a bar,
// the mineral it is compressed from.
type factoryInput struct {
	res     string
	held    int
	deposit bool         // a deposit resource, brought home from a highway
	bar     *factoryStep // the mineral it is made from in the same factory, for a bar
}

// factoryStep is a bar's own recipe: the mineral and how much the room holds, what a run
// takes and makes, and its cooldown.
type factoryStep struct {
	mineral           string
	held, take, makes int
	cooldown          int
}

// factoryPipelineOf reads the room's factory pipeline from its objects at tick now, with the
// deals of its owner's terminal when deals is not nil.
func factoryPipelineOf(objects []screeps.RoomObject, now int64, deals []engine.Transaction) factoryPipeline {
	var p factoryPipeline
	stock := map[string]int{}
	var factory screeps.RoomObject
	for _, o := range objects {
		switch o.Type {
		case "factory":
			factory, p.factory = o, true
		case "storage", "terminal":
		default:
			continue
		}
		for res := range o.Store {
			n, _ := intField(o.Store, res)
			stock[res] += n
		}
	}
	if !p.factory {
		return p
	}
	f := describeFactory(factory, now)
	p.product, p.cooldown, p.cycle = f.product, f.cooldown, f.full
	p.made, _ = intField(factory.Raw, "produced")
	recipe, ok := engine.Commodities[p.product]
	if !ok {
		return p
	}
	p.perRun, p.energy = recipe.Amount, recipe.Components[engine.ResourceEnergy]
	for _, res := range sortedComponents(p.product) {
		if res == engine.ResourceEnergy {
			continue
		}
		in := factoryInput{res: res, held: stock[res], deposit: depositChain[res] == res}
		if m := barMineral(res); m != "" {
			r := engine.Commodities[res]
			in.bar = &factoryStep{mineral: m, held: stock[m], take: r.Components[m], makes: r.Amount, cooldown: r.Cooldown}
		}
		p.inputs = append(p.inputs, in)
	}
	p.stock = stock[p.product]
	p.market, p.sold = deals != nil, soldFrom(factory, p.product, deals)
	return p
}

// soldFrom is how much of res the owner of factory sold from its room in deals: the deals that
// filled a market order, not sends.
func soldFrom(factory screeps.RoomObject, res string, deals []engine.Transaction) int {
	sold := 0
	for _, d := range deals {
		if d.Order != nil && d.Sender == factory.User && d.From == factory.Room && d.ResourceType == res {
			sold += d.Amount
		}
	}
	return sold
}

// factorySummary is the Factory card's folded header.
func factorySummary(p factoryPipeline) string {
	switch {
	case !p.factory:
		return "no factory"
	case p.product == "":
		return "idle"
	case p.cooldown > 0:
		return fmt.Sprintf("%s · %d/%d", p.product, p.cycle-p.cooldown, p.cycle)
	}
	return p.product + " · ready"
}

// The Factory card's diagram, top to bottom: the inputs side by side, each bar under the
// mineral it is made from, then the product, then the market.
const (
	pipeJoinH     = 22
	pipeInputH    = 58
	pipeFactoryW  = 132
	pipeFactoryH  = 104
	pipeMarketW   = 120
	pipeMarketH   = 64
	pipeInputsGap = 8
)

// factoryPipelineCard is the Factory layer's card body.
type factoryPipelineCard struct {
	core.StatelessBase
	room string
	p    factoryPipeline
	th   *theme.Theme
}

func (c factoryPipelineCard) Build(core.BuildContext) core.Widget {
	th, p := c.th, c.p
	switch {
	case !p.factory:
		return widgets.Muted(th, "No factory in "+c.room)
	case p.product == "":
		return widgets.Muted(th, "The factory in "+c.room+" has made nothing yet")
	}
	n := len(p.inputs)
	var columns []core.Widget
	var inks []geom.Color
	for _, in := range p.inputs {
		columns = append(columns, basic.Expanded{Child: c.input(in)})
		inks = append(inks, resourceInk(th, in.res))
	}
	ink := resourceInk(th, p.product)
	rows := []core.Widget{
		basic.Row{Cross: layout.CrossEnd, Spacing: pipeInputsGap, Children: columns},
		c.join(pipeJoinV{from: inks, n: n}),
		basic.Center{Child: c.factory()},
		c.join(pipeJoinV{from: []geom.Color{ink}, n: 1}),
		basic.Center{Child: c.market()},
	}
	return basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Children: rows}
}

// input is a component's column: its node and, for a bar, the mineral's node above it.
func (c factoryPipelineCard) input(in factoryInput) core.Widget {
	ink := resourceInk(c.th, in.res)
	sub := ""
	if in.deposit {
		sub = "from highway deposits"
	}
	node := c.node(in.res, ink, 0, pipeInputH, []core.Widget{c.title(in.res, ink), c.small(groupThousands(in.held) + " held"), c.small(sub)})
	if in.bar == nil {
		return node
	}
	b := in.bar
	mink := resourceInk(c.th, b.mineral)
	mineral := c.node(b.mineral, mink, 0, pipeInputH, []core.Widget{c.title(b.mineral, mink), c.small(groupThousands(b.held) + " held")})
	node = c.node(in.res, ink, 0, pipeInputH, []core.Widget{
		c.title(in.res, ink), c.small(groupThousands(in.held) + " held"),
		c.small(fmt.Sprintf("%d %s → %d · cd %d", b.take, b.mineral, b.makes, b.cooldown)),
	})
	return basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Children: []core.Widget{
		mineral, c.join(pipeJoinV{from: []geom.Color{mink}, n: 1}), node,
	}}
}

// factory is the product's node: what a run makes and takes of energy, a dial of the
// cooldown, and what it has made.
func (c factoryPipelineCard) factory() core.Widget {
	sty, th, p := styleOf(c.th), c.th, c.p
	ink := resourceInk(th, p.product)
	elapsed := float32(0)
	if p.cycle > 0 {
		elapsed = float32(p.cycle-p.cooldown) / float32(p.cycle)
	}
	dial := basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 5, Children: []core.Widget{
		basic.SizedBox{Width: pipeDialSize, Height: pipeDialSize, Child: control.CustomPaint{Painter: stopwatch{
			fraction: elapsed, track: theme.Over(sty.Surface.Card, sty.Text.Secondary, .25), fill: ink,
		}}},
		c.small(fmt.Sprintf("%d / %d", p.cycle-p.cooldown, p.cycle)),
	}}
	return c.node(p.product, ink, pipeFactoryW, pipeFactoryH, []core.Widget{
		c.title(p.product, ink),
		c.small(fmt.Sprintf("%d per run · %d energy", p.perRun, p.energy)),
		dial,
		c.small(groupThousands(p.made) + " made"),
	})
}

// market is where the product goes: the room's stock of it and, when the viewer runs the
// world, what its terminal sold lately.
func (c factoryPipelineCard) market() core.Widget {
	sty, th, p := styleOf(c.th), c.th, c.p
	lines := []core.Widget{
		basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 5, Children: []core.Widget{
			basic.Icon{Path: icons.Glyph("market"), Size: 14, Color: sty.Text.Secondary},
			basic.Text{Content: "market", Style: th.Text.Caption.WithWeight(700)},
		}},
		c.small(groupThousands(p.stock) + " in stock"),
	}
	if p.market {
		lines = append(lines, c.small(groupThousands(p.sold)+" sold lately"))
	}
	return c.node("", sty.Text.Secondary, pipeMarketW, pipeMarketH, lines)
}

func (c factoryPipelineCard) title(res string, ink geom.Color) core.Widget {
	th := c.th
	text := basic.Text{Content: res, Style: th.Text.Body.WithWeight(700).WithColor(ink).WithMaxLines(1)}
	p, ok := resourceIcon(res)
	if !ok {
		return text
	}
	return basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 5, Children: []core.Widget{
		basic.Icon{Path: p, Size: 16, Color: ink}, text,
	}}
}

// node is labPipelineCard's node, drawn in ink.
func (c factoryPipelineCard) node(_ string, ink geom.Color, w, h float32, lines []core.Widget) core.Widget {
	var kept []core.Widget
	for _, l := range lines {
		if t, ok := l.(basic.Text); ok && t.Content == "" {
			continue
		}
		kept = append(kept, l)
	}
	return labPipelineCard{th: c.th}.node(ink, w, h, kept)
}

func (c factoryPipelineCard) small(text string) core.Widget {
	return labPipelineCard{th: c.th}.small(text)
}

func (c factoryPipelineCard) join(j pipeJoinV) core.Widget {
	return basic.SizedBox{Height: pipeJoinH, Child: control.CustomPaint{Painter: j}}
}

// pipeJoinV draws a line down from the middle of each of n columns across its width, each in
// its from colour, to the middle of its bottom edge, with a dot where each leaves and where
// they meet.
type pipeJoinV struct {
	from []geom.Color
	n    int
}

func (j pipeJoinV) Paint(cv *paint.Canvas, sz geom.Size) {
	if len(j.from) == 0 {
		return
	}
	to := geom.Offset{X: sz.W / 2, Y: sz.H}
	gap := float32(pipeInputsGap)
	colW := (sz.W - gap*float32(j.n-1)) / float32(j.n)
	for i, col := range j.from {
		x := colW/2 + float32(i)*(colW+gap)
		var p paint.Path
		p.MoveTo(x, 0)
		p.CubeTo(x, sz.H*0.6, to.X, sz.H*0.4, to.X, to.Y)
		cv.DrawPath(&p, paint.Paint{Stroke: &paint.Stroke{Width: 1.5, Color: col}})
		dot(cv, geom.Offset{X: x, Y: 2}, col)
	}
	dot(cv, geom.Offset{X: to.X, Y: to.Y - 2}, j.from[len(j.from)-1])
}

func dot(cv *paint.Canvas, at geom.Offset, col geom.Color) {
	var d paint.Path
	d.AddArc(at, 2, 0, 6.283185)
	cv.DrawPath(&d, paint.Paint{Color: col})
}
