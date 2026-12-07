package ui

import (
	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/text"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/interact"
)

// disclosureHeader renders the toggle, inset 2px; its parent owns the expanded state.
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
	var head []core.Widget
	if h.leading != nil {
		head = append(head, h.leading)
	}
	head = append(head, basic.Expanded{Child: basic.Text{Content: arrow + h.title, Style: h.style.WithMaxLines(1)}})
	var toggle core.Widget = interact.GestureDetector{OnTap: h.toggle, Child: basic.Row{Cross: layout.CrossCenter, Spacing: 6, Children: head}}
	if h.trailing != nil {
		// The trailing widget may be a control of its own, so a press on it must
		// not also fold the section.
		toggle = basic.Row{Cross: layout.CrossCenter, Spacing: 6, Children: []core.Widget{basic.Expanded{Child: toggle}, h.trailing}}
	}
	return basic.Padding{Insets: geom.All(2), Child: toggle}
}
