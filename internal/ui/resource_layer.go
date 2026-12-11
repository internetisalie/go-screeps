package ui

import (
	"cmp"
	"slices"
	"time"

	"go-screeps/internal/engine"
	"go-screeps/internal/iso"
	"go-screeps/internal/lua"
	"go-screeps/internal/screeps"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	gicons "github.com/bankai-tensei/gowaku/icons"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/interact"
	"github.com/bankai-tensei/gowaku/widgets/overlay"
)

// mineralNames are the base minerals' names, for the Resources layer's picker.
var mineralNames = map[string]string{
	engine.ResourceHydrogen: "Hydrogen", engine.ResourceOxygen: "Oxygen", engine.ResourceUtrium: "Utrium",
	engine.ResourceLemergium: "Lemergium", engine.ResourceKeanium: "Keanium", engine.ResourceZynthium: "Zynthium",
	engine.ResourceCatalyst: "Catalyst", "G": "Ghodium",
}

// resource is the resource the Resources layer shows.
func (l *mapLayers) resource() string {
	if l.energyRes == "" {
		return engine.ResourceEnergy
	}
	return l.energyRes
}

// flowsOfResource are the flows of res.
func flowsOfResource(flows []lua.WindowFlow, res string) []lua.WindowFlow {
	var out []lua.WindowFlow
	for _, f := range flows {
		if f.ResourceType() == res {
			out = append(out, f)
		}
	}
	return out
}

// roomResources are the resources the picker offers: energy, then each the room's objects
// hold or the window moved, base minerals in the game's order before the rest by name.
func roomResources(objs []screeps.RoomObject, flows []lua.WindowFlow) []string {
	seen := map[string]bool{engine.ResourceEnergy: true}
	for _, o := range objs {
		for res, v := range o.Store {
			if n, ok := v.(float64); ok && n > 0 {
				seen[res] = true
			}
		}
		if rt, _ := o.Raw["resourceType"].(string); o.Type == "resource" && rt != "" {
			seen[rt] = true
		}
	}
	for _, f := range flows {
		seen[f.ResourceType()] = true
	}
	rank := func(res string) int {
		if res == engine.ResourceEnergy {
			return -1
		}
		if i := slices.Index(engine.BaseMinerals, res); i >= 0 {
			return i
		}
		return len(engine.BaseMinerals)
	}
	out := make([]string, 0, len(seen))
	for res := range seen {
		out = append(out, res)
	}
	slices.SortFunc(out, func(a, b string) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(len(a), len(b)), cmp.Compare(a, b))
	})
	return out
}

// resourceLabel is a resource's line in the picker: "Energy", "K · Keanium", or a compound's
// symbol.
func resourceLabel(res string) string {
	if res == engine.ResourceEnergy {
		return "Energy"
	}
	if name := mineralNames[res]; name != "" {
		return res + " · " + name
	}
	return res
}

// resourceStoreTypes are the stores the layer rings for a mineral or compound.
var resourceStoreTypes = map[string]bool{"storage": true, "terminal": true, "container": true, "lab": true, "factory": true}

// resourceFills ring each store holding res, filled by its share of what the store takes; a
// lab's by its LAB_MINERAL_CAPACITY.
func resourceFills(objs []screeps.RoomObject, res string) []iso.EnergyFill {
	var out []iso.EnergyFill
	for _, o := range objs {
		used, _ := intField(o.Store, res)
		if !resourceStoreTypes[o.Type] || used <= 0 {
			continue
		}
		capacity := storeCapacity(o, 0)
		if o.Type == "lab" {
			capacity = engine.LabMineralCapacity
		}
		out = append(out, iso.EnergyFill{X: o.X, Y: o.Y, Used: used, Cap: capacity})
	}
	return out
}

// resourcePicker is the Resources card's header field: the resource shown, in its colour, and
// a menu of the room's resources to show another.
func (s *worldPaneState) resourcePicker(th *theme.Theme) core.Widget {
	l := &s.layers
	current := l.resource()
	ink := iso.MineralColor(current)
	if current == engine.ResourceEnergy {
		ink = styleOf(th).Energy.Harvest
	}
	return basic.Builder{Content: func(ctx core.BuildContext) core.Widget {
		var items []overlay.MenuItem
		for _, res := range roomResources(s.snap.Objects, l.energyData.Flows) {
			items = append(items, overlay.MenuItem{Action: interact.Action{Label: resourceLabel(res), Checkable: true, Checked: res == current, OnInvoke: func() {
				s.update(func() {
					l.energyRes = res
					if res == engine.ResourceEnergy {
						l.energyRes = ""
					}
					s.refreshLayers(time.Now())
				})
				s.persist()
			}}})
		}
		sty := styleOf(th)
		field := basic.Container{
			Color: sty.Surface.RoomBadge, Radius: sty.Metrics.TagRadius, Padding: geom.Insets{Left: 6, Right: 5, Top: 1, Bottom: 1},
			Border: paint.Stroke{Width: 1, Color: sty.Surface.Border},
			Child: basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: theme.Space4, Children: []core.Widget{
				basic.Text{Content: resourceLabelShort(current), Style: th.Text.Caption.WithWeight(600).WithColor(ink)},
				basic.Icon{Path: gicons.ChevronDown(), Size: 12, Color: sty.Text.Secondary},
			}},
		}
		return overlay.Tooltip{Message: "Resource shown", Child: interact.Pressable{Label: "Resource: " + resourceLabel(current), OnPress: func() {
			overlay.ShowMenuBelow(ctx, ctx.RenderObject(), items, false)
		}, Child: field}}
	}}
}

// resourceLabelShort is a resource's tag in the picker field: its symbol, or "Energy".
func resourceLabelShort(res string) string {
	if res == engine.ResourceEnergy {
		return "Energy"
	}
	return res
}
