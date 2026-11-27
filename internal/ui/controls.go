package ui

import (
	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/paint"
	"github.com/bankai-tensei/gowaku/theme"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/interact"
	"github.com/bankai-tensei/gowaku/widgets/overlay"
)

func sbPill(label string, active bool, onTap func(), th *theme.Theme) core.Widget {
	sty := styleOf(th)
	p := sty.pill(active, sty.Text.Primary)
	pill := basic.Container{
		Color:   p.surface,
		Padding: sty.Metrics.PillPadding,
		Radius:  sty.Metrics.PillRadius,
		Border:  paint.Stroke{Width: 1, Color: p.border},
		Child: basic.Text{
			Content: label,
			Style:   th.Text.Caption.WithColor(p.ink),
		},
	}
	if onTap == nil {
		return pill
	}
	return interact.GestureDetector{
		OnTap: onTap,
		Child: pill,
	}
}

// sbRadioGroup wraps segments inside a single unified recessed track container
// so they read unmistakably as a mutually-exclusive segmented radio control.
func sbRadioGroup(th *theme.Theme, items ...core.Widget) core.Widget {
	sty := styleOf(th)
	return basic.Container{
		Color:   sty.Control.Track,
		Padding: geom.All(2),
		Radius:  6,
		Border:  paint.Stroke{Width: 1, Color: sty.Control.IdleBorder},
		Child: basic.Row{
			Size:     layout.MainMin,
			Cross:    layout.CrossCenter,
			Spacing:  1,
			Children: items,
		},
	}
}

func sbRadioTextItem(label string, active bool, onTap func(), th *theme.Theme) core.Widget {
	sty := styleOf(th)
	p := sty.segment(active)
	return interact.GestureDetector{
		OnTap: onTap,
		Child: basic.Container{
			Color:   p.surface,
			Padding: sty.Metrics.PillPadding,
			Radius:  sty.Metrics.SegmentRadius,
			Child: basic.Text{
				Content: label,
				Style:   th.Text.Caption.WithColor(p.ink),
			},
		},
	}
}

func sbRadioIconItem(th *theme.Theme, icon *paint.Path, tooltip string, active bool, onTap func()) core.Widget {
	sty := styleOf(th)
	p := sty.segment(active)
	return overlay.Tooltip{
		Message: tooltip,
		Child: interact.GestureDetector{
			OnTap: onTap,
			Child: basic.Container{
				Color:   p.surface,
				Padding: sty.Metrics.IconPadding,
				Radius:  sty.Metrics.SegmentRadius,
				Child: basic.Icon{
					Path:  icon,
					Size:  14,
					Color: p.ink,
					Label: tooltip,
				},
			},
		},
	}
}
