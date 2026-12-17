package ui

import (
	"fmt"
	"slices"

	"go-screeps/internal/engine"
	"go-screeps/internal/iso"
	"go-screeps/internal/screeps"
	"go-screeps/internal/ui/widgets"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
)

// factoryDetails is what a factory makes, its cooldown and what it holds of its product's
// components.
type factoryDetails struct {
	product        string // the product it made last, "" before its first
	level          int
	cooldown, full int                // ticks left, and the product's COMMODITIES cooldown
	components     []factoryComponent // the product's, by name
	runs           int                // runs the factory holds every component for
	// operated and operatedFull are the OPERATE_FACTORY effect's ticks left and length, 0 when
	// it is not operated.
	operated, operatedFull int
	target                 string // the commodity its owner's chain makes, when its bot keeps one
}

// factoryComponent is one of the product's components: what the factory holds and what a run
// takes.
type factoryComponent struct {
	res          string
	held, perRun int
}

func describeFactory(obj screeps.RoomObject, tick int64) *factoryDetails {
	f := &factoryDetails{}
	f.product, _ = obj.Raw["product"].(string)
	f.level, _ = intField(obj.Raw, "level")
	f.operated, f.operatedFull = iso.FactoryOperated(obj, tick)
	if end, ok := intField(obj.Raw, "cooldownTime"); ok && int64(end) > tick {
		f.cooldown = end - int(tick)
	}
	recipe, ok := engine.Commodities[f.product]
	if !ok {
		return f
	}
	f.full = max(recipe.Cooldown, f.cooldown)
	f.runs = -1
	for _, res := range sortedComponents(f.product) {
		held, _ := intField(obj.Store, res)
		per := recipe.Components[res]
		f.components = append(f.components, factoryComponent{res: res, held: held, perRun: per})
		if n := held / per; f.runs < 0 || n < f.runs {
			f.runs = n
		}
	}
	f.runs = max(f.runs, 0)
	return f
}

// depositDetails is a deposit's resource, cooldown, harvest and decay, and the players whose
// creeps stand beside it.
type depositDetails struct {
	resource       string
	cooldown, last int // ticks left, and the cooldown its last harvest set
	harvested      int
	decay          int // ticks until it goes
	workers        []depositWorker
}

// depositWorker is a player with creeps beside a deposit.
type depositWorker struct {
	user   string
	creeps int
}

func describeDeposit(obj screeps.RoomObject, tick int64) *depositDetails {
	d := &depositDetails{}
	d.resource, _ = obj.Raw["depositType"].(string)
	d.harvested, _ = intField(obj.Raw, "harvested")
	d.last, _ = intField(obj.Raw, "lastCooldown")
	if end, ok := intField(obj.Raw, "cooldownTime"); ok && int64(end) > tick {
		d.cooldown = end - int(tick)
	}
	if end, ok := intField(obj.Raw, "decayTime"); ok {
		d.decay = max(end-int(tick), 0)
	}
	return d
}

// depositWorkersOf is each player with creeps beside dep, by name.
func depositWorkersOf(dep screeps.RoomObject, objects []screeps.RoomObject) []depositWorker {
	count := map[string]int{}
	for _, o := range objects {
		if o.Type == "creep" && o.User != "" && max(abs(o.X-dep.X), abs(o.Y-dep.Y)) <= 1 {
			count[o.User]++
		}
	}
	var out []depositWorker
	for u, n := range count {
		out = append(out, depositWorker{user: u, creeps: n})
	}
	slices.SortFunc(out, func(a, b depositWorker) int {
		if a.user < b.user {
			return -1
		}
		return 1
	})
	return out
}

// factoryHeroDial is the side in pixels of the hero row's cooldown dial.
const factoryHeroDial = 54

// factorySection is a factory's card body: its product and cooldown, then a table of what it
// holds of each component against a run.
type factorySection struct {
	f  *factoryDetails
	th *theme.Theme
}

func (s factorySection) rows() []core.Widget {
	f, th := s.f, s.th
	rows := []core.Widget{s.product()}
	if len(f.components) == 0 {
		return rows
	}
	table := [][3]string{{"Resource", "Held", "Per run"}}
	for _, c := range f.components {
		table = append(table, [3]string{c.res, groupThousands(c.held), groupThousands(c.perRun)})
	}
	sty := styleOf(th)
	foot := basic.Text{Content: plural(f.runs, "run") + " ready", Style: th.Text.Caption.WithWeight(600).WithColor(sty.Gauge.Health)}
	if f.runs == 0 {
		foot = basic.Text{Content: "Short of a run", Style: widgets.MutedStyle(th)}
	}
	return append(rows, widgets.Muted(th, "Components"), resourceTable(th, table, foot))
}

// product is the factory's lead block: what it is making with its cooldown dial, then its level
// and the operated effect's time left once it has a level, then the chain's target when that is
// another commodity.
func (s factorySection) product() core.Widget {
	f, th := s.f, s.th
	sty := styleOf(th)
	title, sub := "No product yet", ""
	if f.product != "" {
		title, sub = "Making "+f.product, fmt.Sprintf("%d per run", engine.Commodities[f.product].Amount)
	}
	ink := resourceInk(th, f.product)
	if f.product == "" {
		ink = sty.Text.Secondary
	}
	fraction := float32(0)
	if f.full > 0 {
		fraction = float32(f.cooldown) / float32(f.full)
	}
	icon, _ := resourceIcon(f.product)
	lines := []core.Widget{heroLead(th, ink, icon, title, sub, heroDial(th, ink, cooldownText(f.cooldown), "cooldown", fraction))}
	divider := basic.SizedBox{Height: 1, Child: basic.Container{Color: sty.Surface.Border}}
	if f.level > 0 {
		lines = append(lines, divider, s.levelRow())
	}
	if f.target != "" && f.target != f.product {
		lines = append(lines, divider, s.targetRow())
	}
	return basic.Container{
		Radius: 6, Padding: geom.All(8),
		Color:  theme.Over(sty.Surface.Card, ink, .06),
		Border: paint.Stroke{Width: 1, Color: sty.Surface.Border},
		Child:  basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 8, Children: lines},
	}
}

// levelRow is the factory's level on a gold diamond, and a bar of the operated effect's ticks
// left.
func (s factorySection) levelRow() core.Widget {
	f, th := s.f, s.th
	sty := styleOf(th)
	label := "Not operated"
	if f.operated > 0 {
		label = fmt.Sprintf("Operated · %s / %s ticks left", groupThousands(f.operated), groupThousands(f.operatedFull))
	}
	bar := stacked.gauge(label, "", f.operated, f.operatedFull, sty.Gauge.Operated, th)
	return basic.Row{Cross: layout.CrossCenter, Spacing: 8, Children: []core.Widget{
		levelBadge(th, f.level),
		basic.Text{Content: fmt.Sprintf("Level %d", f.level), Style: th.Text.Caption.WithWeight(700)},
		basic.Expanded{Child: bar},
	}}
}

// targetRow is the commodity the factory's chain makes: what a run of it makes, and its level.
func (s factorySection) targetRow() core.Widget {
	f, th := s.f, s.th
	sty := styleOf(th)
	ink := resourceInk(th, f.target)
	recipe := engine.Commodities[f.target]
	sub := fmt.Sprintf("%d per run", recipe.Amount)
	if recipe.Level > 0 {
		sub += fmt.Sprintf(" · Level %d", recipe.Level)
	}
	lead := []core.Widget{basic.Text{Content: "↳", Style: th.Text.Body.WithColor(sty.Text.Secondary)}}
	if icon, ok := resourceIcon(f.target); ok {
		lead = append(lead, basic.Icon{Path: icon, Size: 18, Color: ink})
	}
	lead = append(lead, basic.Expanded{Child: basic.Column{Size: layout.MainMin, Spacing: 2, Children: []core.Widget{
		basic.Row{Size: layout.MainMin, Spacing: 4, Children: []core.Widget{
			basic.Text{Content: "Chain target:", Style: th.Text.Caption},
			basic.Text{Content: f.target, Style: th.Text.Caption.WithWeight(700).WithColor(ink)},
		}},
		basic.Text{Content: sub, Style: widgets.MutedStyle(th).WithMaxLines(1)},
	}}})
	return basic.Row{Cross: layout.CrossCenter, Spacing: 8, Children: lead}
}

// levelBadgeSize is the side in pixels of a level's diamond.
const levelBadgeSize = 22

// levelBadge is level on a gold diamond outline.
func levelBadge(th *theme.Theme, level int) core.Widget {
	gold := styleOf(th).Gauge.Operated
	return basic.SizedBox{Width: levelBadgeSize, Height: levelBadgeSize, Child: basic.Stack{
		Alignment: layout.AlignCenter, Fit: layout.StackExpand,
		Children: []core.Widget{
			control.CustomPaint{Painter: diamondOutline{color: gold}},
			basic.Center{Child: basic.Text{Content: fmt.Sprint(level), Style: th.Text.Caption.WithWeight(700).WithColor(gold)}},
		},
	}}
}

// diamondOutline strokes a diamond touching the middle of each side.
type diamondOutline struct{ color geom.Color }

func (d diamondOutline) Paint(cv *paint.Canvas, sz geom.Size) {
	var p paint.Path
	p.MoveTo(sz.W/2, 1)
	p.LineTo(sz.W-1, sz.H/2)
	p.LineTo(sz.W/2, sz.H-1)
	p.LineTo(1, sz.H/2)
	p.Close()
	cv.DrawPath(&p, paint.Paint{Stroke: &paint.Stroke{Width: 1.5, Color: d.color}})
}

// depositSection is a deposit's card body: its resource and cooldown, its harvest and decay,
// and who is working it.
type depositSection struct {
	d     *depositDetails
	users map[string]string
	th    *theme.Theme
}

func (s depositSection) rows() []core.Widget {
	d, th := s.d, s.th
	sub := "never harvested"
	if d.last > 0 {
		sub = fmt.Sprintf("last cooldown %d", d.last)
	}
	rows := []core.Widget{
		heroRow(th, d.resource, d.resource, sub, d.cooldown, max(d.last, d.cooldown), "cooldown"),
		resourceTable(th, [][3]string{
			{"Harvested", "", groupThousands(d.harvested)},
			{"Decays in", "", groupThousands(d.decay) + " ticks"},
		}, nil),
	}
	if len(d.workers) == 0 {
		return append(rows, widgets.Muted(th, "No creeps working it"))
	}
	var chips []core.Widget
	for _, w := range d.workers {
		name := w.user
		if n := s.users[w.user]; n != "" {
			name = n
		}
		ink := iso.UserColor(w.user)
		chips = append(chips, basic.Container{
			Radius: 5, Padding: geom.Symmetric(8, 3),
			Color:  theme.Over(styleOf(th).Surface.Card, ink, .12),
			Border: paint.Stroke{Width: 1, Color: theme.Over(styleOf(th).Surface.Card, ink, .6)},
			Child:  basic.Text{Content: name + " · " + plural(w.creeps, "creep"), Style: th.Text.Caption.WithWeight(600).WithColor(ink)},
		})
	}
	return append(rows, widgets.Muted(th, "Worked by"), basic.Wrap{Spacing: 6, RunSpacing: 4, Children: chips})
}

// cooldownText is a cooldown as every card counts it: down, in ticks left, or Ready.
func cooldownText(left int) string {
	if left <= 0 {
		return "Ready"
	}
	return plural(left, "tick")
}

// heroRow is a card's lead: res's icon, a title and a line under it in res's colour, and a
// dial of the cooldown left out of full, emptying as it runs, with caption under the count.
func heroRow(th *theme.Theme, res, title, sub string, left, full int, caption string) core.Widget {
	ink := resourceInk(th, res)
	if res == "" {
		ink = styleOf(th).Text.Secondary
	}
	fraction := float32(0)
	if full > 0 {
		fraction = float32(left) / float32(full)
	}
	icon, _ := resourceIcon(res)
	return heroRowDial(th, ink, icon, title, sub, heroDial(th, ink, cooldownText(left), caption, fraction))
}

// heroRowDial is a card's lead in ink: icon when not nil, a title and a line under it, and dial
// at the end when not nil.
func heroRowDial(th *theme.Theme, ink geom.Color, icon *paint.Path, title, sub string, dial core.Widget) core.Widget {
	sty := styleOf(th)
	return basic.Container{
		Radius: 6, Padding: geom.All(8),
		Color:  theme.Over(sty.Surface.Card, ink, .06),
		Border: paint.Stroke{Width: 1, Color: sty.Surface.Border},
		Child:  heroLead(th, ink, icon, title, sub, dial),
	}
}

// heroLead is a hero row's content without its box.
func heroLead(th *theme.Theme, ink geom.Color, icon *paint.Path, title, sub string, dial core.Widget) core.Widget {
	lead := []core.Widget{}
	if icon != nil {
		lead = append(lead, basic.Icon{Path: icon, Size: 28, Color: ink})
	}
	lead = append(lead, basic.Expanded{Child: basic.Column{Size: layout.MainMin, Spacing: 2, Children: []core.Widget{
		basic.Text{Content: title, Style: th.Text.Title.WithWeight(700).WithColor(ink).WithMaxLines(1)},
		basic.Text{Content: sub, Style: widgets.MutedStyle(th).WithMaxLines(1)},
	}}})
	if dial != nil {
		lead = append(lead, dial)
	}
	return basic.Row{Cross: layout.CrossCenter, Spacing: 8, Children: lead}
}

// heroDial is a hero row's dial: a ring filled fraction of the way round in ink, with count and
// caption under it inside.
func heroDial(th *theme.Theme, ink geom.Color, count, caption string, fraction float32) core.Widget {
	sty := styleOf(th)
	return basic.SizedBox{Width: factoryHeroDial, Height: factoryHeroDial, Child: basic.Stack{
		Alignment: layout.AlignCenter, Fit: layout.StackExpand,
		Children: []core.Widget{
			control.CustomPaint{Painter: ringGauge{fraction: fraction, track: theme.Over(sty.Surface.Card, sty.Text.Secondary, .15), fill: ink}},
			basic.Center{Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossCenter, Children: []core.Widget{
				basic.Text{Content: count, Style: th.Text.Caption.WithWeight(700)},
				basic.Text{Content: caption, Style: widgets.MutedStyle(th).WithSize(9)},
			}}},
		},
	}}
}

// resourceTable is a bordered table of rows, the first cell of each a resource in its colour
// with its icon when it has one; with a foot, the first row is a header and foot closes it.
func resourceTable(th *theme.Theme, rows [][3]string, foot core.Widget) core.Widget {
	sty := styleOf(th)
	var lines []core.Widget
	for i, r := range rows {
		header := foot != nil && i == 0
		style := th.Text.Caption
		first := core.Widget(basic.Text{Content: r[0], Style: style.WithMaxLines(1)})
		if header {
			style = widgets.MutedStyle(th)
			first = basic.Text{Content: r[0], Style: style}
		} else if foot != nil {
			ink := resourceInk(th, r[0])
			cell := []core.Widget{}
			if p, ok := resourceIcon(r[0]); ok {
				cell = append(cell, basic.Icon{Path: p, Size: 14, Color: ink})
			}
			cell = append(cell, basic.Text{Content: r[0], Style: style.WithWeight(600).WithColor(ink).WithMaxLines(1)})
			first = basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 5, Children: cell}
		}
		cells := []core.Widget{basic.Expanded{Child: first}}
		for _, v := range r[1:] {
			if v != "" || foot != nil {
				cells = append(cells, basic.SizedBox{Width: 52, Child: basic.Align{Alignment: layout.AlignCenterRight, Child: basic.Text{Content: v, Style: style}}})
			}
		}
		lines = append(lines, basic.Padding{Insets: geom.Symmetric(8, 3), Child: basic.Row{Cross: layout.CrossCenter, Spacing: 8, Children: cells}})
	}
	if foot != nil {
		lines = append(lines, basic.Padding{Insets: geom.Symmetric(8, 3), Child: basic.Center{Child: foot}})
	}
	return basic.Container{
		Radius: 6, Border: paint.Stroke{Width: 1, Color: sty.Surface.Border},
		Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 1, Children: lines},
	}
}
