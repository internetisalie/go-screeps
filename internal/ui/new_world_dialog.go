package ui

import (
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	gicons "github.com/bankai-tensei/gowaku/icons"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/field"

	"go-screeps/internal/presets"
	"go-screeps/internal/ui/icons"
	"go-screeps/internal/ui/widgets"
)

// newWorldWarning is what the New World dialog says starting loses.
const newWorldWarning = "The current world and its autosave are deleted. Save a snapshot first to keep it."

// newWorldMap is the side of the New World dialog's map of the whole world.
const newWorldMap = 280

// newWorldColumn is the width of the World step's column of world controls beside the presets.
const newWorldColumn = 300

// newWorldSizes are the world sizes the New World dialog offers, in sectors each way.
var newWorldSizes = []presets.WorldSize{{Across: 1, Down: 1}, {Across: 2, Down: 2}, {Across: 3, Down: 3}}

// roomTickCost is about how long World.Step takes a room each tick with no bots, for the dialog's
// note on a size's cost.
const roomTickCost = 1.2e-3 // ms

// newWorldWidth is the New World dialog's width, the Players step's matrix the widest page.
const newWorldWidth = 960

// newWorldBodyHeight is the height every step's page takes, the World step's the tallest, so the
// dialog keeps its size and its stepper stays put from step to step; a longer list of players
// scrolls.
const newWorldBodyHeight = 500

// newWorldStepperHeight is the stepper's row, which the Scenes tab gives to its body.
const newWorldStepperHeight = 24

// newWorldStep is a page of the New World dialog.
type newWorldStep int

const (
	stepWorld newWorldStep = iota
	stepPlayers
	stepStart
)

// newWorldSteps name the dialog's pages, in order.
var newWorldSteps = []string{"World", "Players", "Start"}

// newWorldDialog, which the Snapshots dialog turns into on New world…, starts
// a new local world in three steps: the world (a preset, or the bots playing
// now, from a seed, with a map), what each player runs, and a summary to start
// it from.
type newWorldDialog struct {
	core.StatefulBase
	viewer *viewerState
	close  func()
}

func (d newWorldDialog) CreateState() core.State { return &newWorldState{dialog: d} }

type newWorldState struct {
	core.StateBase
	dialog   newWorldDialog
	step     newWorldStep
	choice   int // a matchPresets index, or len(matchPresets) for the current bots
	seedText string
	// match is the chosen world for the seed, which the map shows and Start
	// runs; its world is nil while the seed is not a number, or for an
	// imported launch.
	match builtMatch
	// current are the bots playing when the dialog opened, in their home rooms.
	current []matchBot
	// picks are what each player of the match runs, by name; a bot on a
	// directory has none.
	picks map[string]composition
	// player is the player whose composition the Players step shows, the first when it names none
	// of the match's.
	player string
	// shape is the world's size and whether it has highway rooms, the launch's to begin with.
	shape presets.WorldShape
	// tab is tabPresets or tabScenes. On the Scenes tab, scene is the scene_* function picked,
	// built its worlds as each was first picked, sceneFilter what the list is filtered by, and
	// scenePaused whether the scene starts paused.
	tab         int
	scene       string
	built       map[string]builtScene
	building    map[string]bool // scenes whose worlds are being built
	sceneFilter string
	scenePaused bool
}

func (d *newWorldState) InitState() {
	d.seedText = strconv.FormatInt(rand.Int64N(1e10), 10)
	d.current = currentBots(d.dialog.viewer.session.localRunner)
	d.shape = d.dialog.viewer.launched.shape
	d.scenePaused = true
	d.rebuild()
}

// currentChosen is whether the current bots are chosen.
func (d *newWorldState) currentChosen() bool { return d.choice == len(matchPresets) }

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

// reimport is whether Start imports the launch's file again: its own rooms and bots.
func (d *newWorldState) reimport() bool { return d.currentChosen() && d.imported() != "" }

// seedUsed is whether the choice's world comes from the seed.
func (d *newWorldState) seedUsed() bool { return !d.reimport() }

func (d *newWorldState) seed() (int64, bool) {
	n, err := strconv.ParseInt(strings.TrimSpace(d.seedText), 10, 64)
	return n, err == nil
}

// rebuild makes the chosen world for the seed, and gives each new player the
// composition it starts with.
func (d *newWorldState) rebuild() {
	d.match = builtMatch{}
	seed, ok := d.seed()
	if !ok || !d.seedUsed() {
		return
	}
	v := d.dialog.viewer
	p := matchPreset{invaders: true, strongholds: true, place: placeCurrent(d.current)}
	if !d.currentChosen() {
		p = matchPresets[d.choice]
	}
	d.match = buildMatch(p, launchRoomName(v.launchRoom), seed, v.launched.strongholds, d.shape)
	if d.picks == nil {
		d.picks = map[string]composition{}
	}
	for _, b := range d.match.bots {
		if _, ok := d.picks[b.name]; ok || b.dir != "" {
			continue
		}
		if c, ok := compositionOf(b.script); ok {
			d.picks[b.name] = c
		}
	}
}

// choose picks preset i, its players on their own compositions.
func (d *newWorldState) choose(i int) {
	d.SetState(func() { d.choice, d.picks = i, nil; d.rebuild() })
}

// setSeed keeps each player's composition.
func (d *newWorldState) setSeed(text string) {
	d.SetState(func() { d.seedText = text; d.rebuild() })
}

func (d *newWorldState) goTo(step newWorldStep) { d.SetState(func() { d.step = step }) }

// pick sets what name runs.
func (d *newWorldState) pick(name string, c composition) {
	d.SetState(func() { d.picks[name] = c })
}

// chosenBots are the match's bots with the compositions picked for them.
func (d *newWorldState) chosenBots() []matchBot {
	out := slices.Clone(d.match.bots)
	for i, b := range out {
		if c, ok := d.picks[b.name]; ok && b.dir == "" {
			out[i].script = c.spec()
		}
	}
	return out
}

// start closes the dialog and starts the chosen world.
func (d *newWorldState) start() {
	v := d.dialog.viewer
	d.dialog.close()
	if d.reimport() {
		seed, _ := d.seed()
		v.startLaunched(seed)
		return
	}
	m := d.match
	m.bots = d.chosenBots()
	v.startMatch(m)
}

func (d *newWorldState) Build(ctx core.BuildContext) core.Widget {
	th := basic.ThemeOf(ctx)
	if d.tab == tabScenes {
		return widgets.WideDialog(th, "New World", newWorldWidth, basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 14, Children: []core.Widget{
			widgets.DialogHeader(th, icons.Glyph("world"), "New World", d.dialog.close),
			d.tabs(),
			basic.SizedBox{Height: newWorldBodyHeight + newWorldStepperHeight, Child: d.scenesBody(th)},
			widgets.Divider(th), d.scenesButtons(th),
		}})
	}
	var body core.Widget
	var buttons core.Widget
	switch d.step {
	case stepWorld:
		var next func()
		if _, ok := d.seed(); ok || !d.seedUsed() {
			next = func() { d.goTo(stepPlayers) }
		}
		body = d.worldPage(th)
		buttons = widgets.GuardedDialogButtons(th,
			control.Button{Label: "Next: Players", Icon: gicons.ChevronRight(), OnPress: next},
			control.Button{Label: "Cancel", OnPress: d.dialog.close})
	case stepPlayers:
		body = d.playersPage(th)
		buttons = widgets.DialogButtons(th,
			control.Button{Label: "Next: Start", Icon: gicons.ChevronRight(), OnPress: func() { d.goTo(stepStart) }},
			control.Button{Label: "Back", OnPress: func() { d.goTo(stepWorld) }})
	default:
		body = d.startPage(th)
		buttons = widgets.DialogButtons(th,
			control.Button{Label: "Start world", Icon: icons.Glyph("world"), OnPress: d.start},
			control.Button{Label: "Back", OnPress: func() { d.goTo(stepPlayers) }})
	}
	return widgets.WideDialog(th, "New World", newWorldWidth, basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 14, Children: []core.Widget{
		widgets.DialogHeader(th, icons.Glyph("world"), "New World", d.dialog.close),
		d.tabs(),
		basic.SizedBox{Height: newWorldStepperHeight, Child: d.stepper(th)},
		basic.SizedBox{Height: newWorldBodyHeight, Child: body},
		widgets.Divider(th), buttons,
	}})
}

// stepper shows the three steps: those done ticked, the one shown lit.
func (d *newWorldState) stepper(th *theme.Theme) core.Widget {
	sty := styleOf(th)
	var row []core.Widget
	for i, title := range newWorldSteps {
		step := newWorldStep(i)
		if i > 0 {
			row = append(row, basic.SizedBox{Width: 90, Child: widgets.Divider(th)})
		}
		fill, ink, border := sty.Surface.Background, sty.Text.Secondary, sty.Surface.Border
		var mark core.Widget = basic.Text{Content: strconv.Itoa(i + 1), Style: th.Text.Caption.WithColor(ink)}
		switch {
		case step == d.step:
			fill, ink, border = sty.Status.Accent, sty.Text.Primary, sty.Status.Accent
			mark = basic.Text{Content: strconv.Itoa(i + 1), Style: th.Text.Caption.WithColor(ink).WithWeight(600)}
		case step < d.step:
			ink, border = sty.Text.Primary, sty.Status.Success
			mark = basic.Icon{Path: gicons.Check(), Size: 14, Color: sty.Status.Success}
		}
		row = append(row, basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 8, Children: []core.Widget{
			basic.Container{Width: 24, Height: 24, Radius: 12, Color: fill, Border: paint.Stroke{Width: 1, Color: border}, Child: basic.Center{Child: mark}},
			basic.Text{Content: title, Style: th.Text.Control.WithColor(ink)},
		}})
	}
	return basic.Row{Main: layout.MainCenter, Cross: layout.CrossCenter, Spacing: 12, Children: row}
}

// worldPage is the first step: the presets and the seed beside the world's size, its map and
// whether it has highways.
func (d *newWorldState) worldPage(th *theme.Theme) core.Widget {
	left := append(d.choices(th), widgets.Divider(th), d.seedRow(th))
	right := []core.Widget{d.sizeRow(th), basic.Center{Child: d.preview(th)}, d.highwaysRow(th), widgets.Muted(th, d.summary())}
	return basic.Column{Cross: layout.CrossStretch, Spacing: 14, Children: []core.Widget{
		basic.Row{Spacing: 20, Cross: layout.CrossStart, Children: []core.Widget{
			basic.Expanded{Child: basic.Column{Cross: layout.CrossStretch, Spacing: 8, Children: left}},
			basic.SizedBox{Width: newWorldColumn, Child: basic.Column{Cross: layout.CrossStretch, Spacing: 8, Children: right}},
		}},
		newWorldWarningRow(th),
	}}
}

// sizeRow picks the world's size, with what it holds and costs. A size from -world-size that
// the dialog does not offer picks none of them.
func (d *newWorldState) sizeRow(th *theme.Theme) core.Widget {
	var labels []string
	selected := -1
	for i, s := range newWorldSizes {
		label := fmt.Sprintf("%d × %d", s.Across, s.Down)
		if i == 0 {
			label += " sector"
		}
		labels = append(labels, label)
		if s.String() == d.shape.Size.String() {
			selected = i
		}
	}
	var choose func(int)
	if d.seedUsed() {
		choose = func(i int) { d.setShape(presets.WorldShape{Size: newWorldSizes[i], NoHighways: d.shape.NoHighways}) }
	}
	rooms := d.shape.Size.Rooms()
	note := fmt.Sprintf("%d rooms · about %.1f ms a tick with no bots", rooms, float64(rooms)*roomTickCost)
	if !d.seedUsed() {
		note = "An imported world keeps its own rooms."
	}
	return basic.Column{Cross: layout.CrossStretch, Spacing: 6, Children: []core.Widget{
		basic.Text{Content: "World size", Style: th.Text.Control},
		control.SegmentedControl{Options: labels, Selected: selected, Label: "World size", OnChange: choose},
		widgets.Muted(th, note),
	}}
}

// highwaysRow turns highway rooms on or off.
func (d *newWorldState) highwaysRow(th *theme.Theme) core.Widget {
	var turn func(bool)
	if d.seedUsed() {
		turn = func(on bool) { d.setShape(presets.WorldShape{Size: d.shape.Size, NoHighways: !on}) }
	}
	return basic.Column{Cross: layout.CrossStretch, Spacing: 4, Children: []core.Widget{
		basic.Row{Cross: layout.CrossCenter, Spacing: 12, Children: []core.Widget{
			basic.Text{Content: "Highways", Style: th.Text.Control},
			control.Switch{Value: !d.shape.NoHighways, Label: "Highways", OnChange: turn},
		}},
		widgets.Muted(th, "Rooms on the 0 and 10 lines have no controller, sources or mineral."),
	}}
}

// setShape keeps each player's composition.
func (d *newWorldState) setShape(shape presets.WorldShape) {
	d.SetState(func() { d.shape = shape; d.rebuild() })
}

// startPage is the last step: what starts, with the map, and what starting loses.
func (d *newWorldState) startPage(th *theme.Theme) core.Widget {
	sty := styleOf(th)
	section := func(title string, back newWorldStep, rows ...core.Widget) core.Widget {
		head := basic.Row{Cross: layout.CrossCenter, Children: []core.Widget{
			basic.Expanded{Child: basic.Text{Content: title, Style: th.Text.Control.WithWeight(600)}},
			control.Button{Label: "Edit " + strings.ToLower(title), Size: control.ButtonSmall, OnPress: func() { d.goTo(back) }},
		}}
		return widgets.Card(th, false, geom.All(12), basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 8, Children: append([]core.Widget{head}, rows...)})
	}
	world := d.worldTitle()
	if s := d.summary(); s != "" {
		world += " · " + s
	}
	var players []core.Widget
	for i, b := range d.chosenBots() {
		players = append(players, basic.Row{Cross: layout.CrossCenter, Spacing: 10, Children: []core.Widget{
			basic.SizedBox{Width: 150, Child: d.playerName(th, i, b.name)},
			basic.SizedBox{Width: 64, Child: roomChip(th, b.room)},
			basic.SizedBox{Width: 300, Child: basic.Text{Content: scriptLabel(b), Style: th.Text.Body.WithColor(sty.Text.Secondary).WithMaxLines(1)}},
		}})
	}
	if d.reimport() {
		players = []core.Widget{widgets.Muted(th, "The bots of "+d.imported()+".")}
	}
	return basic.Row{Spacing: 20, Cross: layout.CrossStart, Children: []core.Widget{
		basic.Expanded{Child: basic.Scroll{Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 12, Children: []core.Widget{
			section("World", stepWorld, widgets.Muted(th, world)),
			section("Players", stepPlayers, players...),
		}}}},
		d.preview(th),
	}}
}

// newWorldWarningRow says, on the first step, before any choice is made, what starting loses.
func newWorldWarningRow(th *theme.Theme) core.Widget {
	sty := styleOf(th)
	return basic.Row{Spacing: 8, Cross: layout.CrossCenter, Children: []core.Widget{
		basic.Icon{Path: icons.Glyph("reset"), Size: 16, Color: sty.Status.Warning},
		basic.Expanded{Child: basic.Text{Content: newWorldWarning, Style: th.Text.Body.WithColor(sty.Status.Warning)}},
	}}
}

// worldTitle names the world chosen and its seed.
func (d *newWorldState) worldTitle() string {
	title := "Current bots"
	if !d.currentChosen() {
		title = matchPresets[d.choice].title
	}
	if d.reimport() {
		return "Import " + d.imported() + " again"
	}
	return fmt.Sprintf("%s · seed %s", title, strings.TrimSpace(d.seedText))
}

// choices are the presets and the launch's own world, the chosen one lit.
func (d *newWorldState) choices(th *theme.Theme) []core.Widget {
	var out []core.Widget
	for i, p := range matchPresets {
		out = append(out, d.choiceRow(th, i, p.icon, p.title, p.blurb))
	}
	title, blurb := "Current bots", "The bots playing now, on the same scripts, in a world from the seed."
	if file := d.imported(); file != "" {
		title, blurb = "Import again", fmt.Sprintf("Import %s again, with its rooms and bots.", file)
	}
	return append(out, d.choiceRow(th, len(matchPresets), icons.Glyph("sector"), title, blurb))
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

// preview is the map of the world Start runs: every room, each bot a pin in its room.
func (d *newWorldState) preview(th *theme.Theme) core.Widget {
	sty := styleOf(th)
	m := d.match
	if m.world == nil {
		note := "No world for this seed."
		if d.reimport() {
			note = "The rooms and bots of " + d.imported() + "."
		}
		return basic.Container{
			Width: newWorldMap, Height: newWorldMap, Color: sty.Map.Background, Radius: 7,
			Border: paint.Stroke{Width: 1, Color: sty.Surface.Border}, Child: basic.Center{Child: widgets.Muted(th, note)},
		}
	}
	painter := &worldPreviewPainter{preview: m.preview, style: sty}
	children := []core.Widget{basic.SizedBox{Width: newWorldMap, Height: newWorldMap, Child: control.CustomPaint{Painter: painter}}}
	cell, _, _ := m.preview.layout(newWorldMap)
	r := pinRadius(cell)
	var labels []pinLabel
	for i, b := range m.bots {
		at, ok := m.preview.pinPoint(b.room, newWorldMap)
		if !ok {
			continue
		}
		ink := sty.Map.RivalUnit
		if i == 0 {
			ink = sty.Map.HomeUnit
		}
		// The home bot's pin is drawn last, on top of a rival's next door.
		painter.pins = append([]previewPin{{room: b.room, color: ink}}, painter.pins...)
		labels = append(labels, pinLabel{name: b.name, ink: ink, at: at, right: at.X <= newWorldMap*0.6})
	}
	for _, l := range spreadPinLabels(labels, r) {
		label := basic.Container{
			Color: sty.Surface.Background, Radius: 4, Border: paint.Stroke{Width: 1, Color: l.ink},
			Padding: geom.Insets{Left: 4, Right: 4, Top: 1, Bottom: 1},
			Child:   basic.Text{Content: l.name, Style: th.Text.Caption.WithColor(l.ink).WithMaxLines(1)},
		}
		if l.right {
			children = append(children, basic.Positioned{Left: l.at.X + r + 3, Top: l.top, Child: label})
		} else {
			children = append(children, basic.Positioned{Right: newWorldMap - (l.at.X - r - 3), AnchorRight: true, Top: l.top, Child: label})
		}
	}
	return basic.SizedBox{Width: newWorldMap, Height: newWorldMap, Child: basic.Stack{Children: children}}
}

// summary says what the chosen world holds.
func (d *newWorldState) summary() string {
	m := d.match
	if m.world == nil {
		return ""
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
	out := fmt.Sprintf("%d rooms · %s · Invaders %s · Strongholds %s", len(m.world.Rooms), bots, onOff(m.world.Invaders), onOff(m.world.Strongholds))
	if d.currentChosen() {
		if left := len(d.current) - len(m.bots); left > 0 {
			out += fmt.Sprintf(" · %d outside these rooms", left)
		}
	}
	return out
}
