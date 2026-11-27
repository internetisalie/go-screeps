package ui

import (
	"fmt"

	"go-screeps/internal/screeps"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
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
	obj, th := d.obj, c.th
	staticRows := []core.Widget{entityHeader{obj: obj, users: c.users, trailing: c.trailing, th: th}.build()}
	if ctrl := d.controller; ctrl != nil {
		staticRows = append(staticRows, basic.Text{
			Content: fmt.Sprintf("Level: RCL %d", ctrl.level),
			Style:   th.Text.Caption.WithColor(th.Color.Ink2),
		})
	}
	if mt := d.mineralType; mt != nil {
		staticRows = append(staticRows, basic.Text{
			Content: "Type: " + *mt,
			Style:   th.Text.Caption.WithColor(th.Color.Ink2),
		})
	}

	dynRows := c.telemetryRows()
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

func bodyPartsGraph(parts []bodyPartDetail, ttl int, th *theme.Theme) core.Widget {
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

// telemetryRows composes the capabilities in their stable display order.
func (c entityCard) telemetryRows() []core.Widget {
	d, th := c.details, c.th
	mode := stacked
	if d.creep != nil {
		mode = compact
	}
	var rows []core.Widget
	if obj := d.obj; obj.HitsMax > 0 {
		rows = append(rows, mode.gauge("HP", fmt.Sprintf("%d / %d", obj.Hits, obj.HitsMax), obj.Hits, obj.HitsMax, geom.Hex(0x4ade80), th))
	}
	if d.controller != nil {
		rows = append(rows, controllerSection{ctrl: d.controller, users: c.users, th: th}.rows()...)
	}
	rows = append(rows, c.resourceRows()...)
	if sp := d.spawning; sp != nil {
		rows = append(rows, stacked.gauge("Spawning", fmt.Sprintf("%s (%d/%d)", sp.name, sp.done, sp.need), sp.done, max(1, sp.need), geom.Hex(0x38bdf8), th))
	}
	if cr := d.creep; cr != nil {
		rows = append(rows, compact.gauge("Fatigue", fmt.Sprint(cr.fatigue), cr.fatigue, 50, geom.Hex(0xffa726), th))
	}
	if d.store != nil {
		rows = append(rows, storeSection{store: d.store, mode: mode, th: th}.rows()...)
	}
	if d.creep != nil {
		rows = append(rows, creepActivitySection{creep: d.creep, action: d.action, memory: c.memory, th: th}.rows()...)
	}
	if d.decay != nil {
		rem := *d.decay
		rows = append(rows, stacked.gauge("Decay", fmt.Sprintf("%d ticks", rem), rem, 1000, geom.Hex(0x90a4ae), th))
	}
	return rows
}
func (c entityCard) resourceRows() []core.Widget {
	d, th := c.details, c.th
	var rows []core.Widget
	if cap := d.energyCapacity; cap > 0 {
		rows = append(rows, stacked.gauge("Energy", fmt.Sprintf("%d / %d", d.obj.Energy, cap), d.obj.Energy, cap, geom.Hex(0xffca28), th))
	}
	if d.regen != nil {
		rem := *d.regen
		rows = append(rows, stacked.gauge("Regen", fmt.Sprintf("%d ticks", rem), 300-min(300, rem), 300, geom.Hex(0xffa726), th))
	}
	if d.mineralAmount != nil {
		amt := *d.mineralAmount
		rows = append(rows, stacked.gauge("Amount", fmt.Sprint(amt), amt, 100000, geom.Hex(0x4dd0e1), th))
	}
	return rows
}
