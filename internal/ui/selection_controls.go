package ui

import (
	"go-screeps/internal/screeps"
	"go-screeps/internal/ui/icons"
	"go-screeps/internal/ui/widgets"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
)

// entityTabs only signals selection; indexes refer to the supplied tile stack.
type entityTabs struct {
	core.StatelessBase
	objects     []screeps.RoomObject
	selected    int
	selectIndex func(int)
	th          *theme.Theme
}

func (t entityTabs) Build(core.BuildContext) core.Widget {
	tileObjs, th := t.objects, t.th
	var tabs []core.Widget
	for idx, obj := range tileObjs {
		i := idx
		lbl := obj.Type
		if obj.Name != "" {
			lbl = obj.Name
		}
		tabs = append(tabs, widgets.PillWith(th, entityIconWidget(th, obj, 13), lbl, i == t.selected, func() { t.selectIndex(i) }))
	}
	return basic.Wrap{
		Spacing:    4,
		RunSpacing: 4,
		Children:   tabs,
	}
}

// followButton toggles following a creep, lit while the camera follows it.
type followButton struct {
	core.StatelessBase
	following bool
	toggle    func()
}

func (b followButton) Build(core.BuildContext) core.Widget {
	tip := "Follow creep"
	if b.following {
		tip = "Following creep (click to unfollow)"
	}
	return widgets.IconButton(tip, "", icons.Glyph("eye"), b.following, b.toggle)
}
