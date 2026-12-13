package ui

import (
	"maps"
	"path/filepath"
	"strings"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/field"
	"github.com/bankai-tensei/gowaku/widgets/interact"

	"go-screeps/bots"
	"go-screeps/internal/engine"
	"go-screeps/internal/lua"
	"go-screeps/internal/ui/widgets"
)

// requiredModule is the module every composition the New World dialog makes runs: without it a
// bot harvests nothing.
const requiredModule = "economy"

// The New World Players matrix's column widths.
const (
	playersRoomWidth   = 64
	playersPickWidth   = 130
	playersModuleWidth = 68
)

// mixPick is the composition dropdown's value for a mix of modules.
const mixPick = "mix"

// composition is what a player of a new world runs: a stock composition ("starter", "raider"),
// or, with stock "", a mix of the modules set.
type composition struct {
	stock   string
	modules map[string]bool
}

// compositionOf is the composition a script set's name (bots.Composition) runs, and whether the
// name is one.
func compositionOf(spec string) (composition, bool) {
	fsys, name, err := bots.Composition(spec)
	if err != nil || fsys == nil {
		return composition{}, false
	}
	if mods, ok := bots.CompositionModules[name]; ok {
		return composition{stock: name, modules: setOf(mods)}, true
	}
	return composition{modules: setOf(strings.Split(name, "+"))}, true
}

func setOf(names []string) map[string]bool {
	out := map[string]bool{}
	for _, n := range names {
		out[n] = true
	}
	return out
}

// spec is the script set's name: the stock composition's, or the mix's modules in
// bots.ModuleOrder joined by '+'.
func (c composition) spec() string {
	if c.stock != "" {
		return c.stock
	}
	var on []string
	for _, m := range bots.ModuleOrder {
		if c.modules[m] {
			on = append(on, m)
		}
	}
	return strings.Join(on, "+")
}

// pickValue is the composition dropdown's value.
func (c composition) pickValue() string {
	if c.stock != "" {
		return c.stock
	}
	return mixPick
}

// withPick is c as the dropdown sets it: a stock composition with its own modules, or a mix of
// the modules c has.
func (c composition) withPick(v string) composition {
	if mods, ok := bots.CompositionModules[v]; ok {
		return composition{stock: v, modules: setOf(mods)}
	}
	return composition{modules: maps.Clone(c.modules)}
}

// withModule is c with module on or off, a mix.
func (c composition) withModule(module string, on bool) composition {
	mods := maps.Clone(c.modules)
	mods[module] = on
	return composition{modules: mods}
}

// scriptLabel names what b runs for people: "Starter", "Raider", "Mix: economy + defense", or
// its directory.
func scriptLabel(b matchBot) string {
	if b.dir != "" {
		return "Folder " + filepath.Base(b.dir)
	}
	c, ok := compositionOf(b.script)
	switch {
	case !ok:
		return b.script
	case c.stock != "":
		return lua.BotScript{Embedded: c.stock}.Label()
	}
	return "Mix: " + strings.ReplaceAll(c.spec(), "+", " + ")
}

// currentBots are the bots r runs, each in its home room (the one the Bots rail names), on its
// script.
func currentBots(r *lua.LocalRunner) []matchBot {
	if r == nil {
		return nil
	}
	home := map[string]string{}
	for _, s := range r.BotSummaries() {
		home[s.Username] = s.HomeRoom
	}
	var out []matchBot
	for _, vm := range r.Bots() {
		s := vm.Script()
		room := home[vm.Username]
		if rooms := botRooms(r, vm.UserID); room == "" && len(rooms) > 0 {
			room = rooms[0] // not summed up yet: no tick since it started
		}
		out = append(out, matchBot{name: vm.Username, room: room, script: s.Embedded, dir: s.Dir})
	}
	return out
}

// placeCurrent places the bots in their rooms, leaving out those whose room the new world has
// no controller in.
func placeCurrent(current []matchBot) func(*engine.World, string) []matchBot {
	return func(w *engine.World, _ string) []matchBot {
		var out []matchBot
		for _, b := range current {
			if r := w.GetRoom(b.room); r != nil && r.FindController() != nil {
				out = append(out, b)
			}
		}
		return out
	}
}

// playersPage is the second step: a row for each player, with what it runs and the modules that
// makes, one column each.
func (d *newWorldState) playersPage(th *theme.Theme) core.Widget {
	if d.reimport() {
		return widgets.Muted(th, "An imported world brings its own bots: those of "+d.imported()+".")
	}
	if len(d.match.bots) == 0 {
		return widgets.Muted(th, "This world has no players.")
	}
	sty := styleOf(th)
	head := th.Text.Caption.WithColor(sty.Text.Secondary)
	header := []core.Widget{
		basic.Expanded{Child: basic.Text{Content: "Player", Style: head}},
		basic.SizedBox{Width: playersRoomWidth, Child: basic.Text{Content: "Room", Style: head}},
		basic.SizedBox{Width: playersPickWidth, Child: basic.Text{Content: "Composition", Style: head}},
	}
	for _, m := range bots.ModuleOrder {
		header = append(header, basic.SizedBox{Width: playersModuleWidth, Child: basic.Center{Child: basic.Text{Content: m, Style: head.WithMaxLines(1)}}})
	}
	var players []core.Widget
	for i, b := range d.match.bots {
		players = append(players, d.playerRow(th, i, b))
	}
	return basic.Column{Cross: layout.CrossStretch, Spacing: 8, Children: []core.Widget{
		widgets.Muted(th, d.worldTitle()),
		basic.Row{Cross: layout.CrossCenter, Spacing: 8, Children: header},
		widgets.Divider(th),
		basic.Flexible{Child: basic.Scroll{Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 8, Children: players}}},
		widgets.Divider(th),
		widgets.Note(th, "Picking Starter or Raider fills in its modules; changing a module makes it a Mix, which runs its modules in the order of the columns with the starter's settings. Economy is required."),
	}}
}

// playerRow is player i's row: its name and room, then its composition's dropdown and modules,
// or the directory it runs.
func (d *newWorldState) playerRow(th *theme.Theme, i int, b matchBot) core.Widget {
	row := []core.Widget{
		basic.Expanded{Child: d.playerName(th, i, b.name)},
		basic.SizedBox{Width: playersRoomWidth, Child: roomChip(th, b.room)},
	}
	c, ok := d.picks[b.name]
	if !ok {
		row = append(row, basic.SizedBox{Width: playersPickWidth + float32(len(bots.ModuleOrder))*(playersModuleWidth+8), Child: widgets.Muted(th, scriptLabel(b))})
		return basic.Row{Cross: layout.CrossCenter, Spacing: 8, Children: row}
	}
	name := b.name
	row = append(row, basic.SizedBox{Width: playersPickWidth, Child: field.DropdownMenu[string]{
		Value: c.pickValue(), Label: "Composition of " + name, HideLabel: true,
		Options: []field.DropdownOption[string]{
			{Value: "starter", Label: "Starter"}, {Value: "raider", Label: "Raider"}, {Value: "merchant", Label: "Merchant"}, {Value: mixPick, Label: "Mix"},
		},
		OnChange: func(v string) { d.pick(name, c.withPick(v)) },
	}})
	for _, m := range bots.ModuleOrder {
		var change func(bool)
		if m != requiredModule {
			module := m
			change = func(on bool) { d.pick(name, c.withModule(module, on)) }
		}
		box := interact.Semantics{Label: m + " for " + name, Child: control.Checkbox{Value: c.modules[m], OnChange: change}}
		row = append(row, basic.SizedBox{Width: playersModuleWidth, Child: basic.Center{Child: box}})
	}
	return basic.Row{Cross: layout.CrossCenter, Spacing: 8, Children: row}
}

// playerName is player i's dot, in its colour on the map, and name.
func (d *newWorldState) playerName(th *theme.Theme, i int, name string) core.Widget {
	sty := styleOf(th)
	ink := sty.Map.RivalUnit
	if i == 0 {
		ink = sty.Map.HomeUnit
	}
	return basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 8, Children: []core.Widget{
		basic.Container{Width: 10, Height: 10, Radius: 5, Color: ink},
		basic.Text{Content: name, Style: th.Text.Control.WithMaxLines(1)},
	}}
}

// roomChip is a room's name in a chip.
func roomChip(th *theme.Theme, room string) core.Widget {
	sty := styleOf(th)
	return basic.Row{Size: layout.MainMin, Children: []core.Widget{basic.Container{
		Radius: 4, Border: paint.Stroke{Width: 1, Color: sty.Surface.Border},
		Padding: geom.Insets{Left: 6, Right: 6, Top: 2, Bottom: 2},
		Child:   basic.Text{Content: room, Style: th.Text.Caption.WithColor(sty.Status.Info).WithMaxLines(1)},
	}}}
}
