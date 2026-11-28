package ui

import (
	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/overlay"

	"go-screeps/internal/ui/icons"
)

type viewerPage uint8

const (
	worldPage viewerPage = iota
	coloniesPage
	profilerPage
	logsPage
	consolePage
)

// pageInfo names a page, its icon and its shortcut.
var pageInfo = map[viewerPage]struct {
	name, key string
	icon      *paint.Path
}{
	worldPage:    {"World", "F1", icons.Glyph("world")},
	coloniesPage: {"Colonies", "F2", icons.Glyph("colonies")},
	profilerPage: {"Profiler", "F3", icons.Glyph("profiler")},
	logsPage:     {"Logs", "F4", icons.Glyph("logs")},
	consolePage:  {"Console", "F6", icons.Glyph("console")},
}

// devPage reports the bot development pages, which share the Bots rail.
func (p viewerPage) devPage() bool { return p == profilerPage || p == logsPage || p == consolePage }

// mainToolbar is groups of icon-only buttons for what the viewer shows: the
// map views, the bot development pages, and the Snapshots dialog. Names and
// shortcuts are in tooltips. Command buttons elsewhere keep their labels
// (commandButton).
func (s *viewerState) mainToolbar(th *theme.Theme) core.Widget {
	local := s.session.localRunner != nil
	nav := func(p viewerPage) core.Widget {
		info := pageInfo[p]
		var press func()
		if local || p == worldPage {
			press = func() { s.showPage(p) }
		}
		return toolbarIcon(info.name, info.name+" ("+info.key+")", info.icon, s.page == p, press)
	}
	var snapshots func()
	if local {
		snapshots = s.openSnapshots
	}
	return toolGroups(th,
		[]core.Widget{nav(worldPage), nav(coloniesPage)},
		[]core.Widget{nav(profilerPage), nav(logsPage), nav(consolePage)},
		[]core.Widget{toolbarIcon("Snapshots", "Snapshots (F5 quicksave · F9 quickload)", icons.Glyph("memory"), false, snapshots)},
	)
}

// toolGroups lays out toolbar buttons in groups split by a thin rule. It is
// not a segmented control: the recessed track of sbRadioGroup is for
// choosing one of several settings, and these are buttons.
func toolGroups(th *theme.Theme, groups ...[]core.Widget) core.Widget {
	rule := basic.Container{Width: 1, Height: 18, Color: styleOf(th).Surface.Border}
	var row []core.Widget
	for i, g := range groups {
		if i > 0 {
			row = append(row, rule)
		}
		row = append(row, basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 2, Children: g})
	}
	return basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 8, Children: row}
}

// toolbarIcon is an icon-only page button; name is what a screen reader says.
func toolbarIcon(name, tip string, icon *paint.Path, active bool, press func()) core.Widget {
	style := control.ButtonQuiet
	if active {
		style = control.ButtonPrimary
	}
	return overlay.Tooltip{Message: tip, Child: control.Button{Label: name, HideLabel: true, Icon: icon, Style: style, Size: control.ButtonSmall, OnPress: press}}
}

// commandButton is a button that does something rather than show a page: it
// keeps its label beside the icon.
func commandButton(label, tip string, icon *paint.Path, style control.ButtonStyle, press func()) core.Widget {
	return overlay.Tooltip{Message: tip, Child: control.Button{Label: label, Icon: icon, Style: style, Size: control.ButtonSmall, OnPress: press}}
}

func (s *viewerState) showPage(page viewerPage) { s.SetState(func() { s.page = page }) }
