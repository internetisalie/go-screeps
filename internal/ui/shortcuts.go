package ui

import (
	"slices"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/input"
	"github.com/bankai-tensei/gowaku/widgets/interact"
)

// toolbarPages is the main toolbar's pages in order. Ctrl+1 to Ctrl+8 open them by position, so a
// new page takes the next number.
var toolbarPages = []viewerPage{worldPage, coloniesPage, financesPage, manufacturingPage, marketPage, profilerPage, logsPage, consolePage}

// pageShortcut is p's Ctrl+digit: its position in toolbarPages.
func pageShortcut(p viewerPage) interact.Shortcut {
	return interact.Shortcut{Key: input.Key1 + input.KeyCode(slices.Index(toolbarPages, p)), Modifiers: input.ModControl}
}

// speedShortcut is localSpeeds[i]'s Alt+digit.
func speedShortcut(i int) interact.Shortcut {
	return interact.Shortcut{Key: input.Key1 + input.KeyCode(i), Modifiers: input.ModAlt}
}

// viewerShortcuts binds the keys that work on every page of a local simulation: Ctrl+digit for the
// pages, Space to play or pause, Alt+digit for the speed, F5 to add a checkpoint and F9 to go back to the latest. A
// focused text field keeps Space (interact.Actions).
func (s *viewerState) viewerShortcuts(child core.Widget) core.Widget {
	runner := s.session.localRunner
	if runner == nil {
		return child
	}
	actions := make([]interact.Action, 0, len(toolbarPages)+len(localSpeeds)+3)
	for _, p := range toolbarPages {
		actions = append(actions, interact.Action{Label: pageInfo[p].name, Shortcut: pageShortcut(p), OnInvoke: func() { s.showPage(p) }})
	}
	for i, sp := range localSpeeds {
		actions = append(actions, interact.Action{Label: "Speed " + sp.label, Shortcut: speedShortcut(i), OnInvoke: func() { s.setSpeed(i) }})
	}
	actions = append(actions,
		interact.Action{Label: "Play or pause", Shortcut: interact.Shortcut{Key: input.KeySpace}, OnInvoke: func() {
			s.update(func() { runner.SetPaused(!runner.Paused()) })
		}},
		interact.Action{Label: "Add checkpoint", Shortcut: interact.Shortcut{Key: input.KeyF5}, OnInvoke: s.addCheckpoint},
		interact.Action{Label: "Go back to the latest checkpoint", Shortcut: interact.Shortcut{Key: input.KeyF9}, OnInvoke: s.goBackToLatest},
	)
	return interact.Actions{Child: child, Actions: actions}
}
