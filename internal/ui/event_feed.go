package ui

import (
	"fmt"

	"go-screeps/internal/engine"
	"go-screeps/internal/ui/icons"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/interact"
)

// eventFeed is a read-only view of the supplied events. Selection policy belongs to the page.
type eventFeed struct {
	core.StatelessBase
	events   []engine.WorldEvent
	onSelect func(engine.WorldEvent)
	th       *theme.Theme
}

func (f eventFeed) Build(core.BuildContext) core.Widget {
	sty := styleOf(f.th)
	th := f.th
	var evRows []core.Widget
	for _, ev := range f.events {
		evRows = append(evRows, eventRow{event: ev, onSelect: f.onSelect, th: th})
	}
	if len(evRows) == 0 {
		evRows = append(evRows, basic.Text{
			Content: "No events yet.",
			Style:   th.Text.Caption.WithColor(sty.Text.Secondary),
		})
	}
	return basic.Column{
		Size:     layout.MainMin,
		Cross:    layout.CrossStretch,
		Spacing:  3,
		Children: evRows,
	}
}

type eventRow struct {
	core.StatelessBase
	event    engine.WorldEvent
	selected bool
	onSelect func(engine.WorldEvent)
	th       *theme.Theme
}

func (r eventRow) Build(core.BuildContext) core.Widget {
	sty := styleOf(r.th)
	ev, th := r.event, r.th
	evCol := sty.Text.Secondary
	var evIconWidget core.Widget
	if spec, ok := icons.Event(ev.Kind); ok {
		evCol = spec.Color
		evIconWidget = basic.SizedBox{
			Width:  14,
			Height: 14,
			Child:  control.CustomPaint{Painter: strokedEventIconPainter{path: spec.Path, color: spec.Color}},
		}
	} else {
		switch ev.Kind {
		case "danger":
			evCol = sty.Status.Danger
		case "combat":
			evCol = sty.Status.Warning
		case "raid":
			evCol = sty.Status.Raid
		case "rcl", "spawn":
			evCol = sty.Status.Success
		case "build":
			evCol = sty.Status.Accent
		}
	}
	rowChildren := make([]core.Widget, 0, 3)
	if evIconWidget != nil {
		rowChildren = append(rowChildren, evIconWidget)
	}
	rowChildren = append(rowChildren,
		basic.Expanded{
			Child: basic.Text{
				Content: fmt.Sprintf("[%d] %s", ev.Tick, ev.Message),
				Style:   th.Text.Caption.WithMaxLines(1).WithColor(evCol),
			},
		},
		basic.Text{
			Content: "#" + ev.Room,
			Style:   th.Text.Caption.WithColor(sty.Text.Secondary),
		},
	)
	border := sty.Surface.Border
	if r.selected {
		border = sty.Surface.Focus
	}
	return interact.GestureDetector{
		OnTap: func() {
			if r.onSelect != nil {
				r.onSelect(ev)
			}
		},
		Child: basic.Container{
			Color:   sty.Surface.Card,
			Padding: geom.Symmetric(7, 4),
			Radius:  4,
			Border:  paint.Stroke{Width: 1, Color: border},
			Child: basic.Row{
				Cross:    layout.CrossCenter,
				Spacing:  6,
				Children: rowChildren,
			},
		},
	}
}
