package widgets

import (
	"github.com/bankai-tensei/gowaku/core"
	gicons "github.com/bankai-tensei/gowaku/icons"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/overlay"
)

// SplitIconButton is an IconButton with a caret joined to its right that
// opens a menu below the pair: the button does its one thing, and the caret
// offers the settings that go with it. menuLabel names the caret for screen
// readers and its tooltip; menu builds the items when the caret is pressed.
func SplitIconButton(label, tip string, icon *paint.Path, active bool, press func(), menuLabel string, menu func() []overlay.MenuItem) core.Widget {
	return basic.Builder{Content: func(ctx core.BuildContext) core.Widget {
		open := func() { overlay.ShowMenuBelow(ctx, ctx.RenderObject(), menu(), false) }
		return basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 1, Children: []core.Widget{
			IconButton(label, tip, icon, active, press),
			IconButton(menuLabel, menuLabel, gicons.ChevronDown(), active, open),
		}}
	}}
}
