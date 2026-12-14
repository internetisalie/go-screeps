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
	"go-screeps/internal/ui/widgets"
)

type viewerPage uint8

const (
	worldPage viewerPage = iota
	coloniesPage
	financesPage
	manufacturingPage
	marketPage
	profilerPage
	logsPage
	consolePage
)

// pageInfo names a page, its icon and its shortcut; Finances, Manufacturing and Market have none
// (UC-8.1 adds no keys).
var pageInfo = map[viewerPage]struct {
	name, key string
	icon      *paint.Path
}{
	worldPage:         {"World", "F1", icons.Glyph("world")},
	coloniesPage:      {"Colonies", "F2", icons.Glyph("colonies")},
	financesPage:      {"Finances", "", icons.Glyph("wallet")},
	manufacturingPage: {"Manufacturing", "", icons.Glyph("factory")},
	marketPage:        {"Market", "", icons.Glyph("market")},
	profilerPage:      {"Profiler", "F3", icons.Glyph("profiler")},
	logsPage:          {"Logs", "F4", icons.Glyph("logs")},
	consolePage:       {"Console", "F6", icons.Glyph("console")},
}

// devPage reports the bot development pages, which share the Bots rail.
func (p viewerPage) devPage() bool { return p == profilerPage || p == logsPage || p == consolePage }

// mainToolbar is groups of icon-only buttons for what the viewer shows: the
// map views (World with a caret for its View menu, viewMenu), the bot development pages, and the Remote Server, Snapshots and
// Debugger dialogs. The server button is lit while the viewer shows a server,
// and the debugger button while a debugger session is set up; Snapshots and
// Debugger, which work on the local simulation, are off with a server. Names and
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
		tip := info.name
		if info.key != "" {
			tip += " (" + info.key + ")"
		}
		return widgets.IconButton(info.name, tip, info.icon, s.page == p, press)
	}
	var snapshots, debug func()
	debugging := false
	if local {
		snapshots = s.openSnapshots
		debug = func() { openDebugDialog(s.Context(), s.session.localRunner, "") }
		debugging = s.session.localRunner.DebugStatus().Active
	}
	world := pageInfo[worldPage]
	worldButton := widgets.SplitIconButton(world.name, world.name+" ("+world.key+")", world.icon, s.page == worldPage,
		func() { s.showPage(worldPage) }, "View", func() []overlay.MenuItem {
			return s.viewMenu(func() {
				if s.page != worldPage {
					s.showPage(worldPage)
				}
			})
		})
	return toolGroups(th,
		[]core.Widget{worldButton, nav(coloniesPage), nav(financesPage), nav(manufacturingPage), nav(marketPage)},
		[]core.Widget{nav(profilerPage), nav(logsPage), nav(consolePage)},
		[]core.Widget{
			widgets.IconButton("Remote Server", "Remote Server", icons.Glyph("server"), s.session.remote != nil, s.openRemoteDialog),
			widgets.IconButton("Snapshots", "Snapshots (F5 quicksave · F9 quickload)", icons.Glyph("camera"), false, snapshots),
			widgets.IconButton("Debugger", "Connect a Lua debugger to all bots", icons.Glyph("debug"), debugging, debug),
		},
	)
}

// toolGroups lays out toolbar buttons in groups split by a thin rule. It is
// not a segmented control: the recessed track of widgets.SegmentGroup is for
// choosing one of several settings, and these are buttons.
func toolGroups(th *theme.Theme, groups ...[]core.Widget) core.Widget {
	rule := widgets.VDivider(th, 18)
	var row []core.Widget
	for i, g := range groups {
		if i > 0 {
			row = append(row, rule)
		}
		row = append(row, basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 2, Children: g})
	}
	return basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 8, Children: row}
}

// commandButton is a button that does something rather than show a page: it
// keeps its label beside the icon.
func commandButton(label, tip string, icon *paint.Path, style control.ButtonStyle, press func()) core.Widget {
	return overlay.Tooltip{Message: tip, Child: control.Button{Label: label, Icon: icon, Style: style, Size: control.ButtonSmall, OnPress: press}}
}

func (s *viewerState) showPage(page viewerPage) {
	s.SetState(func() { s.page = page })
	if s.wake != nil {
		s.wake() // the World page animates
	}
}
