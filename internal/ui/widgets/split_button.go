package widgets

import (
	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/overlay"
)

// SplitIconButton is an IconButton with a caret joined to its right that opens a menu of items
// below the pair: the button does its one thing, and the caret offers the settings that go with
// it. menuLabel names the caret for screen readers and its tooltip.
func SplitIconButton(label, tip string, icon *paint.Path, active bool, press func(), menuLabel string, items []overlay.MenuItem) core.Widget {
	return clickAndRelease(press, func(press func()) core.Widget {
		return overlay.SplitButton{
			Label: label, Tooltip: tip, Icon: icon, HideLabel: true, Style: iconButtonStyle(active), Size: control.ButtonSmall,
			OnPress: press, MenuLabel: menuLabel, Items: items,
		}
	})
}
