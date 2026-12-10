package ui

import (
	"github.com/bankai-tensei/gowaku/widgets/interact"
	"github.com/bankai-tensei/gowaku/widgets/overlay"
)

// viewToggle is one of the World map's display settings: what it draws
// besides the room itself. They are set once and left, so they sit in the
// View menu on the World button's caret, and the layers strip keeps the
// layers that answer a question (Tower DPS, Reach, Traffic, Event Pings,
// Energy).
type viewToggle struct {
	label string
	on    bool
	flip  func()
}

// viewToggles are the display settings, in the View menu's order.
func (s *worldScene) viewToggles() []viewToggle {
	p := s.painter
	return []viewToggle{
		{"Visuals", p.ShowVisuals, func() { p.ShowVisuals = !p.ShowVisuals }},
		{"Blueprints", !p.HideBlueprints, func() { p.HideBlueprints = !p.HideBlueprints; s.refreshBlueprints(true) }},
		{"Speech", !p.HideSpeech, func() { p.HideSpeech = !p.HideSpeech }},
		{"Borders", !p.HideBorders, func() { p.HideBorders = !p.HideBorders }},
		{"Beams", !p.HideBeams, func() { p.HideBeams = !p.HideBeams }},
		{"HP Bars", !p.HideHPBars, func() { p.HideHPBars = !p.HideHPBars }},
		{"Grid", p.ShowGrid, func() { p.ShowGrid = !p.ShowGrid }},
	}
}

// viewMenu is the View menu: each display setting checked while it is on.
// Taking one flips it, and then runs after, which shows the World page when
// the menu was opened from another.
func (s *worldScene) viewMenu(after func()) []overlay.MenuItem {
	var items []overlay.MenuItem
	for _, t := range s.viewToggles() {
		items = append(items, overlay.MenuItem{Action: interact.Action{
			Label: t.label, Checkable: true, Checked: t.on,
			OnInvoke: func() {
				s.update(t.flip)
				s.signal.Notify()
				if after != nil {
					after()
				}
			},
		}})
	}
	return items
}
