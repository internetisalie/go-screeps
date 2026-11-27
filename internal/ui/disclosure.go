package ui

import (
	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/text"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/interact"
)

// disclosureHeader renders the toggle; its parent owns the expanded state.
// The optional trailing widget is non-interactive metadata inside the hit area.
type disclosureHeader struct {
	core.StatelessBase
	title    string
	style    text.Style
	expanded bool
	toggle   func()
	leading  core.Widget
	trailing core.Widget
}

func (h disclosureHeader) Build(core.BuildContext) core.Widget {
	arrow := "▸ "
	if h.expanded {
		arrow = "▾ "
	}
	var children []core.Widget
	if h.leading != nil {
		children = append(children, h.leading)
	}
	children = append(children, basic.Expanded{Child: basic.Text{Content: arrow + h.title, Style: h.style.WithMaxLines(1)}})
	if h.trailing != nil {
		children = append(children, h.trailing)
	}
	return interact.GestureDetector{OnTap: h.toggle, Child: basic.Row{Cross: layout.CrossCenter, Spacing: 6, Children: children}}
}
