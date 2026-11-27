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

// SB-1 dark sci-fi telemetry palette matching docs/mockups/SB-1.jpg.
var (
	colBgDeep      = geom.Hex(0x0b1017)
	colBarBg       = geom.Hex(0x101722)
	colPanelBg     = geom.Hex(0x131c29)
	colCardBg      = geom.Hex(0x162131)
	colBorderDim   = geom.Hex(0x233249)
	colBorderFocus = geom.Hex(0x2f81f7)
	colPillIdleBg  = geom.Hex(0x172233)
	colPillIdleBd  = geom.Hex(0x273852)
	colPillActBg   = geom.Hex(0x1f6feb)
	colPillActBd   = geom.Hex(0x58a6ff)
	colTextBright  = geom.Hex(0xe6edf3)
	colTextMuted   = geom.Hex(0x8b9bb4)
	colCyan        = geom.Hex(0x38bdf8)
	colGreen       = geom.Hex(0x4ade80)
	colAmber       = geom.Hex(0xfbbf24)
	colRed         = geom.Hex(0xf87171)
)

func sbPill(label string, active bool, onTap func(), th *theme.Theme) core.Widget {
	bg := colPillIdleBg
	bd := colPillIdleBd
	fg := colTextBright
	if active {
		bg = colPillActBg
		bd = colPillActBd
		fg = geom.Hex(0xffffff)
	}
	pill := basic.Container{
		Color:   bg,
		Padding: geom.Symmetric(9, 4),
		Radius:  5,
		Border:  paint.Stroke{Width: 1, Color: bd},
		Child: basic.Text{
			Content: label,
			Style:   th.Text.Caption.WithColor(fg),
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
func sbRadioGroup(items ...core.Widget) core.Widget {
	return basic.Container{
		Color:   geom.Hex(0x0d1520),
		Padding: geom.All(2),
		Radius:  6,
		Border:  paint.Stroke{Width: 1, Color: colPillIdleBd},
		Child: basic.Row{
			Size:     layout.MainMin,
			Cross:    layout.CrossCenter,
			Spacing:  1,
			Children: items,
		},
	}
}

func sbRadioTextItem(label string, active bool, onTap func(), th *theme.Theme) core.Widget {
	bg := geom.Color{}
	fg := colTextMuted
	if active {
		bg = colPillActBg
		fg = geom.Hex(0xffffff)
	}
	return interact.GestureDetector{
		OnTap: onTap,
		Child: basic.Container{
			Color:   bg,
			Padding: geom.Symmetric(9, 4),
			Radius:  4,
			Child: basic.Text{
				Content: label,
				Style:   th.Text.Caption.WithColor(fg),
			},
		},
	}
}

func sbRadioIconItem(icon *paint.Path, tooltip string, active bool, onTap func()) core.Widget {
	bg := geom.Color{}
	fg := colTextMuted
	if active {
		bg = colPillActBg
		fg = geom.Hex(0xffffff)
	}
	return overlay.Tooltip{
		Message: tooltip,
		Child: interact.GestureDetector{
			OnTap: onTap,
			Child: basic.Container{
				Color:   bg,
				Padding: geom.Symmetric(8, 4),
				Radius:  4,
				Child: basic.Icon{
					Path:  icon,
					Size:  14,
					Color: fg,
					Label: tooltip,
				},
			},
		},
	}
}
