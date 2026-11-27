package ui

import (
	"fmt"
	"sort"
	"strings"

	"go-screeps/internal/lua"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/interact"
)

func (s *viewerState) buildBotBrainCard(bs lua.BotSummary, th *theme.Theme) core.Widget {
	sty := styleOf(th)
	rows := make([]core.Widget, 0, 6)

	roomLabel := bs.HomeRoom
	if roomLabel == "" {
		roomLabel = "—"
	}
	header := fmt.Sprintf("%s  •  %s (RCL %d)", bs.Username, roomLabel, bs.RCL)
	if bs.HomeRoom != "" && bs.HomeRoom != s.snap.Room {
		targetRoom := bs.HomeRoom
		rows = append(rows, basic.Row{
			Cross:   layout.CrossCenter,
			Spacing: theme.Space4,
			Children: []core.Widget{
				basic.Text{
					Content: header,
					Style:   th.Text.Caption.WithColor(th.Color.Ink),
				},
				control.Button{
					Label:   "Go",
					Size:    control.ButtonSmall,
					OnPress: func() { s.switchRoom(targetRoom) },
				},
			},
		})
	} else {
		rows = append(rows, basic.Text{
			Content: header,
			Style:   th.Text.Caption.WithColor(th.Color.Ink),
		})
	}

	// Energy + Next Spawn decision
	spawnLine := fmt.Sprintf("Energy: %d/%d", bs.EnergyAvail, bs.EnergyCap)
	if bs.NextSpawn != "" {
		spawnLine += "  •  " + bs.NextSpawn
	}
	rows = append(rows, basic.Text{
		Content: spawnLine,
		Style:   th.Text.Caption.WithColor(th.Color.Ink2),
	})

	// Roles: current / desired
	roleSet := make(map[string]struct{})
	for r := range bs.RoleCounts {
		roleSet[r] = struct{}{}
	}
	for r, want := range bs.DesiredRoles {
		if want > 0 {
			roleSet[r] = struct{}{}
		}
	}
	if len(roleSet) > 0 {
		roleNames := make([]string, 0, len(roleSet))
		for r := range roleSet {
			roleNames = append(roleNames, r)
		}
		sort.Strings(roleNames)
		var roleParts []string
		for _, r := range roleNames {
			cur := bs.RoleCounts[r]
			if want, ok := bs.DesiredRoles[r]; ok && want > 0 {
				roleParts = append(roleParts, fmt.Sprintf("%s %d/%d", r, cur, want))
			} else if cur > 0 {
				roleParts = append(roleParts, fmt.Sprintf("%s %d", r, cur))
			}
		}
		if len(roleParts) > 0 {
			rows = append(rows, basic.Text{
				Content: "Roles: " + strings.Join(roleParts, " • "),
				Style:   th.Text.Caption.WithColor(th.Color.Ink2),
			})
		}
	}

	if bs.PlanSummary != "" {
		rows = append(rows, basic.Text{
			Content: "Plan: " + bs.PlanSummary,
			Style:   th.Text.Caption.WithColor(th.Color.Ink2),
		})
	}

	if bs.RemoteRoom != "" {
		rows = append(rows, basic.Text{
			Content: "Remote Mining: " + bs.RemoteRoom,
			Style:   th.Text.Caption.WithColor(sty.Status.Info),
		})
	}

	if bs.ThreatLevel > 0 || bs.Hostiles > 0 {
		rows = append(rows, basic.Text{
			Content: fmt.Sprintf("Threat: Lvl %d (%d hostiles)", bs.ThreatLevel, bs.Hostiles),
			Style:   th.Text.Caption.WithColor(sty.Status.Danger),
		})
	}

	if bs.RaidTarget != "" || len(bs.ScoutedRooms) > 0 {
		var raidParts []string
		if bs.RaidTarget != "" {
			status := "planning"
			if bs.RaidActive {
				status = "ACTIVE"
			}
			raidParts = append(raidParts, fmt.Sprintf("Raid -> %s (%s)", bs.RaidTarget, status))
		}
		if len(bs.ScoutedRooms) > 0 {
			raidParts = append(raidParts, "Scouted: "+strings.Join(bs.ScoutedRooms, ", "))
		}
		rows = append(rows, basic.Text{
			Content: strings.Join(raidParts, " • "),
			Style:   th.Text.Caption.WithColor(sty.Status.Warning),
		})
	}

	return basic.Container{
		Color:   th.Color.Canvas,
		Padding: geom.All(theme.Space8),
		Radius:  th.Radius.Control,
		Border:  paint.Stroke{Width: 1, Color: th.Color.Hair},
		Child: basic.Column{
			Cross:    layout.CrossStretch,
			Spacing:  2,
			Children: rows,
		},
	}
}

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
	bs, isPrimary, active, th := c.summary, c.primary, c.active, c.th
	bd := sty.Surface.Border
	if active {
		bd = sty.Surface.Focus
	}

	totalCreeps := 0
	for _, n := range bs.RoleCounts {
		totalCreeps += n
	}

	statusCol := sty.Status.Success
	statusLine := "Economy stable"
	if bs.ThreatLevel > 0 || bs.Hostiles > 0 {
		statusCol = sty.Status.Danger
		statusLine = fmt.Sprintf("Threat L%d (%d hostiles)", bs.ThreatLevel, bs.Hostiles)
	} else if bs.RaidTarget != "" {
		statusCol = sty.Status.Warning
		statusLine = fmt.Sprintf("Raid → %s", bs.RaidTarget)
	} else if bs.NextSpawn != "" {
		statusLine = bs.NextSpawn
	}

	botIcon := basic.SizedBox{
		Width:  30,
		Height: 30,
		Child:  control.CustomPaint{Painter: botIconPainter{style: sty, primary: isPrimary}},
	}

	targetRoom := bs.HomeRoom
	card := basic.Container{
		Color:   sty.Surface.Card,
		Padding: geom.All(9),
		Radius:  7,
		Border:  paint.Stroke{Width: 1, Color: bd},
		Child: basic.Column{
			Size:    layout.MainMin,
			Cross:   layout.CrossStretch,
			Spacing: 5,
			Children: []core.Widget{
				basic.Row{
					Cross:   layout.CrossCenter,
					Spacing: 8,
					Children: []core.Widget{
						botIcon,
						basic.Expanded{
							Child: basic.Column{
								Size:    layout.MainMin,
								Cross:   layout.CrossStretch,
								Spacing: 2,
								Children: []core.Widget{
									basic.Row{
										Cross: layout.CrossCenter,
										Children: []core.Widget{
											basic.Expanded{
												Child: basic.Text{
													Content: bs.Username,
													Style:   th.Text.Body.WithWeight(600).WithColor(sty.Text.Primary),
												},
											},
											basic.Container{
												Color:   sty.Surface.RoomBadge,
												Padding: geom.Symmetric(6, 2),
												Radius:  4,
												Border:  paint.Stroke{Width: 1, Color: sty.Control.IdleBorder},
												Child: basic.Text{
													Content: fmt.Sprintf("RCL %d", bs.RCL),
													Style:   th.Text.Caption.WithSize(10).WithColor(sty.Status.Accent),
												},
											},
										},
									},
									basic.Text{
										Content: fmt.Sprintf("%s • %d creeps", bs.HomeRoom, totalCreeps),
										Style:   th.Text.Caption.WithSize(11).WithColor(sty.Text.Secondary),
									},
								},
							},
						},
					},
				},
				compact.gauge("Energy", fmt.Sprintf("%d / %d", bs.EnergyAvail, bs.EnergyCap), bs.EnergyAvail, bs.EnergyCap, sty.Gauge.Energy, th),
				basic.Text{
					Content: "● " + statusLine,
					Style:   th.Text.Caption.WithColor(statusCol),
				},
			},
		},
	}
	if targetRoom == "" || c.onRoom == nil {
		return card
	}
	return interact.GestureDetector{
		OnTap: func() { c.onRoom(targetRoom) },
		Child: card,
	}
}
