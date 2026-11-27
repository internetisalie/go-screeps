package ui

import (
	"go-screeps/internal/screeps"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/interact"
	"github.com/bankai-tensei/gowaku/widgets/overlay"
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
		activeTab := i == t.selected
		bg := colPillIdleBg
		bd := colPillIdleBd
		fg := colTextBright
		if activeTab {
			bg = colPillActBg
			bd = colPillActBd
			fg = geom.Hex(0xffffff)
		}
		tabChildren := make([]core.Widget, 0, 2)
		if ico := entityIconWidget(obj, 13); ico != nil {
			tabChildren = append(tabChildren, ico)
		}
		tabChildren = append(tabChildren, basic.Text{
			Content: lbl,
			Style:   th.Text.Caption.WithColor(fg),
		})
		tabs = append(tabs, interact.GestureDetector{
			OnTap: func() {
				t.selectIndex(i)
			},
			Child: basic.Container{
				Color:   bg,
				Padding: geom.Symmetric(8, 4),
				Radius:  5,
				Border:  paint.Stroke{Width: 1, Color: bd},
				Child: basic.Row{
					Size:     layout.MainMin,
					Cross:    layout.CrossCenter,
					Spacing:  5,
					Children: tabChildren,
				},
			},
		})
	}
	return basic.Wrap{
		Spacing:    4,
		RunSpacing: 4,
		Children:   tabs,
	}
}

type followButton struct {
	core.StatelessBase
	following bool
	toggle    func()
}

func (b followButton) Build(core.BuildContext) core.Widget {
	tip := "Follow creep"
	bg := colPillIdleBg
	bd := colPillIdleBd
	fg := colTextMuted
	if b.following {
		tip = "Following creep (click to unfollow)"
		bg = colPillActBg
		bd = colPillActBd
		fg = geom.Hex(0xffffff)
	}
	return overlay.Tooltip{
		Message: tip,
		Child: interact.GestureDetector{
			OnTap: b.toggle,
			Child: basic.SizedBox{
				Width:  26,
				Height: 26,
				Child: basic.Container{
					Color:  bg,
					Radius: 5,
					Border: paint.Stroke{Width: 1, Color: bd},
					Child: basic.Align{
						Alignment: layout.AlignCenter,
						Child: basic.SizedBox{
							Width:  16,
							Height: 16,
							Child:  control.CustomPaint{Painter: strokedEventIconPainter{path: sbIconEye, color: fg}},
						},
					},
				},
			},
		},
	}
}
