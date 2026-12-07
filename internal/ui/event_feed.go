package ui

import (
	"fmt"

	"go-screeps/internal/engine"
	"go-screeps/internal/ui/widgets"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/collection"
	"github.com/bankai-tensei/gowaku/widgets/control"
	"github.com/bankai-tensei/gowaku/widgets/interact"
)

// eventFeed is a read-only view of the supplied events, newest first. It
// takes all the height it is given and scrolls the rest, so it must sit in an
// Expanded or a sized box. Selection policy belongs to the page.
type eventFeed struct {
	core.StatelessBase
	events   []engine.WorldEvent
	onSelect func(engine.WorldEvent)
	th       *theme.Theme
}

func (f eventFeed) Build(core.BuildContext) core.Widget {
	if len(f.events) == 0 {
		return basic.Align{Alignment: layout.AlignTopLeft, Child: widgets.Empty(f.th, "No events yet.")}
	}
	return collection.List{
		ItemCount:    len(f.events),
		MeasureItems: true,
		ItemBuilder: func(i int) core.Widget {
			// Keyed by event, so a row's hover and easing stay with its event as new ones arrive above it.
			return core.Keyed(f.events[i].ID, basic.Padding{Insets: geom.Insets{Bottom: 3}, Child: eventRow{event: f.events[i], onSelect: f.onSelect, th: f.th}})
		},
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
	if spec, ok := eventIcon(th, ev.Kind); ok {
		evCol = spec.color
		evIconWidget = basic.SizedBox{
			Width:  14,
			Height: 14,
			Child:  control.CustomPaint{Painter: iconPainter(spec)},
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
		widgets.RoomTag(th, ev.Room),
	)
	return interact.Pressable{
		Label: fmt.Sprintf("Show %s in %s", ev.Message, ev.Room),
		OnPress: func() {
			if r.onSelect != nil {
				r.onSelect(ev)
			}
		},
		Child: widgets.Card(th, r.selected, geom.Symmetric(7, 4), basic.Row{
			Cross:    layout.CrossCenter,
			Spacing:  6,
			Children: rowChildren,
		}),
	}
}
