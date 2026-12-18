package ui

import (
	"fmt"
	"maps"
	"slices"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	gicons "github.com/bankai-tensei/gowaku/icons"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/field"
	"github.com/bankai-tensei/gowaku/widgets/interact"

	"go-screeps/internal/engine"
	"go-screeps/internal/lua"
	"go-screeps/internal/screeps"
	"go-screeps/internal/ui/icons"
	"go-screeps/internal/ui/widgets"
)

// snapshotBodyHeight is the height of the dialog's list and detail, the detail's map and bots
// the tallest; a longer list or more bots scroll.
const snapshotBodyHeight = 500

// savedWorld is what the detail shows of a saved world beyond its header: its map and its bots
// in their home rooms, or why it could not be read.
type savedWorld struct {
	preview worldPreview
	bots    []matchBot
	err     error
}

// readSavedWorld reads saved world id for its map and bots: the whole file, so it runs off the
// UI goroutine.
func readSavedWorld(store lua.SnapshotStore, id string) savedWorld {
	sf, err := store.Load(id)
	if err != nil {
		return savedWorld{err: err}
	}
	return savedWorldOf(sf)
}

// worldReader reads saved worlds for their map and bots, each once, off the UI goroutine.
type worldReader struct {
	worlds  map[string]savedWorld
	reading map[string]bool
}

// read reads world id of store unless it is read or being read; change, run by post, takes the
// result.
func (r *worldReader) read(store lua.SnapshotStore, id string, post func(func()), change func(func())) {
	if _, ok := r.worlds[id]; ok || r.reading[id] {
		return
	}
	if r.worlds == nil {
		r.worlds, r.reading = map[string]savedWorld{}, map[string]bool{}
	}
	r.reading[id] = true
	go func() {
		w := readSavedWorld(store, id)
		post(func() {
			change(func() {
				r.worlds[id] = w
				delete(r.reading, id)
			})
		})
	}()
}

func savedWorldOf(sf *lua.SaveFile) savedWorld {
	w := engine.NewWorld()
	if err := w.ImportState(sf.World); err != nil {
		return savedWorld{err: err}
	}
	out := savedWorld{preview: previewOf(w)}
	for _, b := range sf.Bots {
		out.bots = append(out.bots, matchBot{name: b.Name, script: b.Embedded, dir: b.Dir, room: homeRoom(w, w.UserByName[b.Name])})
	}
	if sf.Bots == nil { // a save from before bots could change names none: its players with a room, then
		for _, id := range slices.Sorted(maps.Keys(w.Users)) {
			if room := homeRoom(w, id); room != "" && id != engine.InvaderUserID && id != engine.KeeperUserID {
				out.bots = append(out.bots, matchBot{name: w.Users[id], room: room})
			}
		}
	}
	return out
}

// homeRoom is the room of user's highest controller, as the Bots rail names it; the first by
// name among equals.
func homeRoom(w *engine.World, user string) string {
	best, level := "", -1
	for _, name := range slices.Sorted(maps.Keys(w.Rooms)) {
		if c := w.Rooms[name].FindController(); c != nil && user != "" && c.User == user && c.Level > level {
			best, level = name, c.Level
		}
	}
	return best
}

func (d *snapshotDialogState) Build(ctx core.BuildContext) core.Widget {
	if d.newWorld {
		return newWorldDialog{viewer: d.dialog.viewer, close: d.dialog.close}
	}
	th := basic.ThemeOf(ctx)
	icon, title := icons.Glyph("load"), "Open World"
	var top []core.Widget
	detail := d.openDetail(th)
	if d.dialog.mode == modeSaveAs {
		icon, title = icons.Glyph("save"), "Save World As"
		top = []core.Widget{widgets.Note(th, "SAVED WORLDS")}
		detail = d.saveAsDetail(th)
	}
	body := []core.Widget{widgets.DialogHeader(th, icon, title, d.dialog.close)}
	body = append(body, top...)
	body = append(body, basic.SizedBox{Height: snapshotBodyHeight, Child: basic.Row{Spacing: 20, Cross: layout.CrossStretch, Children: []core.Widget{
		basic.Expanded{Child: basic.Scroll{Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 8, Children: d.cards(th)}}},
		basic.SizedBox{Width: newWorldColumn, Child: detail},
	}}})
	body = append(body, d.notes(th)...)
	body = append(body, widgets.Divider(th), d.buttons(th))
	return widgets.WideDialog(th, title, newWorldWidth, basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 14, Children: body})
}

// cards are the saved worlds, newest first: each its name and tick, date and size. In Open
// World pressing one picks it; in Save As it puts its name in the field, to save over it.
func (d *snapshotDialogState) cards(th *theme.Theme) []core.Widget {
	if len(d.slots) == 0 {
		return []core.Widget{widgets.Muted(th, "No saved worlds yet. Save As… names this one.")}
	}
	sty := styleOf(th)
	var out []core.Widget
	for _, p := range d.slots {
		about := fmt.Sprintf("t%s · %s · %.0f KiB", groupDigits(float64(p.Tick)), p.Created.Local().Format("Jan 02 15:04"), float64(p.Size)/1024)
		if n := d.counts[p.ID]; n > 0 {
			about += " · " + checkpointCount(n)
		}
		var line core.Widget = widgets.Muted(th, about)
		if p.Problem != "" {
			line = basic.Text{Content: p.Problem, Style: th.Text.Caption.WithColor(sty.Status.Danger).WithMaxLines(1)}
		}
		press := func() { d.SetState(func() { d.pick(p.ID) }) }
		if d.dialog.mode == modeSaveAs {
			press = func() {
				d.SetState(func() { d.nameText, d.confirm = p.Name, "" })
				d.name.SelectAll()
				d.name.Insert(p.Name)
			}
		}
		selected := d.dialog.mode == modeOpen && p.ID == d.selected
		out = append(out, widgets.PressableCard(th, p.Name, selected, geom.Insets{Left: 12, Right: 12, Top: 10, Bottom: 10}, press,
			basic.Row{Spacing: 14, Cross: layout.CrossCenter, Children: []core.Widget{
				entityIconBadge(th, screeps.RoomObject{Type: "spawn"}, 44, 28),
				basic.Expanded{Child: basic.Column{Cross: layout.CrossStretch, Spacing: 3, Children: []core.Widget{
					basic.Text{Content: p.Name, Style: th.Text.Control.WithWeight(600).WithMaxLines(1)},
					line,
				}}},
			}}))
	}
	return out
}

// checkpointCount is n checkpoints in words.
func checkpointCount(n int) string {
	if n == 1 {
		return "1 checkpoint"
	}
	return fmt.Sprintf("%d checkpoints", n)
}

// openDetail is the saved world picked: its name, with Rename, its tick, date and size, what
// it holds, its map and its bots.
func (d *snapshotDialogState) openDetail(th *theme.Theme) core.Widget {
	p, ok := d.slot(d.selected)
	if !ok {
		return basic.Center{Child: widgets.Muted(th, "Pick a saved world to see it.")}
	}
	sty := styleOf(th)
	var name core.Widget = basic.Text{Content: p.Name, Style: th.Text.Title.WithMaxLines(1)}
	if d.renaming {
		name = d.nameField()
	}
	var rename func()
	if !d.renaming {
		rename = d.beginRename
	}
	rows := []core.Widget{
		basic.Row{Spacing: 8, Cross: layout.CrossCenter, Children: []core.Widget{
			basic.Expanded{Child: name},
			control.Button{Label: "Rename", Icon: gicons.Edit(), Size: control.ButtonSmall, OnPress: rename},
		}},
		widgets.Muted(th, fmt.Sprintf("Tick %s · %s · %.0f KiB", groupDigits(float64(p.Tick)), p.Created.Local().Format("Jan 02 15:04"), float64(p.Size)/1024)),
	}
	if p.Problem != "" {
		return basic.Column{Cross: layout.CrossStretch, Spacing: 6, Children: append(rows, basic.Text{Content: p.Problem, Style: th.Text.Body.WithColor(sty.Status.Danger)})}
	}
	rows = append(rows, widgets.Muted(th, holds(p.Rooms, p.Creeps, p.GCL)))
	w, read := d.read.worlds[p.ID]
	return worldDetail(th, rows, w, read)
}

// saveAsDetail is the world being saved: its name, its tick and what it holds, its map and its
// bots.
func (d *snapshotDialogState) saveAsDetail(th *theme.Theme) core.Widget {
	if d.draft == nil {
		return basic.Center{Child: widgets.Muted(th, "This world cannot be saved.")}
	}
	p := d.draft.Info
	rows := []core.Widget{
		d.nameField(),
		widgets.Muted(th, fmt.Sprintf("Tick %s · now", groupDigits(float64(p.Tick)))),
		widgets.Muted(th, holds(p.Rooms, p.Creeps, p.GCL)),
	}
	return worldDetail(th, rows, d.draftWorld, true)
}

func holds(rooms, creeps, gcl int) string {
	return fmt.Sprintf("%d rooms · %d creeps · GCL %d", rooms, creeps, gcl)
}

// nameField is the Save As or Rename field.
func (d *snapshotDialogState) nameField() core.Widget {
	submit := d.saveAs
	if d.renaming {
		submit = d.rename
	}
	return field.Input{
		Value: d.nameText, Label: "World name", HideLabel: true, Placeholder: "Name", Controller: &d.name,
		OnChange: func(s string) { d.SetState(func() { d.nameText, d.confirm, d.message = s, "", "" }) },
		OnSubmit: func(string) { submit() },
	}
}

// worldDetail is head over a saved world's map and bots; "Reading…" until it is read.
func worldDetail(th *theme.Theme, head []core.Widget, w savedWorld, read bool) core.Widget {
	sty := styleOf(th)
	rows := slices.Clone(head)
	switch {
	case !read:
		rows = append(rows, basic.Center{Child: worldMap(th, worldPreview{}, nil, "Reading…")})
	case w.err != nil:
		rows = append(rows, basic.Center{Child: worldMap(th, worldPreview{}, nil, "Cannot be read.")},
			basic.Text{Content: w.err.Error(), Style: th.Text.Caption.WithColor(sty.Status.Danger)})
	default:
		rows = append(rows, basic.Center{Child: worldMap(th, w.preview, w.bots, "No map in this save.")})
		if len(w.bots) > 0 {
			rows = append(rows, basic.Text{Content: "Bots", Style: th.Text.Control.WithWeight(600)})
		}
		for i, b := range w.bots {
			rows = append(rows, botRow(th, b, i == 0))
		}
	}
	return basic.Scroll{Child: basic.Column{Size: layout.MainMin, Cross: layout.CrossStretch, Spacing: 8, Children: rows}}
}

// botRow is a bot of a saved world: its pin's colour, its name, its home room and what it runs.
func botRow(th *theme.Theme, b matchBot, home bool) core.Widget {
	sty := styleOf(th)
	ink := sty.Map.RivalUnit
	if home {
		ink = sty.Map.HomeUnit
	}
	about := b.name
	for _, s := range []string{b.room, scriptLabel(b)} {
		if s != "" {
			about += " · " + s
		}
	}
	return basic.Container{
		Color: sty.Surface.Background, Radius: 6, Border: paint.Stroke{Width: 1, Color: sty.Surface.Border}, Padding: geom.Symmetric(10, 5),
		Child: basic.Row{Spacing: 10, Cross: layout.CrossCenter, Children: []core.Widget{
			basic.Container{Width: 10, Height: 10, Radius: 5, Color: ink},
			basic.Expanded{Child: basic.Text{Content: about, Style: th.Text.Body.WithMaxLines(1)}},
		}},
	}
}

// notes say what awaits a second press, or what went wrong, above the buttons.
func (d *snapshotDialogState) notes(th *theme.Theme) []core.Widget {
	sty := styleOf(th)
	var out []core.Widget
	if d.browsing {
		out = append(out, field.Input{Label: "Saved world file", Placeholder: "/path/to/world_state.json", Controller: &d.filePath, OnSubmit: d.openPath})
	}
	switch d.confirm {
	case "delete":
		p, _ := d.slot(d.selected)
		what := p.Name
		if n := d.counts[p.ID]; n == 1 {
			what += " and its checkpoint"
		} else if n > 1 {
			what += " and its " + checkpointCount(n)
		}
		out = append(out, basic.Text{Content: fmt.Sprintf("Delete %s? This can't be undone.", what), Style: th.Text.Body.WithColor(sty.Status.Danger)})
	case "overwrite":
		out = append(out, basic.Text{Content: fmt.Sprintf("%s already exists. Save replaces it.", d.nameText), Style: th.Text.Body.WithColor(sty.Status.Warning)})
	}
	if d.message != "" {
		out = append(out, basic.Text{Content: d.message, Style: th.Text.Caption.WithColor(sty.Status.Danger).WithMaxLines(2)})
	}
	return out
}

// buttons are the dialog's foot: Save As's Cancel and Save; Open World's Load file…, New
// world…, Delete and Open, or the answers to what awaits a second press.
func (d *snapshotDialogState) buttons(th *theme.Theme) core.Widget {
	cancel := func() { d.SetState(func() { d.confirm, d.renaming, d.browsing, d.message = "", false, false, "" }) }
	if d.dialog.mode == modeSaveAs {
		var save func()
		if d.draft != nil {
			save = d.saveAs
		}
		label := "Save"
		if d.confirm == "overwrite" {
			label = "Replace"
		}
		return widgets.DialogButtons(th, control.Button{Label: label, Icon: icons.Glyph("save"), OnPress: save}, control.Button{Label: "Cancel", OnPress: d.dialog.close})
	}
	switch {
	case d.renaming:
		return widgets.DialogButtons(th, control.Button{Label: "Rename", OnPress: d.rename}, control.Button{Label: "Cancel", OnPress: cancel})
	case d.browsing:
		return widgets.DialogButtons(th, control.Button{Label: "Open file", Icon: icons.Glyph("load"), OnPress: func() { d.openPath(d.filePath.Text()) }}, control.Button{Label: "Cancel", OnPress: cancel})
	case d.confirm == "delete":
		return confirmDelete(th, cancel, d.deleteSelected)
	}
	var open, del func()
	if p, ok := d.slot(d.selected); ok {
		del = d.deleteSelected
		if p.Problem == "" && d.read.worlds[p.ID].err == nil {
			open = d.open
		}
	}
	side := func(label string, icon *paint.Path, press func()) core.Widget {
		return basic.SizedBox{Width: 170, Child: widgets.WideButton(th, interact.Action{Label: label, OnInvoke: press}, icon, false)}
	}
	return basic.Row{Spacing: 12, Children: []core.Widget{
		side("Load file…", icons.Glyph("load"), d.browseFile),
		side("New world…", icons.Glyph("reset"), d.beginNewWorld),
		basic.Expanded{Child: basic.SizedBox{}},
		dangerButton(th, "Delete", false, del),
		basic.SizedBox{Width: 236, Child: widgets.WideButton(th, interact.Action{Label: "Open", OnInvoke: open}, icons.Glyph("load"), true)},
	}}
}

// confirmDelete is the foot of a dialog that asks before it deletes: Cancel, which takes the focus
// so a stray Enter or Space keeps what is at stake, and Delete.
func confirmDelete(th *theme.Theme, cancel, del func()) core.Widget {
	return basic.Row{Spacing: 12, Children: []core.Widget{
		basic.Expanded{Child: basic.SizedBox{}},
		widgets.FocusFirst{Child: basic.SizedBox{Width: 126, Child: widgets.WideButton(th, interact.Action{Label: "Cancel", OnInvoke: cancel}, nil, false)}},
		dangerButton(th, "Delete", true, del),
	}}
}

// dangerButton is a dialog's red button: tinted while pressing it only asks
// for confirmation, filled once pressing it acts.
func dangerButton(th *theme.Theme, label string, armed bool, press func()) core.Widget {
	sty := styleOf(th)
	border := sty.Danger.Border
	if press == nil {
		border = sty.Surface.Border
	}
	return basic.Container{Width: 126, Radius: th.Radius.Control, Border: paint.Stroke{Color: border, Width: 1}, Child: interact.Pressable{Label: label, OnPress: press, Build: func(s interact.PressState) core.Widget {
		ink, fill := sty.Danger.Text, sty.Danger.Surface
		if armed {
			ink, fill = sty.Surface.Background, sty.Status.Danger
		}
		if !s.Enabled {
			ink, fill = th.Color.Ink3, sty.Control.Track
		} else if s.Hovered || s.Pressed {
			fill = theme.Over(fill, ink, .12)
		}
		return interact.FocusRing{Visible: s.FocusVisible, Radius: th.Radius.Control, Child: widgets.Eased{Height: 30, Radius: th.Radius.Control, Color: fill, Child: basic.Center{Child: basic.Text{Content: label, Style: th.Text.Control.WithColor(ink)}}}.Widget()}
	}}}
}
