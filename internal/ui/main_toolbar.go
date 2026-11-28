package ui

import (
	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/overlay"

	"go-screeps/internal/ui/icons"
)

type viewerPage uint8

const (
	worldPage viewerPage = iota
	coloniesPage
	workbenchPage
)

func (s *viewerState) mainToolbar(th *theme.Theme) core.Widget {
	var colonies, workbench, snapshots func()
	if s.session.localRunner != nil {
		colonies = func() { s.showPage(coloniesPage) }
		workbench = func() { s.showPage(workbenchPage) }
		snapshots = s.openSnapshots
	}
	return sbRadioGroup(th, toolbarItem("World", icons.Glyph("world"), s.page == worldPage, func() { s.showPage(worldPage) }), toolbarItem("Colonies", icons.Glyph("colonies"), s.page == coloniesPage, colonies), toolbarItem("Workbench", icons.Glyph("workbench"), s.page == workbenchPage, workbench), toolbarItem("Snapshots", icons.Glyph("memory"), false, snapshots))
}

func toolbarItem(name string, icon *paint.Path, active bool, press func()) core.Widget {
	style := control.ButtonQuiet
	if active {
		style = control.ButtonPrimary
	}
	return overlay.Tooltip{Message: name, Child: control.Button{Label: name, Icon: icon, Style: style, Size: control.ButtonSmall, OnPress: press}}
}

func (s *viewerState) showPage(page viewerPage) { s.SetState(func() { s.page = page }) }
