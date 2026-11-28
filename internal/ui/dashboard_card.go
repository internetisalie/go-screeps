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
	"github.com/bankai-tensei/gowaku/widgets/interact"
	"github.com/bankai-tensei/gowaku/widgets/overlay"

	"go-screeps/internal/lua"
)

const summaryCardHeight = 66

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
	return stacked.gauge("ϟ  Energy", fmt.Sprintf("%d / %d (%d%%)", r.energy, r.capacity, 100*r.energy/max(1, r.capacity)), r.energy, r.capacity, styleOf(c.th).Status.Success, c.th)
}

func (c roomCardLayout) summaryEnergy() core.Widget {
	r, sty := c.room, styleOf(c.th)
	ratio := geom.Clamp32(float32(r.energy)/float32(max(1, r.capacity)), 0, 1)
	return basic.Column{Cross: layout.CrossStart, Spacing: 2, Children: []core.Widget{
		c.text(fmt.Sprintf("ϟ Energy   %d / %d (%d%%)", r.energy, r.capacity, 100*r.energy/max(1, r.capacity))),
		basic.SizedBox{Width: 108, Height: 3, Child: control.CustomPaint{Painter: gaugeTrack{ratio, sty.Status.Success, sty.Gauge.Track}}},
	}}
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
	metrics := basic.Row{Cross: layout.CrossCenter, Spacing: 8, Children: []core.Widget{basic.Expanded{Child: c.summaryEnergy()}, c.text(fmt.Sprintf("Creeps  %d", c.room.creeps))}}
	return basic.Row{Cross: layout.CrossCenter, Spacing: 8, Children: []core.Widget{basic.Expanded{Flex: 3, Child: dashboardColumn(header, metrics)}, basic.Expanded{Child: dashboardColumn(basic.Text{Content: "△  " + threat, Style: th.Text.Caption.WithColor(ink)}, c.text("◎  "+dashboardValue(c.target)))}, c.text("⌄")}}
}

func (c roomCardLayout) expanded(strategy lua.BotSummary) core.Widget {
	th := c.th
	r := c.room
	sty := styleOf(th)
	threat, ink := c.threat(strategy.ThreatLevel)
	next, saving := strategy.NextSpawn, "none"
	if goal, ok := strings.CutPrefix(next, "saving for "); ok {
		next, saving, _ = strings.Cut(goal, " (")
		saving = strings.TrimSuffix(saving, ")")
	} else {
		next = strings.TrimPrefix(next, "spawning ")
	}
	target := c.target
	if target == "" {
		target = strategy.RemoteRoom
	}
	var desired int
	for _, n := range strategy.DesiredRoles {
		desired += n
	}
	count := fmt.Sprint(r.creeps)
	if desired > 0 {
		count = fmt.Sprintf("%d / %d", r.creeps, desired)
	}
	left := dashboardColumn(c.energy(), c.text(fmt.Sprintf("⬡  Spawn    %d / %d HP", r.spawnHP, r.spawnMax)), basic.Container{Height: 1, Color: sty.Surface.Border}, basic.Row{Cross: layout.CrossStart, Spacing: 7, Children: []core.Widget{basic.Column{Cross: layout.CrossStart, Children: []core.Widget{c.text("Creeps"), c.text(count)}}, basic.Expanded{Child: dashboardRoles(th, strategy)}}})
	status := dashboardColumn(c.status("▸  Next Spawn", dashboardValue(next), sty.Text.Primary), c.status("▤  Saving", dashboardValue(saving), sty.Text.Primary), c.status("△  Threat", threat, ink), c.status("◎  Targets", dashboardValue(target), sty.Text.Primary))
	return dashboardColumn(basic.Row{Cross: layout.CrossCenter, Children: []core.Widget{basic.Expanded{Child: c.identity()}, rclBadge(r.level, th)}}, basic.Row{Cross: layout.CrossStart, Spacing: 10, Children: []core.Widget{basic.Expanded{Flex: 5, Child: left}, basic.Container{Width: 1, Height: 120, Color: sty.Surface.Border}, basic.Expanded{Flex: 2, Child: status}}})
}

func (c roomCardLayout) status(label, value string, ink geom.Color) core.Widget {
	return basic.Column{Cross: layout.CrossStart, Children: []core.Widget{basic.Text{Content: label, Style: c.th.Text.Caption.WithSize(10).WithColor(styleOf(c.th).Text.Secondary)}, basic.Text{Content: value, Style: c.th.Text.Caption.WithSize(11).WithColor(ink)}}}
}

func (s *viewerState) dashboardCard(th *theme.Theme, r dashboardRoom, kind string, expanded bool, index int) core.Widget {
	sty := styleOf(th)
	c := roomCardLayout{room: r, kind: kind, th: th, target: r.target}
	size, height := float32(40), float32(summaryCardHeight)
	color := sty.Surface.Border
	cross := layout.CrossCenter
	var content core.Widget
	if expanded {
		size, height, color, cross = 80, 0, sty.Surface.Focus, layout.CrossStart
		content = c.expanded(s.session.localRunner.RoomStrategy(r.owner, r.name, r.names))
	} else {
		content = c.compact()
	}
	var art core.Widget = basic.Image{Source: colonyImages()["colony-"+kind], Width: size, Height: size}
	if expanded {
		label := "Open " + r.name + " in World"
		art = overlay.Tooltip{Message: label, Child: interact.Pressable{Label: label, OnPress: func() { s.openWorldRoom(r.name) }, Child: art}}
	}
	return interact.Pressable{Label: r.name, OnPress: func() {
		s.SetState(func() { s.selectedColony = r.name; s.sectorFocus = "" })
		if !expanded {
			s.cardScroll.JumpTo(float64(index * (summaryCardHeight + 6)))
		}
	}, Child: basic.Container{Height: height, Color: sty.Surface.Card, Padding: geom.All(7), Radius: 6, Border: paint.Stroke{Color: color, Width: 1}, Child: basic.Row{Cross: cross, Spacing: 8, Children: []core.Widget{art, basic.Expanded{Child: content}}}}}
}
