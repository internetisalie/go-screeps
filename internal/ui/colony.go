package ui

import (
	"fmt"

	"go-screeps/internal/lua"
	"go-screeps/internal/ui/icons"
	"go-screeps/internal/ui/widgets"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/overlay"
)

type botIconPainter struct {
	style   *viewerStyle
	primary bool
}

func (p botIconPainter) Paint(c *paint.Canvas, sz geom.Size) {
	sty := p.style
	if sz.W <= 0 || sz.H <= 0 {
		return
	}
	cx := sz.W / 2
	cy := sz.H / 2
	r := min(sz.W, sz.H) * 0.44

	// Subtle radial/rounded emblem backdrop.
	bgCol := sty.Emblem.RivalBg
	bdCol := sty.Emblem.RivalBorder
	topCol := sty.Emblem.RivalTop
	leftCol := sty.Emblem.RivalLeft
	rightCol := sty.Emblem.RivalRight
	accentCol := sty.Emblem.RivalAccent
	if p.primary {
		bgCol = sty.Emblem.HomeBg
		bdCol = sty.Emblem.HomeBorder
		topCol = sty.Emblem.HomeTop
		leftCol = sty.Emblem.HomeLeft
		rightCol = sty.Emblem.HomeRight
		accentCol = sty.Emblem.HomeAccent
	}

	c.DrawRRect(geom.RRectAll(geom.Rect{W: sz.W, H: sz.H}, 6), mmFill(bgCol))
	c.DrawRRect(geom.RRectAll(geom.Rect{X: 0.5, Y: 0.5, W: sz.W - 1, H: sz.H - 1}, 6), mmStroke(1, bdCol))

	// Isometric hex-cube geometry centered at (cx, cy).
	dx := r * 0.866
	dy := r * 0.5
	top := geom.Offset{X: cx, Y: cy - r}
	topL := geom.Offset{X: cx - dx, Y: cy - dy}
	topR := geom.Offset{X: cx + dx, Y: cy - dy}
	mid := geom.Offset{X: cx, Y: cy}
	botL := geom.Offset{X: cx - dx, Y: cy + dy}
	botR := geom.Offset{X: cx + dx, Y: cy + dy}
	bot := geom.Offset{X: cx, Y: cy + r}

	triQuad := func(a, b, d, e geom.Offset) *paint.Path {
		pt := &paint.Path{}
		pt.MoveTo(a.X, a.Y)
		pt.LineTo(b.X, b.Y)
		pt.LineTo(d.X, d.Y)
		pt.LineTo(e.X, e.Y)
		pt.Close()
		return pt
	}

	// Top, left, right faces of the isometric bot emblem.
	c.DrawPath(triQuad(top, topR, mid, topL), mmFill(topCol))
	c.DrawPath(triQuad(topL, mid, bot, botL), mmFill(leftCol))
	c.DrawPath(triQuad(mid, topR, botR, bot), mmFill(rightCol))

	// Crisp specular edge + glowing core/visor accent.
	if p.primary {
		// Glowing cyan hive node in center of top face.
		c.DrawRRect(geom.RRectAll(
			geom.Rect{X: cx - 2.5, Y: cy - dy*1.25 - 1.5, W: 5, H: 3}, 1.5,
		), mmFill(sty.Emblem.Highlight))
	} else {
		// Raider twin visor eyes on left/right faces.
		c.DrawRect(geom.Rect{X: cx - dx*0.58, Y: cy + dy*0.05, W: 3.2, H: 2.2}, mmFill(accentCol))
		c.DrawRect(geom.Rect{X: cx + dx*0.26, Y: cy + dy*0.05, W: 3.2, H: 2.2}, mmFill(accentCol))
	}
}

type colonyCard struct {
	core.StatelessBase
	summary         lua.BotSummary
	primary, active bool
	onRoom          func(string)
	th              *theme.Theme
}

func (c colonyCard) Build(core.BuildContext) core.Widget {
	sty := styleOf(c.th)
	bs, th := c.summary, c.th
	statusCol := sty.Status.Success
	statusLine := "Economy stable"
	progress := float32(-1)
	switch {
	case bs.ThreatLevel > 0 || bs.Hostiles > 0:
		statusCol = sty.Status.Danger
		statusLine = fmt.Sprintf("Threat L%d (%d hostiles)", bs.ThreatLevel, bs.Hostiles)
	case bs.RaidTarget != "":
		statusCol = sty.Status.Warning
		statusLine = fmt.Sprintf("Raid → %s", bs.RaidTarget)
	case bs.NextSpawn != "":
		statusLine = bs.NextSpawn
		if bs.NextSpawnNeed > 0 {
			progress = float32(bs.NextSpawnHave) / float32(bs.NextSpawnNeed)
		}
	}

	targetRoom := bs.HomeRoom
	var open func()
	if targetRoom != "" && c.onRoom != nil {
		open = func() { c.onRoom(targetRoom) }
	}
	return widgets.PressableCard(th, "Show "+bs.Username+" in "+targetRoom, c.active, geom.Symmetric(9, 7), open, basic.Column{
		Size:     layout.MainMin,
		Cross:    layout.CrossStretch,
		Spacing:  5,
		Children: append([]core.Widget{c.title(), c.stats(statusLine, statusCol, progress)}, c.powerCreeps()...),
	})
}

// powerCreeps are a line for each of the bot's power creeps.
func (c colonyCard) powerCreeps() []core.Widget {
	var rows []core.Widget
	for _, pc := range c.summary.PowerCreeps {
		rows = append(rows, powerCreepLine(c.th, pc))
	}
	return rows
}

// cardEnergyBarWidth is the card's energy pill, the battery icon inside it: a
// glance at how full the colony is, with the figures in its tooltip.
const cardEnergyBarWidth = 48

// cardCreepCountWidth fits a three-digit creep count, so the pills after it
// line up from card to card whatever the count.
const cardCreepCountWidth = 22

// title is the card's first line: emblem, name, home room and RCL.
func (c colonyCard) title() core.Widget {
	bs, sty, th := c.summary, styleOf(c.th), c.th
	emblem := basic.SizedBox{Width: 22, Height: 22, Child: control.CustomPaint{Painter: botIconPainter{style: sty, primary: c.primary}}}
	name := basic.Text{Content: bs.Username, Style: th.Text.Body.WithWeight(600).WithColor(sty.Text.Primary).WithMaxLines(1)}
	return basic.Row{Cross: layout.CrossCenter, Spacing: 6, Children: []core.Widget{
		emblem, basic.Expanded{Child: name}, widgets.RoomTag(th, bs.HomeRoom), rclBadge(bs.RCL, th),
	}}
}

// stats is the second line: the creep count, the energy bar, and what the bot
// is doing in the room left, cut short with the whole of it in a tooltip. A
// goal with progress (progress >= 0) sits on a pill filled that far.
func (c colonyCard) stats(status string, statusCol geom.Color, progress float32) core.Widget {
	bs, sty, th := c.summary, styleOf(c.th), c.th
	total := 0
	for _, count := range bs.RoleCounts {
		total += count
	}
	caption := widgets.MutedStyle(th)
	stat := func(icon *paint.Path, label string) core.Widget {
		return basic.Icon{Path: icon, Size: 12, Color: sty.Text.Secondary, Label: label}
	}
	creepIcon, _ := icons.Entity("creep")
	energyIcon, _ := icons.Event("economy")
	energy := fmt.Sprintf("%d / %d energy", bs.EnergyAvail, bs.EnergyCap)
	ratio := float32(0)
	if bs.EnergyCap > 0 {
		ratio = geom.Clamp32(float32(bs.EnergyAvail)/float32(bs.EnergyCap), 0, 1)
	}
	bar := basic.SizedBox{Width: cardEnergyBarWidth, Child: progressPill(ratio, sty.Gauge.Energy, iconPillFill, sty.Gauge.Track, basic.Icon{Path: energyIcon, Size: 12, Color: sty.Text.Primary, Label: energy})}
	var goal core.Widget = basic.Text{Content: status, Style: th.Text.Caption.WithColor(statusCol).WithMaxLines(1)}
	if progress >= 0 {
		goal = progressPill(progress, statusCol, textPillFill, sty.Gauge.Track, goal)
	}
	goal = overlay.Tooltip{Message: status, Child: goal}
	return basic.Row{Cross: layout.CrossCenter, Spacing: 4, Children: []core.Widget{
		stat(creepIcon, "creeps"),
		basic.SizedBox{Width: cardCreepCountWidth, Child: basic.Text{Content: fmt.Sprint(total), Style: caption}},
		basic.SizedBox{Width: 6},
		overlay.Tooltip{Message: energy, Child: bar},
		basic.SizedBox{Width: 6},
		basic.Expanded{Child: goal},
	}}
}

func rclBadge(level int, th *theme.Theme) core.Widget {
	sty := styleOf(th)
	return widgets.Tag(th, fmt.Sprintf("RCL %d", level), sty.Status.Accent, sty.Control.IdleBorder)
}
