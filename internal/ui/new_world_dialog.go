package ui

import (
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/field"

	"go-screeps/internal/engine"
	"go-screeps/internal/ui/icons"
	"go-screeps/internal/ui/widgets"
)

// newWorldWarning is what the New World dialog says starting loses.
const newWorldWarning = "The current world and its autosave are deleted. Save a snapshot first to keep it."

// newWorldMap is the side of the New World dialog's map of the 5×5 rooms.
const newWorldMap = 300

// newWorldDialog, which the Snapshots dialog turns into on New world…, starts
// a new local world: a preset, or the world the flags set up, from a seed,
// with a map of the world it will start.
type newWorldDialog struct {
	core.StatefulBase
	viewer *viewerState
	close  func()
}

func (d newWorldDialog) CreateState() core.State { return &newWorldState{dialog: d} }

type newWorldState struct {
	core.StateBase
	dialog   newWorldDialog
	choice   int // a matchPresets index, or len(matchPresets) for the launch's own world
	seedText string
	// match is the chosen world for the seed, which the map shows and Start
	// runs; its world is nil while the seed is not a number, or for an
	// imported launch.
	match builtMatch
}

func (d *newWorldState) InitState() {
	d.seedText = strconv.FormatInt(rand.Int64N(1e10), 10)
	d.rebuild()
}

// launchedOnly is whether "As launched" is chosen.
func (d *newWorldState) launchedOnly() bool { return d.choice == len(matchPresets) }

// imported is the file the launch imports its world from, or "" for a
// generated one.
func (d *newWorldState) imported() string {
	switch src := d.dialog.viewer.launched.source.(type) {
	case roomDatabase:
		return filepath.Base(string(src))
	case migratedDatabase:
		return filepath.Base(string(src))
	}
	return ""
}

// seedUsed is whether the choice's world comes from the seed.
func (d *newWorldState) seedUsed() bool { return !d.launchedOnly() || d.imported() == "" }

func (d *newWorldState) seed() (int64, bool) {
	n, err := strconv.ParseInt(strings.TrimSpace(d.seedText), 10, 64)
	return n, err == nil
}

// rebuild makes the chosen world for the seed.
func (d *newWorldState) rebuild() {
	d.match = builtMatch{}
	seed, ok := d.seed()
	if !ok || !d.seedUsed() {
		return
	}
	v := d.dialog.viewer
	p := matchPreset{} // the launch's own world: its rooms, its bots placed only on Start
	if !d.launchedOnly() {
		p = matchPresets[d.choice]
	} else {
		p.place = func(*engine.World, string) []matchBot { return nil }
	}
	d.match = buildMatch(p, launchRoomName(v.launchRoom), seed, v.launched.strongholds)
}

func (d *newWorldState) choose(i int) {
	d.SetState(func() { d.choice = i; d.rebuild() })
}

func (d *newWorldState) setSeed(text string) {
	d.SetState(func() { d.seedText = text; d.rebuild() })
}

// start closes the dialog and starts the chosen world.
func (d *newWorldState) start() {
	v := d.dialog.viewer
	d.dialog.close()
	if d.launchedOnly() {
		seed, _ := d.seed()
		v.startLaunched(seed)
		return
	}
	v.startMatch(d.match)
}

func (d *newWorldState) Build(ctx core.BuildContext) core.Widget {
	th := basic.ThemeOf(ctx)
	sty := styleOf(th)
	left := append(d.choices(th), widgets.Divider(th), d.seedRow(th))
	columns := basic.Row{Spacing: 20, Cross: layout.CrossStart, Children: []core.Widget{
		basic.Expanded{Child: basic.Column{Cross: layout.CrossStretch, Spacing: 8, Children: left}},
		basic.Column{Spacing: 8, Children: []core.Widget{d.preview(th), widgets.Muted(th, d.summary())}},
	}}
	var start func()
	if _, ok := d.seed(); ok || !d.seedUsed() {
		start = d.start
	}
	buttons := basic.Row{Spacing: 12, Cross: layout.CrossCenter, Children: []core.Widget{
		basic.Icon{Path: icons.Glyph("reset"), Size: 16, Color: sty.Status.Warning},
		basic.Expanded{Child: basic.Text{Content: newWorldWarning, Style: th.Text.Body.WithColor(sty.Status.Warning)}},
		basic.SizedBox{Width: 120, Child: focusFirst{Child: control.Button{Label: "Cancel", OnPress: d.dialog.close}}},
		basic.SizedBox{Width: 150, Child: control.Button{Label: "Start world", Style: control.ButtonPrimary, OnPress: start}},
	}}
	return widgets.WideDialog(th, "New World", 780, basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 14, Children: []core.Widget{
		widgets.DialogHeader(th, icons.Glyph("world"), "New World", d.dialog.close),
		columns, widgets.Divider(th), buttons,
	}})
}

// choices are the presets and the launch's own world, the chosen one lit.
func (d *newWorldState) choices(th *theme.Theme) []core.Widget {
	var out []core.Widget
	for i, p := range matchPresets {
		out = append(out, d.choiceRow(th, i, p.icon, p.title, p.blurb))
	}
	blurb := "The bots the app was started with, in a world from the seed."
	if file := d.imported(); file != "" {
		blurb = fmt.Sprintf("Import %s again, with its rooms and bots.", file)
	}
	return append(out, d.choiceRow(th, len(matchPresets), icons.Glyph("sector"), "As launched", blurb))
}

func (d *newWorldState) choiceRow(th *theme.Theme, i int, icon *paint.Path, title, blurb string) core.Widget {
	sty := styleOf(th)
	selected := d.choice == i
	ink := sty.Text.Secondary
	if selected {
		ink = sty.Status.Accent
	}
	return widgets.PressableCard(th, title, selected, geom.Insets{Left: 12, Right: 12, Top: 8, Bottom: 8}, func() { d.choose(i) },
		basic.Row{Spacing: 12, Cross: layout.CrossCenter, Children: []core.Widget{
			basic.Icon{Path: icon, Size: 22, Color: ink},
			basic.Expanded{Child: basic.Column{Cross: layout.CrossStretch, Spacing: 2, Children: []core.Widget{
				basic.Text{Content: title, Style: th.Text.Control.WithMaxLines(1)},
				widgets.Muted(th, blurb),
			}}},
		}})
}

func (d *newWorldState) seedRow(th *theme.Theme) core.Widget {
	used := d.seedUsed()
	var random func()
	if used {
		random = func() { d.setSeed(strconv.FormatInt(rand.Int64N(1e10), 10)) }
	}
	rows := []core.Widget{
		basic.Text{Content: "Seed", Style: th.Text.Control},
		basic.Row{Spacing: 8, Cross: layout.CrossCenter, Children: []core.Widget{
			basic.Expanded{Child: field.Input{Value: d.seedText, Label: "Seed", HideLabel: true, Disabled: !used, OnChange: d.setSeed}},
			basic.SizedBox{Width: 110, Child: control.Button{Label: "Random", OnPress: random}},
		}},
	}
	switch _, ok := d.seed(); {
	case !used:
		rows = append(rows, widgets.Note(th, "An imported world takes no seed."))
	case !ok:
		rows = append(rows, basic.Text{Content: "The seed is a whole number.", Style: th.Text.Caption.WithColor(styleOf(th).Status.Danger)})
	default:
		rows = append(rows, widgets.Note(th, "The same seed and choice start the same world."))
	}
	return basic.Column{Cross: layout.CrossStretch, Spacing: 6, Children: rows}
}

// preview is the map of the world Start runs, each bot named in its room.
func (d *newWorldState) preview(th *theme.Theme) core.Widget {
	sty := styleOf(th)
	m := d.match
	if m.world == nil {
		note := "No world for this seed."
		if file := d.imported(); file != "" && d.launchedOnly() {
			note = "The rooms and bots of " + file + "."
		}
		return basic.Container{
			Width: newWorldMap, Height: newWorldMap, Color: sty.Map.Background, Radius: 7,
			Border: paint.Stroke{Width: 1, Color: sty.Surface.Border}, Child: basic.Center{Child: widgets.Muted(th, note)},
		}
	}
	mm := sectorMinimap{width: newWorldMap, height: newWorldMap}
	mm.sector.world, mm.sector.center = m.world, m.home
	if len(m.bots) > 0 {
		mm.sector.primaryOwner = m.bots[0].name
	}
	children := []core.Widget{mm}
	cell := float32(newWorldMap) / 5
	hx, hy, _ := engine.ParseRoomCoords(m.home)
	for i, b := range m.bots {
		bx, by, ok := engine.ParseRoomCoords(b.room)
		if !ok {
			continue
		}
		ink := sty.Map.RivalUnit
		if i == 0 {
			ink = sty.Map.HomeUnit
		}
		children = append(children, basic.Positioned{Left: float32(bx-hx+2)*cell + 4, Top: float32(by-hy+2)*cell + cell - 22, Child: basic.Container{
			Color: sty.Surface.Background, Radius: 4, Border: paint.Stroke{Width: 1, Color: ink},
			Padding: geom.Insets{Left: 4, Right: 4, Top: 1, Bottom: 1},
			Child:   basic.Text{Content: b.name, Style: th.Text.Caption.WithColor(ink).WithMaxLines(1)},
		}})
	}
	return basic.SizedBox{Width: newWorldMap, Height: newWorldMap, Child: basic.Stack{Children: children}}
}

// summary says what the chosen world holds.
func (d *newWorldState) summary() string {
	m := d.match
	if m.world == nil {
		return ""
	}
	if d.launchedOnly() {
		return fmt.Sprintf("%d rooms · bots from the command line", len(m.world.Rooms))
	}
	onOff := func(on bool) string {
		if on {
			return "on"
		}
		return "off"
	}
	bots := fmt.Sprintf("%d bots", len(m.bots))
	if len(m.bots) == 1 {
		bots = "1 bot"
	}
	return fmt.Sprintf("%d rooms · %s · Invaders %s · Strongholds %s", len(m.world.Rooms), bots, onOff(m.world.Invaders), onOff(m.world.Strongholds))
}
