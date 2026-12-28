package ui

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/interact"
	"github.com/bankai-tensei/gowaku/widgets/overlay"

	"go-screeps/internal/engine"
	"go-screeps/internal/lua"
	"go-screeps/internal/ui/widgets"
)

const summaryCardHeight = 70

type roomCardLayout struct {
	room   dashboardRoom
	kind   string
	th     *theme.Theme
	target string
}

func (c roomCardLayout) text(text string) core.Widget {
	return basic.Text{Content: text, Style: c.th.Text.Caption.WithSize(11)}
}

func (c roomCardLayout) identity() core.Widget {
	sty := styleOf(c.th)
	tag, ink := "Owned", sty.Status.Info
	if c.room.hostiles > 0 {
		tag, ink = "Threat", sty.Status.Danger
	} else if c.kind == "expansion" {
		tag, ink = "Expansion", sty.Status.Raid
	}
	return basic.Row{Cross: layout.CrossCenter, Spacing: 4, Children: []core.Widget{basic.Text{Content: "●", Style: c.th.Text.Caption.WithColor(sty.Status.Success)}, basic.Text{Content: c.room.name + " — " + c.room.owner, Style: c.th.Text.Caption.WithWeight(600)}, basic.Container{Color: theme.Over(sty.Surface.Card, ink, .16), Radius: 4, Padding: geom.Symmetric(4, 1), Border: paint.Stroke{Width: 1, Color: ink}, Child: basic.Text{Content: tag, Style: c.th.Text.Caption.WithSize(10).WithColor(ink)}}}}
}

func (c roomCardLayout) energy() core.Widget {
	r := c.room
	return stacked.gauge("ϟ  Energy", fmt.Sprintf("%d / %d", r.energy, r.capacity), r.energy, r.capacity, styleOf(c.th).Gauge.Energy, c.th)
}

func (c roomCardLayout) threat(level int) (string, geom.Color) {
	sty := styleOf(c.th)
	switch {
	case level >= 2 || c.room.hostiles > 1:
		return "High", sty.Status.Danger
	case level > 0 || c.room.hostiles > 0:
		return "Medium", sty.Status.Warning
	default:
		return "Low", sty.Status.Success
	}
}

func (c roomCardLayout) compact() core.Widget {
	th := c.th
	threat, ink := c.threat(0)
	header := basic.Row{Cross: layout.CrossCenter, Children: []core.Widget{basic.Expanded{Child: c.identity()}, rclBadge(c.room.level, th)}}
	metrics := basic.Row{Cross: layout.CrossCenter, Spacing: 8, Children: []core.Widget{basic.Expanded{Child: c.energy()}, c.text(fmt.Sprintf("Creeps  %d", c.room.creeps))}}
	side := widgets.Column(basic.Text{Content: "△  " + threat, Style: th.Text.Caption.WithColor(ink)}, c.text("◎  "+dashboardValue(c.target)))
	if c.room.industrial() {
		side = c.stockSummary()
	}
	return basic.Row{Cross: layout.CrossCenter, Spacing: 8, Children: []core.Widget{basic.Expanded{Flex: 3, Child: widgets.Column(header, metrics)}, basic.Expanded{Child: side}, c.text("⌄")}}
}

// stockOrder is the room's stock, energy first, then the rest by amount.
func (c roomCardLayout) stockOrder() []string {
	names := slices.Collect(maps.Keys(c.room.stock))
	slices.SortFunc(names, func(a, b string) int {
		if (a == engine.ResourceEnergy) != (b == engine.ResourceEnergy) {
			if a == engine.ResourceEnergy {
				return -1
			}
			return 1
		}
		if d := c.room.stock[b] - c.room.stock[a]; d != 0 {
			return d
		}
		return strings.Compare(a, b)
	})
	return names
}

// stockChip is an amount of a resource, its symbol in the resource's colour.
func stockChip(th *theme.Theme, res string, n int) core.Widget {
	sty := styleOf(th)
	ink := sty.ResourceColor(res)
	symbol := res
	if res == engine.ResourceEnergy {
		symbol = "ϟ"
	}
	return basic.Container{Radius: 4, Padding: geom.Symmetric(5, 1), Border: paint.Stroke{Width: 1, Color: theme.Over(sty.Surface.Card, ink, .5)}, Child: basic.Row{
		Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 4, Children: []core.Widget{
			basic.Text{Content: symbol, Style: th.Text.Caption.WithSize(11).WithWeight(700).WithColor(ink)},
			basic.Text{Content: shortAmount(n), Style: th.Text.Caption.WithSize(11)},
		},
	}}
}

// shortAmount is n in thousands above 9,999: 171k.
func shortAmount(n int) string {
	if n < 10000 {
		return groupDigits(float64(n))
	}
	return groupDigits(float64(n/1000)) + "k"
}

// stockSummary is a collapsed card's two largest stockpiles and how many more there are.
func (c roomCardLayout) stockSummary() core.Widget {
	names := c.stockOrder()
	var chips []core.Widget
	for _, res := range names[:min(2, len(names))] {
		chips = append(chips, stockChip(c.th, res, c.room.stock[res]))
	}
	if more := len(names) - 2; more > 0 {
		chips = append(chips, c.text(fmt.Sprintf("+%d", more)))
	}
	if len(chips) == 0 {
		return c.text("No stock")
	}
	return basic.Row{Cross: layout.CrossCenter, Spacing: 4, Children: chips}
}

// stockpiles is an expanded card's stock, two to a row, and its terminal.
func (c roomCardLayout) stockpiles() core.Widget {
	sty := styleOf(c.th)
	rows := []core.Widget{basic.Text{Content: "▤  Stockpiles", Style: widgets.MutedStyle(c.th).WithSize(10)}}
	names := c.stockOrder()
	for i := 0; i < len(names); i += 2 {
		pair := []core.Widget{basic.Expanded{Child: stockChip(c.th, names[i], c.room.stock[names[i]])}}
		if i+1 < len(names) {
			pair = append(pair, basic.Expanded{Child: stockChip(c.th, names[i+1], c.room.stock[names[i+1]])})
		} else {
			pair = append(pair, basic.Expanded{Child: basic.SizedBox{}})
		}
		rows = append(rows, basic.Row{Spacing: 4, Children: pair})
	}
	if c.room.terminal {
		cd := "ready"
		if c.room.terminalCD > 0 {
			cd = "cooldown " + cooldownText(c.room.terminalCD)
		}
		rows = append(rows, c.status("▤  Terminal · "+cd, shortAmount(c.room.terminalEnergy)+" energy", sty.Text.Primary))
	}
	return basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 3, Children: rows}
}

func (c roomCardLayout) expanded(strategy lua.BotSummary) core.Widget {
	th := c.th
	r := c.room
	sty := styleOf(th)
	threat, ink := c.threat(strategy.ThreatLevel)
	next, saving := strategy.NextSpawn, "none"
	if goal, ok := strings.CutPrefix(next, "saving for "); ok {
		next = goal
		if strategy.NextSpawnNeed > 0 {
			saving = fmt.Sprintf("%d/%d", strategy.NextSpawnHave, strategy.NextSpawnNeed)
		}
	} else {
		next = strings.TrimPrefix(next, "spawning ")
	}
	target := c.target
	if target == "" {
		target = strings.Join(strategy.RemoteRooms, ", ")
	}
	var desired int
	for _, n := range strategy.DesiredRoles {
		desired += n
	}
	count := fmt.Sprint(r.creeps)
	if desired > 0 {
		count = fmt.Sprintf("%d / %d", r.creeps, desired)
	}
	left := widgets.Column(c.energy(), c.text(fmt.Sprintf("⬡  Spawn    %d / %d HP", r.spawnHP, r.spawnMax)), widgets.Divider(th), basic.Row{Cross: layout.CrossStart, Spacing: 7, Children: []core.Widget{basic.Column{Cross: layout.CrossStart, Children: []core.Widget{c.text("Creeps"), c.text(count)}}, basic.Expanded{Child: dashboardRoles(th, strategy)}}})
	status := widgets.Column(c.status("▸  Next Spawn", dashboardValue(next), sty.Text.Primary), c.status("▤  Saving", dashboardValue(saving), sty.Text.Primary), c.status("△  Threat", threat, ink), c.status("◎  Targets", dashboardValue(target), sty.Text.Primary))
	if r.industrial() {
		status = widgets.Column(c.status("▸  Next Spawn", dashboardValue(next), sty.Text.Primary), c.status("▤  Saving", dashboardValue(saving), sty.Text.Primary), c.stockpiles())
	}
	return widgets.Column(basic.Row{Cross: layout.CrossCenter, Children: []core.Widget{basic.Expanded{Child: c.identity()}, rclBadge(r.level, th)}}, basic.Row{Cross: layout.CrossStart, Spacing: 10, Children: []core.Widget{basic.Expanded{Flex: 5, Child: left}, widgets.VDivider(th, 120), basic.Expanded{Flex: 2, Child: status}}})
}

func (c roomCardLayout) status(label, value string, ink geom.Color) core.Widget {
	return basic.Column{Cross: layout.CrossStart, Children: []core.Widget{basic.Text{Content: label, Style: widgets.MutedStyle(c.th).WithSize(10)}, basic.Text{Content: value, Style: c.th.Text.Caption.WithSize(11).WithColor(ink)}}}
}

func (s *coloniesPaneState) dashboardCard(th *theme.Theme, r dashboardRoom, kind string, expanded bool, index int) core.Widget {
	c := roomCardLayout{room: r, kind: kind, th: th, target: r.target}
	size, height := float32(40), float32(summaryCardHeight)
	cross := layout.CrossCenter
	var content core.Widget
	if expanded {
		size, height, cross = 80, 0, layout.CrossStart
		content = c.expanded(s.Widget().runner.RoomStrategy(r.owner, r.name, r.names))
	} else {
		content = c.compact()
	}
	var art core.Widget = basic.Image{Source: colonyImages()["colony-"+kind], Width: size, Height: size}
	if expanded {
		label := "Open " + r.name + " in World"
		art = overlay.Tooltip{Message: label, Child: interact.Pressable{Label: label, OnPress: func() { s.Widget().open(r.name) }, Child: art}}
	}
	// The height changes at once: the list scrolls to cards by their fixed heights.
	// The height changes at once: the list scrolls to cards by their fixed heights.
	return basic.SizedBox{Height: height, Child: widgets.PressableCard(th, r.name, expanded, geom.All(7), func() {
		s.SetState(func() { s.selectedColony = r.name; s.sectorFocus = "" })
		if !expanded {
			s.cardScroll.JumpTo(float64(index * (summaryCardHeight + 6)))
		}
	}, basic.Row{Cross: cross, Spacing: 8, Children: []core.Widget{art, basic.Expanded{Child: content}}})}
}
