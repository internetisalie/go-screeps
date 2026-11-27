package ui

import (
	"fmt"
	"go-screeps/internal/ui/icons"

	"go-screeps/internal/engine"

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
	th := f.th
	var evRows []core.Widget
	for _, ev := range f.events {
		evRows = append(evRows, eventRow{event: ev, onSelect: f.onSelect, th: th})
	}
	if len(evRows) == 0 {
		evRows = append(evRows, basic.Text{
			Content: "No events yet.",
			Style:   th.Text.Caption.WithColor(colTextMuted),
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
	onSelect func(engine.WorldEvent)
	th       *theme.Theme
}

func (r eventRow) Build(core.BuildContext) core.Widget {
	ev, th := r.event, r.th
	evCol := colTextMuted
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
			evCol = colRed
		case "combat":
			evCol = colAmber
		case "raid":
			evCol = geom.Hex(0xc084fc)
		case "rcl", "spawn":
			evCol = colGreen
		case "build":
			evCol = colCyan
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
			Style:   th.Text.Caption.WithColor(colTextMuted),
		},
	)
	return interact.GestureDetector{OnTap: func() {
		if r.onSelect != nil {
			r.onSelect(ev)
		}
	},
		Child: basic.Container{
			Color:   colCardBg,
			Padding: geom.Symmetric(7, 4),
			Radius:  4,
			Border:  paint.Stroke{Width: 1, Color: colBorderDim},
			Child: basic.Row{
				Cross:    layout.CrossCenter,
				Spacing:  6,
				Children: rowChildren,
			},
		},
	}
}
