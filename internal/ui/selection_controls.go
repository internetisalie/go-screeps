package ui

import (
	"go-screeps/internal/screeps"
	"go-screeps/internal/ui/icons"

	"github.com/bankai-tensei/gowaku/core"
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
	sty := styleOf(t.th)
	tileObjs, th := t.objects, t.th
	var tabs []core.Widget
	for idx, obj := range tileObjs {
		i := idx
		lbl := obj.Type
		if obj.Name != "" {
			lbl = obj.Name
		}
		p := sty.pill(i == t.selected, sty.Text.Primary)
		tabChildren := make([]core.Widget, 0, 2)
		if ico := entityIconWidget(th, obj, 13); ico != nil {
			tabChildren = append(tabChildren, ico)
		}
		tabChildren = append(tabChildren, basic.Text{
			Content: lbl,
			Style:   th.Text.Caption.WithColor(p.ink),
		})
		tabs = append(tabs, interact.GestureDetector{
			OnTap: func() {
				t.selectIndex(i)
			},
			Child: basic.Container{
				Color:   p.surface,
				Padding: sty.Metrics.IconPadding,
				Radius:  sty.Metrics.PillRadius,
				Border:  paint.Stroke{Width: 1, Color: p.border},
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

func (b followButton) Build(ctx core.BuildContext) core.Widget {
	sty := styleOf(basic.ThemeOf(ctx))
	tip := "Follow creep"
	p := sty.pill(b.following, sty.Text.Secondary)
	if b.following {
		tip = "Following creep (click to unfollow)"
	}
	return overlay.Tooltip{
		Message: tip,
		Child: interact.GestureDetector{
			OnTap: b.toggle,
			Child: basic.SizedBox{
				Width:  26,
				Height: 26,
				Child: basic.Container{
					Color:  p.surface,
					Radius: sty.Metrics.PillRadius,
					Border: paint.Stroke{Width: 1, Color: p.border},
					Child: basic.Align{
						Alignment: layout.AlignCenter,
						Child: basic.SizedBox{
							Width:  16,
							Height: 16,
							Child:  control.CustomPaint{Painter: strokedEventIconPainter{path: icons.Glyph("eye"), color: p.ink}},
						},
					},
				},
			},
		},
	}
}
