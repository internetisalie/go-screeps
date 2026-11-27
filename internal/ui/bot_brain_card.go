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
)

type botBrainCard struct {
	core.StatelessBase
	summary    lua.BotSummary
	activeRoom string
	onRoom     func(string)
	th         *theme.Theme
}

func (c botBrainCard) Build(core.BuildContext) core.Widget {
	bs, th := c.summary, c.th
	sty := styleOf(th)
	rows := make([]core.Widget, 0, 6)

	roomLabel := bs.HomeRoom
	if roomLabel == "" {
		roomLabel = "—"
	}
	header := fmt.Sprintf("%s  •  %s (RCL %d)", bs.Username, roomLabel, bs.RCL)
	if bs.HomeRoom != "" && bs.HomeRoom != c.activeRoom && c.onRoom != nil {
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
					OnPress: func() { c.onRoom(targetRoom) },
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
