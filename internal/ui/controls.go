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
	p := sty.Pill(active, sty.Text.Primary)
	pill := basic.Container{
		Color:   p.Surface,
		Padding: sty.Metrics.PillPadding,
		Radius:  sty.Metrics.PillRadius,
		Border:  paint.Stroke{Width: 1, Color: p.Border},
		Child: basic.Text{
			Content: label,
			Style:   th.Text.Caption.WithColor(p.Ink),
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
	return radioTextItem(label, active, onTap, th, styleOf(th).Metrics.PillPadding)
}

// compactSegmentPadding narrows a segment that shares a line, such as the
// Events header's filter.
var compactSegmentPadding = geom.Symmetric(5, 4)

func radioTextItem(label string, active bool, onTap func(), th *theme.Theme, pad geom.Insets) core.Widget {
	sty := styleOf(th)
	p := sty.Segment(active)
	return interact.GestureDetector{
		OnTap: onTap,
		Child: basic.Container{
			Color:   p.Surface,
			Padding: pad,
			Radius:  sty.Metrics.SegmentRadius,
			Child: basic.Text{
				Content: label,
				Style:   th.Text.Caption.WithColor(p.Ink),
			},
		},
	}
}

// sbIconPill is a toggle pill with an icon before its label.
func sbIconPill(icon *paint.Path, label string, active bool, onTap func(), th *theme.Theme) core.Widget {
	sty := styleOf(th)
	p := sty.Pill(active, sty.Text.Primary)
	return interact.GestureDetector{
		OnTap: onTap,
		Child: basic.Container{
			Color:   p.Surface,
			Padding: sty.Metrics.PillPadding,
			Radius:  sty.Metrics.PillRadius,
			Border:  paint.Stroke{Width: 1, Color: p.Border},
			Child: basic.Row{Size: layout.MainMin, Cross: layout.CrossCenter, Spacing: 5, Children: []core.Widget{
				basic.Icon{Path: icon, Size: 14, Color: p.Ink},
				basic.Text{Content: label, Style: th.Text.Caption.WithColor(p.Ink)},
			}},
		},
	}
}

// sbRadioIconItem is an icon segment of a radio group. With no onTap it is
// disabled: drawn faint, and taps do nothing.
func sbRadioIconItem(th *theme.Theme, icon *paint.Path, tooltip string, active bool, onTap func()) core.Widget {
	return radioIconItem(th, icon, tooltip, active, onTap, styleOf(th).Metrics.IconPadding)
}

func radioIconItem(th *theme.Theme, icon *paint.Path, tooltip string, active bool, onTap func(), pad geom.Insets) core.Widget {
	sty := styleOf(th)
	p := sty.Segment(active)
	if onTap == nil {
		p.Ink = sty.Text.Watermark
	}
	return overlay.Tooltip{
		Message: tooltip,
		Child: interact.GestureDetector{
			OnTap: onTap,
			Child: basic.Container{
				Color:   p.Surface,
				Padding: pad,
				Radius:  sty.Metrics.SegmentRadius,
				Child: basic.Icon{
					Path:  icon,
					Size:  14,
					Color: p.Ink,
					Label: tooltip,
				},
			},
		},
	}
}
