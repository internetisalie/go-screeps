package ui

import (
	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/overlay"
)

type viewerPage uint8

const (
	worldPage viewerPage = iota
	coloniesPage
)

var (
	worldGlyph    = mustSVGPath("M12 1 L22 7 V17 L12 23 L2 17 V7 Z M5 7.5 L12 11.5 L19 7.5 L12 3.5 Z M4 9 V16 L11 20 V13 Z M13 13 V20 L20 16 V9 Z")
	coloniesGlyph = mustSVGPath("M2 8 L12 2 L22 8 V10 H2 Z M4 11 H7 V18 H4 Z M10.5 11 H13.5 V18 H10.5 Z M17 11 H20 V18 H17 Z M2 19 H22 V22 H2 Z")
)

func (s *viewerState) mainToolbar(th *theme.Theme) core.Widget {
	var colonies, snapshots func()
	if s.session.localRunner != nil {
		colonies = func() { s.showPage(coloniesPage) }
		snapshots = s.openSnapshots
	}
	return sbRadioGroup(th, toolbarItem("World", worldGlyph, s.page == worldPage, func() { s.showPage(worldPage) }), toolbarItem("Colonies", coloniesGlyph, s.page == coloniesPage, colonies), toolbarItem("Snapshots", sbIconMemory, false, snapshots))
}

func toolbarItem(name string, icon *paint.Path, active bool, press func()) core.Widget {
	style := control.ButtonQuiet
	if active {
		style = control.ButtonPrimary
	}
	return overlay.Tooltip{Message: name, Child: control.Button{Label: name, Icon: icon, Style: style, Size: control.ButtonSmall, OnPress: press}}
}

func (s *viewerState) showPage(page viewerPage) { s.SetState(func() { s.page = page }) }
