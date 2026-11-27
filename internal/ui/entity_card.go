package ui

import (
	"fmt"
	"sort"
	"strings"

	"go-screeps/internal/screeps"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/overlay"
)

// entityCard composes live readouts with optional controls supplied by its host.
type entityCard struct {
	core.StatelessBase
	details          entityDetails
	users            map[string]string
	trailing, memory core.Widget
	th               *theme.Theme
}

func (c entityCard) Build(core.BuildContext) core.Widget {
	d := c.details
	obj, gameTime, users, trailing, th := d.obj, d.tick, c.users, c.trailing, c.th
	// 1. Static Identity & Specs
	headerIcon := entityIconBadge(obj, 26, 16)
	if headerIcon == nil {
		headerIcon = basic.Container{
			Color:   objectBadgeColor(obj.Type),
			Padding: geom.Symmetric(6, 2),
			Radius:  th.Radius.Control,
			Child: basic.Text{
				Content: strings.ToUpper(obj.Type),
				Style:   th.Text.Caption.WithColor(geom.Hex(0x0f1216)),
			},
		}
	}
	headerRowChildren := []core.Widget{
		headerIcon,
		basic.Expanded{
			Child: basic.Column{
				Size:    layout.MainMin,
				Cross:   layout.CrossStart,
				Spacing: 1,
				Children: []core.Widget{
					basic.Text{
						Content: func() string {
							if obj.Name != "" {
								return obj.Name
							}
							return obj.ID
						}(),
						Style: th.Text.Body.WithWeight(600).WithColor(th.Color.Ink),
					},
					basic.Text{
						Content: obj.Type,
						Style:   th.Text.Caption.WithSize(10).WithColor(th.Color.Ink2),
					},
				},
			},
		},
	}
	if obj.User != "" {
		owner := obj.User
		if u, ok := users[obj.User]; ok {
			owner = u
		}
		headerRowChildren = append(headerRowChildren, basic.Container{
			Color:   geom.Hex(0x111c2b),
			Padding: geom.Symmetric(7, 3),
			Radius:  5,
			Border:  paint.Stroke{Width: 1, Color: geom.Hex(0x2a3f5c)},
			Child: basic.Text{
				Content: owner,
				Style:   th.Text.Caption.WithSize(10.5).WithColor(geom.Hex(0xe2e8f0)),
			},
		})
	}
	if trailing != nil {
		headerRowChildren = append(headerRowChildren, trailing)
	}
	staticRows := []core.Widget{
		basic.Row{
			Cross:    layout.CrossCenter,
			Spacing:  6,
			Children: headerRowChildren,
		},
	}
	if obj.Type == "controller" {
		staticRows = append(staticRows, basic.Text{
			Content: fmt.Sprintf("Level: RCL %d", obj.Level),
			Style:   th.Text.Caption.WithColor(th.Color.Ink2),
		})
	}
	if obj.Type == "mineral" {
		if mt, ok := obj.Raw["mineralType"].(string); ok {
			staticRows = append(staticRows, basic.Text{
				Content: "Type: " + mt,
				Style:   th.Text.Caption.WithColor(th.Color.Ink2),
			})
		}
	}

	// 2. Dynamic Live Telemetry (uniform metric bars)
	var dynRows []core.Widget

	isCreep := d.creep
	if isCreep && obj.HitsMax > 0 {
		dynRows = append(dynRows, compact.gauge("HP", fmt.Sprintf("%d / %d", obj.Hits, obj.HitsMax), obj.Hits, obj.HitsMax, geom.Hex(0x4ade80), th))
	} else if obj.HitsMax > 0 {
		dynRows = append(dynRows, stacked.gauge("HP", fmt.Sprintf("%d / %d", obj.Hits, obj.HitsMax), obj.Hits, obj.HitsMax, geom.Hex(0x4ade80), th))
	}

	switch obj.Type {
	case "controller":
		if p, ok := intField(obj.Raw, "progress"); ok {
			if pt, ok2 := intField(obj.Raw, "progressTotal"); ok2 && pt > 0 {
				dynRows = append(dynRows, stacked.gauge("Progress", fmt.Sprintf("%d / %d", p, pt), p, pt, geom.Hex(0x26a69a), th))
			}
		}
		if dg, ok := intField(obj.Raw, "downgradeTime"); ok && gameTime > 0 {
			rem := max(0, dg-int(gameTime))
			dynRows = append(dynRows, stacked.gauge("Downgrade", fmt.Sprintf("%d ticks", rem), rem, 20000, geom.Hex(0x78909c), th))
		}
		if sm, ok := intField(obj.Raw, "safeMode"); ok && int64(sm) > gameTime {
			rem := sm - int(gameTime)
			dynRows = append(dynRows, stacked.gauge("Safe Mode", fmt.Sprintf("%d ticks", rem), rem, 20000, geom.Hex(0x66bb6a), th))
		} else if smAvail, ok := intField(obj.Raw, "safeModeAvailable"); ok {
			dynRows = append(dynRows, basic.Text{
				Content: fmt.Sprintf("Safe Mode Available: %d", smAvail),
				Style:   th.Text.Caption.WithColor(th.Color.Ink2),
			})
		}
		if resUser, ok := obj.Raw["reservationUser"].(string); ok && resUser != "" {
			if resEnd, ok2 := intField(obj.Raw, "reservationEndTime"); ok2 && int64(resEnd) > gameTime {
				resOwner := resUser
				if u, ok3 := users[resUser]; ok3 && u != "" {
					resOwner = u
				}
				rem := resEnd - int(gameTime)
				dynRows = append(dynRows, stacked.gauge(fmt.Sprintf("Reserved (%s)", resOwner), fmt.Sprintf("%d ticks", rem), rem, 5000, geom.Hex(0x26c6da), th))
			}
		}
		if ub, ok := intField(obj.Raw, "upgradeBlocked"); ok && int64(ub) > gameTime {
			dynRows = append(dynRows, basic.Text{
				Content: fmt.Sprintf("Upgrade Blocked: %d ticks", ub-int(gameTime)),
				Style:   th.Text.Caption.WithColor(geom.Hex(0xff5252)),
			})
		}
	case "source":
		cap, _ := intField(obj.Raw, "energyCapacity")
		if cap > 0 {
			dynRows = append(dynRows, stacked.gauge("Energy", fmt.Sprintf("%d / %d", obj.Energy, cap), obj.Energy, cap, geom.Hex(0xffca28), th))
		}
		if regenAt, ok := intField(obj.Raw, "nextRegenerationTime"); ok && gameTime > 0 {
			rem := max(0, regenAt-int(gameTime))
			dynRows = append(dynRows, stacked.gauge("Regen", fmt.Sprintf("%d ticks", rem), 300-min(300, rem), 300, geom.Hex(0xffa726), th))
		}
	case "mineral":
		if amt, ok := intField(obj.Raw, "mineralAmount"); ok {
			dynRows = append(dynRows, stacked.gauge("Amount", fmt.Sprintf("%d", amt), amt, 100000, geom.Hex(0x4dd0e1), th))
		}
	case "spawn":
		if len(obj.Spawning) > 0 {
			name, _ := obj.Spawning["name"].(string)
			need, _ := intField(obj.Spawning, "needTime")
			spawnAt, _ := intField(obj.Spawning, "spawnTime")
			rem := max(0, spawnAt-int(gameTime))
			done := max(0, need-rem)
			dynRows = append(dynRows, stacked.gauge("Spawning", fmt.Sprintf("%s (%d/%d)", name, done, need), done, max(1, need), geom.Hex(0x38bdf8), th))
		}
	case "creep", "powerCreep":
		fat := d.fatigue
		dynRows = append(dynRows, compact.gauge("Fatigue", fmt.Sprint(fat), fat, 50, geom.Hex(0xffa726), th))
	}

	if st := d.store; st != nil {
		used, cap, detail := st.used, st.capacity, st.contents
		value := fmt.Sprint(used)
		if cap > 0 {
			value = fmt.Sprintf("%d / %d", used, cap)
		}
		if isCreep {
			dynRows = append(dynRows, compact.gauge("Store", value, used, cap, geom.Hex(0xffe082), th))
		} else {
			dynRows = append(dynRows, stacked.gauge("Store", value, used, cap, geom.Hex(0xffe082), th))
		}
		dynRows = append(dynRows, overlay.Tooltip{Message: detail, Child: basic.Text{Content: detail, Style: th.Text.Caption.WithColor(colTextMuted).WithMaxLines(1)}})
	}
	if len(d.body) > 0 {
		dynRows = append(dynRows, inspectorSection(bodyPartsGraph(d.body, d.ttl, th)))
	}
	if isCreep {
		act := d.action
		if act == "" {
			act = "No action logged"
		}
		{
			actVal := strings.TrimPrefix(act, "Action: ")
			dynRows = append(dynRows, inspectorSection(basic.Row{
				Size:    layout.MainMin,
				Cross:   layout.CrossCenter,
				Spacing: 5,
				Children: []core.Widget{
					basic.SizedBox{
						Width:  14,
						Height: 14,
						Child:  control.CustomPaint{Painter: strokedEventIconPainter{path: sbIconTarget, color: colCyan}},
					},
					basic.Text{
						Content: "Action:",
						Style:   th.Text.Caption.WithColor(colTextMuted),
					},
					basic.Expanded{
						Child: basic.Text{
							Content: actVal,
							Style:   th.Text.Caption.WithColor(colCyan).WithMaxLines(1),
						},
					},
				},
			}))
		}
		if c.memory != nil {
			dynRows = append(dynRows, inspectorSection(c.memory))
		}
	}

	if decayAt, ok := intField(obj.Raw, "nextDecayTime"); ok && gameTime > 0 {
		rem := max(0, decayAt-int(gameTime))
		dynRows = append(dynRows, stacked.gauge("Decay", fmt.Sprintf("%d ticks", rem), rem, 1000, geom.Hex(0x90a4ae), th))
	}

	children := append([]core.Widget{}, staticRows...)
	if len(dynRows) > 0 {
		children = append(children, basic.Container{
			Color: th.Color.Hair,
			Child: basic.SizedBox{Height: 1},
		})
		children = append(children, dynRows...)
	}

	return basic.Container{
		Color:   th.Color.Canvas,
		Padding: geom.All(theme.Space8),
		Radius:  th.Radius.Control,
		Border:  paint.Stroke{Width: 1, Color: th.Color.Hair},
		Child: basic.Column{
			Size:     layout.MainMin,
			Cross:    layout.CrossStretch,
			Spacing:  theme.Space4,
			Children: children,
		},
	}
}

// Section boundaries get an extra 4 logical pixels beyond the normal row gap.
func inspectorSection(child core.Widget) core.Widget {
	return basic.Container{Padding: layout.Insets{Top: theme.Space4}, Child: child}
}

func bodyPartLetter(typ string) (string, geom.Color) {
	switch typ {
	case "tough":
		return "T", geom.Hex(0x111827)
	case "work":
		return "W", geom.Hex(0x111827)
	case "carry":
		return "C", geom.Hex(0xffffff)
	case "move":
		return "M", geom.Hex(0x111827)
	case "attack":
		return "A", geom.Hex(0xffffff)
	case "ranged_attack":
		return "R", geom.Hex(0xffffff)
	case "heal":
		return "H", geom.Hex(0x111827)
	case "claim":
		return "K", geom.Hex(0xffffff)
	default:
		return "?", geom.Hex(0xffffff)
	}
}

func bodyPartsGraph(body []any, ttl int, th *theme.Theme) core.Widget {
	type partInfo struct {
		typ  string
		dead bool
	}
	parts := make([]partInfo, 0, len(body))
	for _, item := range body {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		typ, _ := m["type"].(string)
		dead := false
		if hits, ok := intField(m, "hits"); ok && hits <= 0 {
			dead = true
		}
		parts = append(parts, partInfo{typ: typ, dead: dead})
	}
	sort.SliceStable(parts, func(i, j int) bool {
		return bodyPartOrder(parts[i].typ) < bodyPartOrder(parts[j].typ)
	})

	var cells []core.Widget
	for _, p := range parts {
		col := bodyPartColor(p.typ)
		letter, fg := bodyPartLetter(p.typ)
		if p.dead {
			col.A = 0.25
			fg.A = 0.4
		}
		letterStyle := th.Text.Caption.WithSize(9.5).WithWeight(700).WithColor(fg)
		letterStyle.LineHeight = 1.0
		cells = append(cells, basic.SizedBox{
			Width:  16,
			Height: 16,
			Child: basic.Container{
				Color:   col,
				Radius:  3,
				Padding: layout.Insets{Bottom: 1},
				Child: basic.Align{
					Alignment: layout.AlignCenter,
					Child: basic.Text{
						Content: letter,
						Style:   letterStyle,
					},
				},
			},
		})
	}

	headerRow := []core.Widget{
		basic.Expanded{
			Child: basic.Text{
				Content: fmt.Sprintf("Body (%d parts)", len(cells)),
				Style:   th.Text.Caption.WithColor(colTextMuted),
			},
		},
	}
	if ttl >= 0 {
		headerRow = append(headerRow, basic.Text{
			Content: fmt.Sprintf("TTL %d", ttl),
			Style:   th.Text.Caption.WithColor(colTextMuted),
		})
	}

	return basic.Column{
		Size:    layout.MainMin,
		Cross:   layout.CrossStretch,
		Spacing: 5,
		Children: []core.Widget{
			basic.Row{
				Cross:    layout.CrossCenter,
				Children: headerRow,
			},
			basic.Wrap{
				Spacing:    3,
				RunSpacing: 3,
				Children:   cells,
			},
		},
	}
}

func bodyPartOrder(typ string) int {
	switch typ {
	case "work":
		return 0
	case "carry":
		return 1
	case "move":
		return 2
	case "attack":
		return 3
	case "ranged_attack":
		return 4
	case "heal":
		return 5
	case "claim":
		return 6
	case "tough":
		return 7
	default:
		return 8
	}
}

func bodyPartColor(typ string) geom.Color {
	switch typ {
	case "work":
		return geom.Hex(0xffe56d)
	case "carry":
		return geom.Hex(0x90a4ae)
	case "move":
		return geom.Hex(0x4fc3f7)
	case "attack":
		return geom.Hex(0xef5350)
	case "ranged_attack":
		return geom.Hex(0x5c6bc0)
	case "heal":
		return geom.Hex(0x66bb6a)
	case "claim":
		return geom.Hex(0xab47bc)
	case "tough":
		return geom.Hex(0xeceff1)
	default:
		return geom.Hex(0xb0bec5)
	}
}

func storeCapacity(obj screeps.RoomObject, carryParts int) int {
	if obj.Raw != nil {
		if sc, ok := obj.Raw["storeCapacityResource"].(map[string]any); ok {
			if e, ok := sc["energy"].(float64); ok && e > 0 {
				return int(e)
			}
		}
		if sc, ok := intField(obj.Raw, "storeCapacity"); ok && sc > 0 {
			return sc
		}
	}
	if obj.Type == "creep" && carryParts > 0 {
		return carryParts * 50
	}
	return 0
}

func objectBadgeColor(typ string) geom.Color {
	switch typ {
	case "spawn":
		return geom.Hex(0x66bb6a)
	case "creep", "powerCreep":
		return geom.Hex(0x42a5f5)
	case "controller":
		return geom.Hex(0x80cbc4)
	case "source":
		return geom.Hex(0xffd54f)
	case "mineral":
		return geom.Hex(0x4dd0e1)
	case "tower":
		return geom.Hex(0xef5350)
	case "extension":
		return geom.Hex(0xffee58)
	case "storage", "terminal", "factory":
		return geom.Hex(0xab47bc)
	default:
		return geom.Hex(0xb0bec5)
	}
}

func intField(raw map[string]any, key string) (int, bool) {
	if raw == nil {
		return 0, false
	}
	v, ok := raw[key].(float64)
	return int(v), ok
}
