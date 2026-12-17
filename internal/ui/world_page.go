package ui

import (
	"go-screeps/internal/iso"
	"go-screeps/internal/lua"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/input"
	"github.com/bankai-tensei/gowaku/text"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/interact"
)

// worldModel is what the World page keeps while another page shows: zen
// mode, the collapsed sidebar sections, the rooms under the pointer, the
// entity picked on the selected tile and the drag in progress. viewerState owns it.
type worldModel struct {
	zenMode          bool
	collapseEvents   bool
	collapseMinimap  bool
	hoverRoom        string          // the room under the pointer in the viewport
	hoverMinimapRoom string          // the room under the pointer on the minimap
	selectedStackIdx int             // the entity picked among those on the selected tile
	roomText         string          // what is typed in the minimap header's room field
	creepMem         creepMemoryRead // the selected creep's Memory, for its role and task
	chainMem         chainRead       // the room owner's factory chain target, from its Memory
	eventFilter      string          // the Event Feed's kind filter; "" keeps all
	speech           text.Labels     // the layouts of what creeps say, for the painter
	hpLabels         text.Labels     // structures' hits figures and damage numbers, for the painter
	ruler            *[2][2]int      // the tiles a Shift+click measures between: the selected one, and the clicked one
	costCache        moveCostCache   // the room's step costs, for the ruler
	searchView       bool            // the selected creep's last path search is open in place of its card
	searchFull       bool            // the path search view tints every tile, not only those off terrain
	searchLayer      iso.TileTints   // the path search view's tints, for the painter
	searchLayerKey   string          // the search and choice searchLayer was worked out for

	dragging  bool
	orbiting  bool
	dragMoved bool
	downMods  input.Modifiers // the keys held when the button went down
	lastPos   geom.Offset
	downPos   geom.Offset
}

// worldPane is the World page: the playback and layer bars, the sidebar, the
// viewport with its cards, and the hint bar. It draws and steers the
// viewer's worldScene. A change the rest of the viewer shows, such as the
// camera, the room, playback or zen mode, goes through scene.update and
// redraws the viewer; one only the page shows, such as a collapsed section,
// redraws the page alone.
type worldPane struct {
	core.StatefulBase
	model *worldModel
	scene *worldScene
	// openConsole shows a bot's Memory at path on the Console page.
	openConsole func(bot string, path lua.MemoryPath)
	// bookmarks are the bookmarked rooms, sorted, shared with Colonies; saved stores them
	// with the world. Without them the page shows no bookmarks.
	bookmarks *[]string
	saved     func()
}

func (worldPane) CreateState() core.State { return &worldPaneState{} }

// worldPaneState embeds the model and the scene, so the page's methods read
// their fields as their own.
type worldPaneState struct {
	core.StateOf[worldPane]
	*worldModel
	*worldScene
}

func (s *worldPaneState) InitState() { s.worldModel, s.worldScene = s.Widget().model, s.Widget().scene }

func (s *worldPaneState) DidUpdateWidget(core.Widget) {
	s.worldModel, s.worldScene = s.Widget().model, s.Widget().scene
}

func (s *worldPaneState) Build(ctx core.BuildContext) core.Widget {
	th := basic.ThemeOf(ctx)
	s.speech.Shaper, _ = core.DependOn[*text.Shaper](ctx)
	s.speech.Style = th.Text.Caption.WithSize(10.5)
	s.painter.Speech = &s.speech
	s.hpLabels.Shaper, s.hpLabels.Style = s.speech.Shaper, th.Text.Caption.WithSize(10).WithWeight(700)
	s.painter.HPLabels = &s.hpLabels
	s.painter.ResourceColor = func(res string) geom.Color { return resourceInkOf(defaultViewerStyle, res) }
	return s.shortcuts(s.buildSB1(th))
}

// shortcuts wires the keys the page's tooltips name: H for zen mode, Space
// to play or pause, period to step a paused simulation, and Tab to cycle the
// entities on the selected tile. Tab is taken only while there is more than
// one to cycle, so that otherwise it moves the focus.
func (s *worldPaneState) shortcuts(child core.Widget) core.Widget {
	actions := []interact.Action{{Label: "Zen mode", Shortcut: interact.Shortcut{Key: input.KeyH}, OnInvoke: s.toggleZen}}
	if runner := s.session.localRunner; runner != nil {
		actions = append(actions,
			interact.Action{Label: "Play or pause", Shortcut: interact.Shortcut{Key: input.KeySpace}, OnInvoke: func() {
				s.update(func() { runner.SetPaused(!runner.Paused()) })
			}},
			interact.Action{Label: "Step", Shortcut: interact.Shortcut{Key: input.KeyPeriod}, OnInvoke: s.stepTick},
		)
	}
	if s.cam.SelectedX >= 0 && s.cam.SelectedY >= 0 {
		if n := len(selectionStack(s)); n > 1 {
			actions = append(actions, interact.Action{Label: "Next entity on tile", Shortcut: interact.Shortcut{Key: input.KeyTab}, OnInvoke: func() {
				s.SetState(func() { s.selectedStackIdx = (s.selectedStackIdx + 1) % n })
			}})
		}
	}
	return interact.Actions{Actions: actions, Child: child}
}

func (s *worldPaneState) toggleZen() { s.update(func() { s.zenMode = !s.zenMode }) }

// stepTick advances a paused local simulation by one tick.
func (s *worldScene) stepTick() {
	runner := s.session.localRunner
	if runner == nil || !runner.Paused() {
		return
	}
	runner.StepTick()
	s.update(func() { s.applySnapshot(s.session.provider.Snapshot()) })
	s.signal.Notify()
}
