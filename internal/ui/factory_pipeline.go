package ui

import (
	"fmt"
	"strings"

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

// factoryPipeline is the room's factory and the head of its chain: the chain's target when its
// owner's bot keeps one the factory is working toward, else what it makes. It holds the
// components the head is made from, what the factory has made of it, and where it goes.
type factoryPipeline struct {
	factory         bool
	product         string // the head
	making          string // what the factory made last
	perRun, energy  int    // units a run of the head makes, and energy it takes
	level           int    // the head's recipe level, 0 for one any factory makes
	factoryLevel    int
	operated, full  int // the OPERATE_FACTORY effect's ticks left and length
	cooldown, cycle int // ticks of cooldown left, of the made product's COMMODITIES cooldown
	made            int // units of the head the factory has made since it was built
	inputs          []factoryInput
	stock, sold     int  // the head in the room's storage, terminal and factory; sold from its terminal lately
	market          bool // sold is known: the viewer runs the world
}

// factoryInput is a component of the head other than energy: what the room holds of it and a
// run of the head takes, and how the factory makes it: from a mineral for a bar, from parts for
// another commodity.
type factoryInput struct {
	res        string
	held, need int
	bar        *factoryStep  // the mineral it is made from in the same factory, for a bar
	parts      []factoryPart // its own components but energy, for another commodity
}

// factoryPart is a component of an input and what the room holds of it.
type factoryPart struct {
	res  string
	held int
}

// factoryStep is a bar's own recipe: the mineral and how much the room holds, what a run
// takes and makes, and its cooldown.
type factoryStep struct {
	mineral           string
	held, take, makes int
	cooldown          int
}

// factoryPipelineOf reads the room's factory pipeline from its objects at tick now, toward
// target when its bot keeps one, with the deals of its owner's terminal when deals is not nil.
func factoryPipelineOf(objects []screeps.RoomObject, now int64, target string, deals []engine.Transaction) factoryPipeline {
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
	p.making, p.cooldown, p.cycle = f.product, f.cooldown, f.full
	p.factoryLevel, p.operated, p.full = f.level, f.operated, f.operatedFull
	p.product = chainHead(target, p.making)
	recipe, ok := engine.Commodities[p.product]
	if !ok {
		return p
	}
	p.made = madeOf(factory, p.product)
	p.perRun, p.energy, p.level = recipe.Amount, recipe.Components[engine.ResourceEnergy], recipe.Level
	for _, res := range sortedComponents(p.product) {
		if res == engine.ResourceEnergy {
			continue
		}
		in := factoryInput{res: res, held: stock[res], need: recipe.Components[res]}
		if m := barMineral(res); m != "" {
			r := engine.Commodities[res]
			in.bar = &factoryStep{mineral: m, held: stock[m], take: r.Components[m], makes: r.Amount, cooldown: r.Cooldown}
		} else if _, made := engine.Commodities[res]; made {
			for _, part := range sortedComponents(res) {
				if part != engine.ResourceEnergy {
					in.parts = append(in.parts, factoryPart{res: part, held: stock[part]})
				}
			}
		}
		p.inputs = append(p.inputs, in)
	}
	p.stock = stock[p.product]
	p.market, p.sold = deals != nil, soldFrom(factory, p.product, deals)
	return p
}

// chainHead is the commodity the Factory card leads to: target when the factory is making it or
// something in its recipes, else what it is making.
func chainHead(target, making string) string {
	if _, ok := engine.Commodities[target]; ok && (making == "" || inRecipe(target, making)) {
		return target
	}
	return making
}

// inRecipe says whether res is product or a commodity in product's recipes, all the way down.
// The minerals under the bars are left out: the factory only makes one by decompressing a bar,
// which no chain asks of it.
func inRecipe(product, res string) bool {
	if product == res {
		return true
	}
	for c := range engine.Commodities[product].Components {
		if c != engine.ResourceEnergy && len(c) > 1 && inRecipe(c, res) {
			return true
		}
	}
	return false
}

// madeOf is how much of res the factory has made since it was built.
func madeOf(factory screeps.RoomObject, res string) int {
	if m, ok := factory.Raw["madeOf"].(map[string]any); ok {
		n, _ := intField(m, res)
		return n
	}
	if p, _ := factory.Raw["product"].(string); p == res {
		n, _ := intField(factory.Raw, "made")
		return n
	}
	return 0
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
	}
	return p.product + " · " + strings.ToLower(cooldownText(p.cooldown))
}

// The Factory card's diagram, top to bottom: the head's inputs side by side, each under what
// the factory makes it from, then the head, then the market.
const (
	pipeJoinH         = 22
	pipeInputH        = 76
	pipeFactoryW      = 132
	pipeFactoryH      = 104
	pipeLevelledW     = 220
	pipeLevelledH     = 150
	pipeMarketW       = 120
	pipeMarketH       = 70
	pipeInputsGap     = 8
	pipeHighlightEdge = 2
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

// input is a component's column: its node and, above it, the mineral it is made from for a bar
// or its parts for another commodity. The one the factory is making now stands out.
func (c factoryPipelineCard) input(in factoryInput) core.Widget {
	th := c.th
	ink := resourceInk(th, in.res)
	have := groupThousands(in.held) + " / " + groupThousands(in.need)
	lines := []core.Widget{c.title(in.res, ink)}
	if in.held >= in.need {
		lines = append(lines, basic.Text{Content: have + " ✓", Style: th.Text.Caption.WithColor(styleOf(th).Gauge.Health).WithMaxLines(1)})
	} else {
		lines = append(lines, c.small(have))
	}
	var above core.Widget
	switch {
	case in.bar != nil:
		b := in.bar
		mink := resourceInk(th, b.mineral)
		above = c.node(b.mineral, mink, 0, pipeInputH, []core.Widget{c.title(b.mineral, mink), c.small(groupThousands(b.held) + " held")})
		lines = append(lines, c.small(fmt.Sprintf("%d %s → %d in %d ticks", b.take, b.mineral, b.makes, b.cooldown)))
	case len(in.parts) > 0:
		var parts []core.Widget
		for _, part := range in.parts {
			parts = append(parts, c.title(part.res, resourceInk(th, part.res)), c.small(groupThousands(part.held)+" held"))
		}
		above = c.node("", ink, 0, pipeInputH, parts)
	}
	making := in.res == c.p.making && in.res != c.p.product
	if making {
		lines = append(lines, basic.Text{Content: "making now · " + cooldownText(c.p.cooldown), Style: th.Text.Caption.WithWeight(600).WithColor(styleOf(th).Gauge.Spawn).WithMaxLines(1)})
	}
	node := c.node(in.res, ink, 0, pipeInputH, lines)
	if making {
		node = basic.Container{Radius: 7, Border: paint.Stroke{Width: pipeHighlightEdge, Color: styleOf(th).Gauge.Spawn}, Child: node}
	}
	if above == nil {
		return node
	}
	return basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Children: []core.Widget{
		above, c.join(pipeJoinV{from: []geom.Color{ink}, n: 1}), node,
	}}
}

// factory is the head's node: its level when it has one, what a run makes and takes of energy,
// a dial of the cooldown, the operated effect's time left for a levelled head, and what it has
// made.
func (c factoryPipelineCard) factory() core.Widget {
	sty, th, p := styleOf(c.th), c.th, c.p
	ink := resourceInk(th, p.product)
	dial := basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 5, Children: []core.Widget{
		basic.SizedBox{Width: pipeDialSize, Height: pipeDialSize, Child: control.CustomPaint{Painter: stopwatch{
			fraction: cooldownLeft(p.cooldown, p.cycle), track: theme.Over(sty.Surface.Card, sty.Text.Secondary, .25), fill: ink,
		}}},
		c.small(cooldownText(p.cooldown)),
	}}
	run := c.small(fmt.Sprintf("%d per run · %d energy", p.perRun, p.energy))
	made := c.small(groupThousands(p.made) + " made")
	if p.level == 0 {
		return c.node(p.product, ink, pipeFactoryW, pipeFactoryH, []core.Widget{c.title(p.product, ink), run, dial, made})
	}
	head := basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 6, Children: []core.Widget{
		c.title(p.product, ink), levelBadge(th, p.level),
		basic.Text{Content: fmt.Sprintf("Level %d", p.level), Style: th.Text.Caption.WithWeight(700).WithColor(sty.Gauge.Operated)},
	}}
	label := "Not operated"
	if p.operated > 0 && p.factoryLevel == p.level {
		label = fmt.Sprintf("Operated · %s ticks left", groupThousands(p.operated))
	}
	bar := basic.Padding{Insets: geom.Symmetric(10, 2), Child: stacked.gauge(label, "", p.operated, p.full, sty.Gauge.Operated, th)}
	return c.node(p.product, ink, pipeLevelledW, pipeLevelledH, []core.Widget{head, run, dial, bar, made})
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
