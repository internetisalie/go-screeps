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
		p := sty.Pill(i == t.selected, sty.Text.Primary)
		tabChildren := make([]core.Widget, 0, 2)
		if ico := entityIconWidget(th, obj, 13); ico != nil {
			tabChildren = append(tabChildren, ico)
		}
		tabChildren = append(tabChildren, basic.Text{
			Content: lbl,
			Style:   th.Text.Caption.WithColor(p.Ink),
		})
		tabs = append(tabs, interact.GestureDetector{
			OnTap: func() {
				t.selectIndex(i)
			},
			Child: basic.Container{
				Color:   p.Surface,
				Padding: sty.Metrics.IconPadding,
				Radius:  sty.Metrics.PillRadius,
				Border:  paint.Stroke{Width: 1, Color: p.Border},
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
	return cardIconButton{icon: icons.Glyph("eye"), tip: tip, active: b.following, press: b.toggle}
}

// cardIconButton is a square icon button in an entity card's header, lit
// while active.
type cardIconButton struct {
	core.StatelessBase
	icon   *paint.Path
	tip    string
	active bool
	press  func()
}

func (b cardIconButton) Build(ctx core.BuildContext) core.Widget {
	sty := styleOf(basic.ThemeOf(ctx))
	p := sty.Pill(b.active, sty.Text.Secondary)
	return overlay.Tooltip{
		Message: b.tip,
		Child: interact.Pressable{
			Label:   b.tip,
			OnPress: b.press,
			Child: basic.SizedBox{
				Width:  26,
				Height: 26,
				Child: basic.Container{
					Color:  p.Surface,
					Radius: sty.Metrics.PillRadius,
					Border: paint.Stroke{Width: 1, Color: p.Border},
					Child: basic.Align{
						Alignment: layout.AlignCenter,
						Child: basic.SizedBox{
							Width:  16,
							Height: 16,
							Child:  control.CustomPaint{Painter: iconPainter{path: b.icon, color: p.Ink}},
						},
					},
				},
			},
		},
	}
}
