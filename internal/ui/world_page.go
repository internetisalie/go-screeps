package ui

import (
	"go-screeps/internal/lua"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/input"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/interact"
)

// worldModel is what the World page keeps while another page shows: zen
// mode, the collapsed sidebar sections, the rooms under the pointer, the
// entity picked on the selected tile, the open creep memory and the drag in
// progress. viewerState owns it.
type worldModel struct {
	zenMode          bool
	collapseEvents   bool
	collapseMinimap  bool
	hoverRoom        string      // the room under the pointer in the viewport
	hoverMinimapRoom string      // the room under the pointer on the minimap
	selectedStackIdx int         // the entity picked among those on the selected tile
	openMemoryID     string      // the creep whose memory is open in the selection card
	creepMemory      creepMemory // that creep's Memory, as last read

	dragging  bool
	orbiting  bool
	dragMoved bool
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
	reset func() // starts the local simulation afresh
	// openConsole shows a bot's Memory at path on the Console page.
	openConsole func(bot string, path lua.MemoryPath)
}

func (worldPane) CreateState() core.State { return &worldPaneState{} }

// worldPaneState embeds the model and the scene, so the page's methods read
// their fields as their own.
type worldPaneState struct {
	core.StateOf[worldPane]
	*worldModel
	*worldScene
}

// InitState and DidUpdateWidget also read the open creep's Memory again, if
// it is due: the viewer rebuilds the page as ticks arrive.
func (s *worldPaneState) InitState() {
	s.worldModel, s.worldScene = s.Widget().model, s.Widget().scene
	s.readCreepMemory(false)
}

func (s *worldPaneState) DidUpdateWidget(core.Widget) {
	s.worldModel, s.worldScene = s.Widget().model, s.Widget().scene
	s.readCreepMemory(false)
}

// Dispose forgets a read in flight: its result is dropped with the page, and
// the page that mounts next reads again.
func (s *worldPaneState) Dispose() { s.creepMemory.reading = false }

func (s *worldPaneState) Build(ctx core.BuildContext) core.Widget {
	return s.shortcuts(s.buildSB1(basic.ThemeOf(ctx)))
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
func (s *worldPaneState) stepTick() {
	runner := s.session.localRunner
	if runner == nil || !runner.Paused() {
		return
	}
	runner.StepTick()
	s.update(func() { s.applySnapshot(s.session.provider.Snapshot()) })
	s.signal.Notify()
}
