package ui

import (
	"fmt"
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

	"go-screeps/internal/ui/icons"
	"go-screeps/internal/ui/widgets"
)

// newWorldTabs are the New World dialog's tabs: a preset world in three steps, or a scene.
var newWorldTabs = []string{"Preset worlds", "Scenes"}

const (
	tabPresets = iota
	tabScenes
)

// scenePreviewSize is the side of the Scenes tab's room picture.
const scenePreviewSize = 240

// sceneDetailWidth is the Scenes tab's right column.
const sceneDetailWidth = 430

// tabs switches between the preset worlds and the scenes.
func (d *newWorldState) tabs() core.Widget {
	return control.SegmentedControl{Options: newWorldTabs, Selected: d.tab, Label: "New world from", OnChange: func(i int) {
		d.SetState(func() {
			d.tab = i
			if i == tabScenes && d.scene == "" {
				if list := d.scenes(); len(list) > 0 {
					d.pickScene(list[0])
				}
			}
		})
	}}
}

// scenes are the scenes the filter keeps.
func (d *newWorldState) scenes() []sceneEntry {
	var out []sceneEntry
	for _, e := range embeddedScenes() {
		if sceneMatches(e, d.sceneFilter) {
			out = append(out, e)
		}
	}
	return out
}

// chosenScene is the scene picked, if it is still one of the scenes.
func (d *newWorldState) chosenScene() (sceneEntry, bool) {
	for _, e := range embeddedScenes() {
		if e.Func == d.scene {
			return e, true
		}
	}
	return sceneEntry{}, false
}

// pickScene picks e, building its world the first time off the UI goroutine: developing a
// colony takes most of a second.
func (d *newWorldState) pickScene(e sceneEntry) {
	d.scene = e.Func
	if d.built == nil {
		d.built, d.building = map[string]builtScene{}, map[string]bool{}
	}
	if _, ok := d.built[e.Func]; ok || d.building[e.Func] {
		return
	}
	d.building[e.Func] = true
	post := d.Poster()
	go func() {
		b := buildScene(e)
		post(func() {
			d.SetState(func() {
				d.built[e.Func] = b
				delete(d.building, e.Func)
			})
		})
	}()
}

// scenesBody is the Scenes tab: the scenes by topic under a filter, beside the picked one's
// description, its room and how it starts.
func (d *newWorldState) scenesBody(th *theme.Theme) core.Widget {
	filter := basic.Row{Spacing: 8, Cross: layout.CrossCenter, Children: []core.Widget{
		basic.Icon{Path: gicons.Search(), Size: 18, Color: styleOf(th).Text.Secondary},
		basic.Expanded{Child: field.Input{
			Value: d.sceneFilter, Label: "Filter scenes", HideLabel: true, Placeholder: "Filter scenes",
			OnChange: func(s string) { d.SetState(func() { d.sceneFilter = s }) },
		}},
	}}
	left := basic.Column{Cross: layout.CrossStretch, Spacing: 8, Children: []core.Widget{
		filter,
		basic.Flexible{Child: basic.Scroll{Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 6, Children: d.sceneRows(th)}}},
	}}
	return basic.Column{Cross: layout.CrossStretch, Spacing: 14, Children: []core.Widget{
		basic.Expanded{Child: basic.Row{Spacing: 20, Cross: layout.CrossStretch, Children: []core.Widget{
			basic.Expanded{Child: left},
			basic.SizedBox{Width: sceneDetailWidth, Child: d.sceneDetail(th)},
		}}},
		newWorldWarningRow(th),
	}}
}

// sceneRows are the scenes the filter keeps, under their topics.
func (d *newWorldState) sceneRows(th *theme.Theme) []core.Widget {
	list := d.scenes()
	if len(list) == 0 {
		return []core.Widget{widgets.Muted(th, "No scene matches the filter.")}
	}
	var rows []core.Widget
	topic := ""
	for _, e := range list {
		if e.Topic != topic {
			topic = e.Topic
			rows = append(rows, basic.Padding{Insets: geom.Insets{Top: 6, Left: 2}, Child: widgets.Note(th, strings.ToUpper(topic))})
		}
		rows = append(rows, d.sceneRow(th, e))
	}
	return rows
}

func (d *newWorldState) sceneRow(th *theme.Theme, e sceneEntry) core.Widget {
	sty := styleOf(th)
	selected := d.scene == e.Func
	ink := sty.Text.Secondary
	if selected {
		ink = sty.Status.Accent
	}
	return widgets.PressableCard(th, e.Title, selected, geom.Insets{Left: 12, Right: 12, Top: 8, Bottom: 8},
		func() { d.SetState(func() { d.pickScene(e) }) },
		basic.Row{Spacing: 12, Cross: layout.CrossCenter, Children: []core.Widget{
			basic.Icon{Path: sceneIcon(e), Size: 22, Color: ink},
			basic.Expanded{Child: basic.Column{Cross: layout.CrossStretch, Spacing: 2, Children: []core.Widget{
				basic.Text{Content: e.Title, Style: th.Text.Control.WithMaxLines(1)},
				widgets.Muted(th, e.Blurb),
			}}},
		}})
}

// sceneDetail is the picked scene: its title and source, its description, the room the camera
// opens on, its rooms and bots, and whether it starts paused.
func (d *newWorldState) sceneDetail(th *theme.Theme) core.Widget {
	sty := styleOf(th)
	e, ok := d.chosenScene()
	if !ok {
		return basic.Center{Child: widgets.Muted(th, "Pick a scene.")}
	}
	b, ready := d.built[e.Func]
	rows := []core.Widget{
		basic.Text{Content: e.Title, Style: th.Text.Title},
		widgets.Note(th, sceneSource(e)),
		basic.Text{Content: e.About, Style: th.Text.Body.WithColor(sty.Text.Secondary)},
	}
	if b.err != nil {
		rows = append(rows, basic.Text{Content: b.err.Error(), Style: th.Text.Caption.WithColor(sty.Status.Danger)})
	}
	rows = append(rows, basic.Center{Child: d.scenePreview(th, b, ready)})
	var chips []core.Widget
	if ready {
		for _, c := range sceneSummary(b) {
			chips = append(chips, sceneChip(th, c))
		}
	}
	rows = append(rows, basic.Wrap{Spacing: 6, RunSpacing: 4, Children: chips})
	start := basic.Row{Spacing: 12, Cross: layout.CrossCenter, Children: []core.Widget{
		basic.Text{Content: "Start", Style: th.Text.Control},
		basic.Expanded{Child: control.SegmentedControl{
			Options: []string{"Paused", "Running"}, Selected: boolIndex(!d.scenePaused), Label: "Start the scene",
			OnChange: func(i int) { d.SetState(func() { d.scenePaused = i == 0 }) },
		}},
	}}
	// A long description scrolls; how the scene starts stays in view.
	return basic.Container{
		Padding: geom.All(14), Radius: 8, Color: sty.Surface.Card, Border: paint.Stroke{Width: 1, Color: sty.Surface.Border},
		Child: basic.Column{Cross: layout.CrossStretch, Spacing: 10, Children: []core.Widget{
			basic.Flexible{Child: basic.Scroll{Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 10, Children: rows}}},
			start,
		}},
	}
}

// scenePreview is the room the camera opens on, tile by tile, with a pin where and a badge
// naming it; "Building…" while the scene's world is built.
func (d *newWorldState) scenePreview(th *theme.Theme, b builtScene, ready bool) core.Widget {
	sty := styleOf(th)
	frame := func(child core.Widget) core.Widget {
		return basic.Container{
			Width: scenePreviewSize, Height: scenePreviewSize, Color: sty.Map.Background, Radius: 6,
			Border: paint.Stroke{Width: 1, Color: sty.Surface.Border}, Child: child,
		}
	}
	if !ready {
		return frame(basic.Center{Child: widgets.Muted(th, "Building…")})
	}
	owner := ""
	if len(b.bots) > 0 {
		owner = b.bots[0].User
	}
	label := "No room"
	if b.room != "" {
		label = fmt.Sprintf("Camera: %s (%d, %d)", b.room, b.x, b.y)
	}
	badge := basic.Container{
		Radius: 5, Padding: geom.Symmetric(7, 3), Color: sty.Surface.Card.WithAlpha(0.88),
		Border: paint.Stroke{Width: 1, Color: sty.Surface.Border},
		Child: basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 5, Children: []core.Widget{
			basic.Icon{Path: icons.Glyph("target"), Size: 13, Color: sty.Status.Danger},
			basic.Text{Content: label, Style: th.Text.Caption},
		}},
	}
	return frame(basic.Stack{Fit: layout.StackExpand, Children: []core.Widget{
		control.CustomPaint{Painter: &scenePreviewPainter{b: b, sty: sty, owner: owner}},
		basic.Positioned{Left: 8, Top: 8, Child: badge},
	}})
}

func sceneChip(th *theme.Theme, s string) core.Widget {
	sty := styleOf(th)
	return basic.Container{
		Radius: 5, Padding: geom.Symmetric(8, 3), Color: sty.Surface.Background,
		Border: paint.Stroke{Width: 1, Color: sty.Surface.Border},
		Child:  basic.Text{Content: s, Style: th.Text.Caption},
	}
}

func boolIndex(b bool) int {
	if b {
		return 1
	}
	return 0
}

// startScene closes the dialog and runs the picked scene.
func (d *newWorldState) startScene() {
	e, ok := d.chosenScene()
	if !ok {
		return
	}
	v := d.dialog.viewer
	d.dialog.close()
	v.startScene(e, d.scenePaused)
}

// scenesButtons are the Scenes tab's: Start scene, once a scene that builds is picked, and Cancel.
func (d *newWorldState) scenesButtons(th *theme.Theme) core.Widget {
	var start func()
	if e, ok := d.chosenScene(); ok && !d.building[e.Func] && d.built[e.Func].err == nil {
		start = d.startScene
	}
	return widgets.GuardedDialogButtons(th,
		control.Button{Label: "Start scene", Icon: icons.Glyph("play"), OnPress: start},
		control.Button{Label: "Cancel", OnPress: d.dialog.close})
}
