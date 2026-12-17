package ui

import (
	"fmt"

	"go-screeps/internal/engine"
	"go-screeps/internal/screeps"
	"go-screeps/internal/ui/widgets"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
)

// entityCard composes live readouts with optional controls supplied by its host.
type entityCard struct {
	core.StatelessBase
	details  entityDetails
	users    map[string]string
	trailing core.Widget
	th       *theme.Theme
}

func (c entityCard) Build(core.BuildContext) core.Widget {
	d := c.details
	obj, th := d.obj, c.th
	staticRows := []core.Widget{entityHeader{obj: obj, users: c.users, trailing: c.trailing, th: th}.build()}
	if ctrl := d.controller; ctrl != nil {
		staticRows = append(staticRows, basic.Text{
			Content: fmt.Sprintf("Level: RCL %d", ctrl.level),
			Style:   widgets.MutedStyle(th),
		})
	}
	if site := d.site; site != nil && site.structureType != "" {
		staticRows = append(staticRows, basic.Text{
			Content: "Building: " + site.structureType,
			Style:   widgets.MutedStyle(th),
		})
	}
	if mt := d.mineralType; mt != nil {
		staticRows = append(staticRows, basic.Text{
			Content: "Type: " + *mt,
			Style:   widgets.MutedStyle(th),
		})
	}

	dynRows := c.telemetryRows()
	children := append([]core.Widget{}, staticRows...)
	if len(dynRows) > 0 {
		children = append(children, widgets.Divider(th))
		children = append(children, dynRows...)
	}

	return widgets.Box(th, th.Color.Canvas, th.Color.Hair, basic.Column{
		Size:     layout.MainMin,
		Cross:    layout.CrossStretch,
		Spacing:  theme.Space4,
		Children: children,
	})
}

// Section boundaries get an extra 4 logical pixels beyond the normal row gap.
func inspectorSection(child core.Widget) core.Widget {
	return basic.Container{Padding: layout.Insets{Top: theme.Space4}, Child: child}
}

func bodyPartsGraph(parts []bodyPartDetail, ttl int, th *theme.Theme) core.Widget {
	palette := theme.ExtensionOr(th, defaultBodyPalette)
	metrics := theme.ExtensionOr(th, defaultBodyChipMetrics)
	var cells []core.Widget
	for _, p := range parts {
		colors := palette.colors(p.typ)
		col, fg := colors.fill, colors.ink
		letter := bodyPart(p.typ).letter
		if p.dead {
			col.A = 0.25
			fg.A = 0.4
		}
		letterStyle := th.Text.Caption.WithSize(9.5).WithWeight(700).WithColor(fg)
		letterStyle.LineHeight = 1.0
		cells = append(cells, basic.SizedBox{
			Width:  metrics.edge,
			Height: metrics.edge,
			Child: basic.Container{
				Color:   col,
				Radius:  metrics.radius,
				Padding: layout.Insets{Bottom: metrics.bottomInset},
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
			Child: widgets.Muted(th, fmt.Sprintf("Body (%d parts)", len(cells))),
		},
	}
	if ttl >= 0 {
		headerRow = append(headerRow, widgets.Muted(th, fmt.Sprintf("TTL %d", ttl)))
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
				Spacing:    metrics.gap,
				RunSpacing: metrics.gap,
				Children:   cells,
			},
		},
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

func intField(raw map[string]any, key string) (int, bool) {
	if raw == nil {
		return 0, false
	}
	v, ok := raw[key].(float64)
	return int(v), ok
}

// telemetryRows composes the capabilities in their stable display order.
// industryRows are a lab's, factory's, deposit's or power object's own sections.
func (c entityCard) industryRows() []core.Widget {
	d, th := c.details, c.th
	switch {
	case d.lab != nil:
		return labSection{lab: d.lab, th: th}.rows()
	case d.factory != nil:
		return factorySection{f: d.factory, th: th}.rows()
	case d.deposit != nil:
		return depositSection{d: d.deposit, users: c.users, th: th}.rows()
	case d.powerSpawn != nil:
		return powerSpawnSection{d: d.powerSpawn, th: th}.rows()
	case d.powerBank != nil:
		return powerBankSection{d: d.powerBank, users: c.users, th: th}.rows()
	case d.powerCreep != nil:
		return powerCreepSection{d: d.powerCreep, th: th}.rows()
	case d.observer != nil:
		return observerSection{room: *d.observer, th: th}.rows()
	}
	return nil
}

func (c entityCard) telemetryRows() []core.Widget {
	sty := styleOf(c.th)
	d, th := c.details, c.th
	mode := stacked
	if d.creep != nil {
		mode = compact
	}
	var rows []core.Widget
	if obj := d.obj; obj.HitsMax > 0 {
		rows = append(rows, mode.gauge("HP", fmt.Sprintf("%d / %d", obj.Hits, obj.HitsMax), obj.Hits, obj.HitsMax, sty.Gauge.Health, th))
	}
	if d.controller != nil {
		rows = append(rows, controllerSection{ctrl: d.controller, users: c.users, th: th}.rows()...)
	}
	rows = append(rows, c.resourceRows()...)
	if site := d.site; site != nil && site.total > 0 {
		rows = append(rows, stacked.gauge("Progress", fmt.Sprintf("%d / %d", site.progress, site.total), site.progress, site.total, sty.Gauge.Progress, th))
	}
	if cd := d.cooldown; cd != nil {
		rows = append(rows, stacked.gauge("Cooldown", cooldownText(cd.remaining), cd.remaining, cd.full, sty.Gauge.Cooldown, th))
	}
	rows = append(rows, c.industryRows()...)
	if sp := d.spawning; sp != nil {
		rows = append(rows, stacked.gauge("Spawning", fmt.Sprintf("%s (%d/%d)", sp.name, sp.done, sp.need), sp.done, max(1, sp.need), sty.Gauge.Spawn, th))
	}
	if cr := d.creep; cr != nil {
		rows = append(rows, compact.gauge("Fatigue", fmt.Sprint(cr.fatigue), cr.fatigue, 50, sty.Gauge.Fatigue, th))
	}
	if d.store != nil {
		rows = append(rows, storeSection{store: d.store, mode: mode, th: th}.rows()...)
	}
	if d.creep != nil {
		rows = append(rows, creepActivitySection{creep: d.creep, action: d.action, assignment: d.assignment, th: th}.rows()...)
	}
	if d.decay != nil {
		rem := *d.decay
		rows = append(rows, stacked.gauge("Decay", fmt.Sprintf("%d ticks", rem), rem, 1000, sty.Gauge.Decay, th))
	}
	return rows
}

func (c entityCard) resourceRows() []core.Widget {
	sty := styleOf(c.th)
	d, th := c.details, c.th
	var rows []core.Widget
	if cap := d.energyCapacity; cap > 0 {
		rows = append(rows, stacked.gauge("Energy", fmt.Sprintf("%d / %d", d.obj.Energy, cap), d.obj.Energy, cap, sty.Gauge.Energy, th))
	}
	if d.regen != nil {
		rem := *d.regen
		rows = append(rows, stacked.gauge("Regen", fmt.Sprintf("%d ticks", rem), 300-min(300, rem), 300, sty.Gauge.Regen, th))
	}
	if l := d.lab; l != nil {
		mineral := "None"
		if l.mineral != "" {
			mineral = fmt.Sprintf("%s %d", l.mineral, l.amount)
		}
		rows = append(rows,
			stacked.gauge("Mineral", fmt.Sprintf("%s / %d", mineral, engine.LabMineralCapacity), l.amount, engine.LabMineralCapacity, sty.Gauge.Mineral, th),
			stacked.gauge("Energy", fmt.Sprintf("%d / %d", l.energy, engine.LabEnergyCapacity), l.energy, engine.LabEnergyCapacity, sty.Gauge.Energy, th))
	}
	if d.mineralAmount != nil {
		amt := *d.mineralAmount
		rows = append(rows, stacked.gauge("Amount", fmt.Sprint(amt), amt, 100000, sty.Gauge.Mineral, th))
	}
	return rows
}
