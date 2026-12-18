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
	"go-screeps/internal/ui/icons"
	"go-screeps/internal/ui/widgets"
)

// requiredModule is the module every composition the New World dialog makes runs: without it a
// bot harvests nothing.
const requiredModule = "economy"

// The New World Players step's widths: the list of players, a label before a control, the
// composition dropdown, a slot's choice, and a module's box and name.
const (
	playersListWidth   = 300
	playersLabelWidth  = 110
	playersPickWidth   = 220
	playersSlotWidth   = 300
	playersModuleWidth = 150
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

// withModule is c with module on or off, a mix. On brings in what module needs and takes out
// the other choices of its slot; off is refused while module is required or another needs it.
func (c composition) withModule(module string, on bool) composition {
	mods := maps.Clone(c.modules)
	if !on {
		if c.lockedBy(module) != "" {
			return c
		}
		delete(mods, module)
		return composition{modules: mods}
	}
	if s, ok := bots.SlotOf(module); ok {
		for _, o := range s.Modules {
			delete(mods, o)
		}
	}
	mods[module] = true
	return composition{modules: setOf(bots.WithNeeds(bots.Ordered(mods)))}
}

// withSlot is c running pick for slot s, or none of its modules for pick "", a mix.
func (c composition) withSlot(s bots.Slot, pick string) composition {
	if pick != "" {
		return c.withModule(pick, true)
	}
	for _, o := range s.Modules {
		if c.modules[o] {
			c = c.withModule(o, false)
		}
	}
	return c
}

// slotPick is the module c runs for slot s, or "".
func (c composition) slotPick(s bots.Slot) string {
	for _, o := range s.Modules {
		if c.modules[o] {
			return o
		}
	}
	return ""
}

// lockedBy is why module cannot be turned off in c: "required", "needed by remotes, raid", or ""
// when it can.
func (c composition) lockedBy(module string) string {
	if module == requiredModule {
		return "required"
	}
	if !c.modules[module] {
		return ""
	}
	if by := bots.NeededBy(bots.Ordered(c.modules), module); len(by) > 0 {
		return "needed by " + strings.Join(by, ", ")
	}
	return ""
}

// pickLabel names c's dropdown choice: "Starter", "Raider", "Merchant" or "Mix".
func (c composition) pickLabel() string {
	if c.stock != "" {
		return lua.BotScript{Embedded: c.stock}.Label()
	}
	return "Mix"
}

// summary is c in a few words for a player's card: "Starter · Assault", "Mix · no raiding".
func (c composition) summary() string {
	parts := []string{c.pickLabel()}
	for _, s := range bots.Slots() {
		if pick := c.slotPick(s); pick != "" {
			parts = append(parts, title(pick))
		} else {
			parts = append(parts, "no "+s.Fact)
		}
	}
	return strings.Join(parts, " · ")
}

// title is s with its first letter upper case.
func title(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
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

// playersPage is the second step: the players, each a card saying what it runs, and the one
// selected's composition, slots and modules beside them.
func (d *newWorldState) playersPage(th *theme.Theme) core.Widget {
	if d.reimport() {
		return widgets.Muted(th, "An imported world brings its own bots: those of "+d.imported()+".")
	}
	if len(d.match.bots) == 0 {
		return widgets.Muted(th, "This world has no players.")
	}
	var cards []core.Widget
	sel := 0
	for i, b := range d.match.bots {
		if b.name == d.player {
			sel = i
		}
	}
	for i, b := range d.match.bots {
		cards = append(cards, d.playerCard(th, i, b, i == sel))
	}
	return basic.Column{Cross: layout.CrossStretch, Spacing: 10, Children: []core.Widget{
		widgets.Muted(th, d.worldTitle()),
		basic.Expanded{Child: basic.Row{Cross: layout.CrossStretch, Spacing: 20, Children: []core.Widget{
			basic.SizedBox{Width: playersListWidth, Child: basic.Scroll{Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 8, Children: cards}}},
			basic.Container{Width: 1, Color: styleOf(th).Surface.Border},
			basic.Expanded{Child: d.playerDetail(th, sel, d.match.bots[sel])},
		}}},
		widgets.Divider(th),
		widgets.Note(th, "Picking a composition fills in its modules; changing one makes it a Mix, which runs its modules in the order listed with the starter's settings. Raid and Assault both raid, so a player runs one. Ticking a module ticks what it needs; a grey box is required or needed by another module."),
	}}
}

// playerCard is player i's card in the list: its name, room and what it runs; pressing it shows
// its composition beside the list.
func (d *newWorldState) playerCard(th *theme.Theme, i int, b matchBot, selected bool) core.Widget {
	summary := scriptLabel(b)
	if c, ok := d.picks[b.name]; ok {
		summary = c.summary()
	}
	name := b.name
	return widgets.PressableCard(th, "Player "+name, selected, geom.Insets{Left: 12, Right: 12, Top: 8, Bottom: 8},
		func() { d.SetState(func() { d.player = name }) },
		basic.Column{Cross: layout.CrossStretch, Spacing: 4, Children: []core.Widget{
			basic.Row{Cross: layout.CrossCenter, Spacing: 8, Children: []core.Widget{
				basic.Expanded{Child: d.playerName(th, i, name)},
				roomChip(th, b.room),
			}},
			widgets.Muted(th, summary),
		}})
}

// playerDetail is player i's composition: its dropdown, a choice for each slot, and its modules,
// each with why it is locked on if it is; or the directory it runs.
func (d *newWorldState) playerDetail(th *theme.Theme, i int, b matchBot) core.Widget {
	header := basic.Row{Cross: layout.CrossCenter, Spacing: 12, Children: []core.Widget{d.playerName(th, i, b.name), roomChip(th, b.room)}}
	c, ok := d.picks[b.name]
	if !ok {
		return basic.Column{Cross: layout.CrossStretch, Spacing: 12, Children: []core.Widget{header, widgets.Muted(th, "Runs "+scriptLabel(b)+": its own scripts, not modules picked here.")}}
	}
	name := b.name
	rows := []core.Widget{header, labelled(th, "Composition", basic.SizedBox{Width: playersPickWidth, Child: field.DropdownMenu[string]{
		Value: c.pickValue(), Label: "Composition of " + name, HideLabel: true,
		Options: []field.DropdownOption[string]{
			{Value: "starter", Label: "Starter"}, {Value: "raider", Label: "Raider"}, {Value: "merchant", Label: "Merchant"}, {Value: mixPick, Label: "Mix"},
		},
		OnChange: func(v string) { d.pick(name, c.withPick(v)) },
	}})}
	inSlot := map[string]bool{}
	for _, s := range bots.Slots() {
		opts, sel := []string{"None"}, 0
		for j, m := range s.Modules {
			inSlot[m] = true
			opts = append(opts, title(m))
			if c.modules[m] {
				sel = j + 1
			}
		}
		slot := s
		choose := func(j int) {
			pick := ""
			if j > 0 {
				pick = slot.Modules[j-1]
			}
			d.pick(name, c.withSlot(slot, pick))
		}
		rows = append(rows, labelled(th, title(s.Fact), basic.Row{Size: layout.MainMin, Children: []core.Widget{
			basic.SizedBox{Width: playersSlotWidth, Child: control.SegmentedControl{Options: opts, Selected: sel, Label: title(s.Fact) + " of " + name, OnChange: choose}},
		}}))
	}
	var mods []core.Widget
	for _, m := range bots.ModuleOrder {
		if !inSlot[m] {
			mods = append(mods, d.moduleRow(th, name, c, m))
		}
	}
	sty := styleOf(th)
	rows = append(rows,
		basic.Text{Content: "Modules", Style: th.Text.Control.WithColor(sty.Text.Secondary)},
		basic.Flexible{Child: basic.Scroll{Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 4, Children: mods}}})
	return basic.Column{Cross: layout.CrossStretch, Spacing: 12, Children: rows}
}

// moduleRow is module's box for player name, grey with a lock and the reason while it cannot be
// turned off.
func (d *newWorldState) moduleRow(th *theme.Theme, name string, c composition, m string) core.Widget {
	why := c.lockedBy(m)
	var change func(bool)
	if why == "" {
		change = func(on bool) { d.pick(name, c.withModule(m, on)) }
	}
	sty := styleOf(th)
	label := []core.Widget{
		interact.Semantics{Label: m + " for " + name, Child: control.Checkbox{Value: c.modules[m], OnChange: change}},
		basic.Text{Content: m, Style: th.Text.Control.WithMaxLines(1)},
	}
	if why != "" {
		label = append(label, basic.Icon{Path: icons.Glyph("lock"), Size: 13, Color: sty.Text.Secondary})
	}
	return basic.Row{Cross: layout.CrossCenter, Spacing: 12, Children: []core.Widget{
		basic.SizedBox{Width: playersModuleWidth, Child: basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 8, Children: label}},
		basic.Expanded{Child: basic.Text{Content: why, Style: widgets.MutedStyle(th).WithMaxLines(1)}},
	}}
}

// labelled is a control with its label before it.
func labelled(th *theme.Theme, label string, child core.Widget) core.Widget {
	return basic.Row{Cross: layout.CrossCenter, Spacing: 12, Children: []core.Widget{
		basic.SizedBox{Width: playersLabelWidth, Child: basic.Text{Content: label, Style: th.Text.Control}},
		basic.Expanded{Child: basic.Row{Size: layout.MainMin, Children: []core.Widget{child}}},
	}}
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
