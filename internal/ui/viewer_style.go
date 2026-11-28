package ui

import (
	"github.com/bankai-tensei/gowaku/theme"

	"go-screeps/internal/ui/style"
)

// The viewer's colours and metrics live in package style; these names keep
// the widgets in this package short.
type (
	viewerStyle  = style.Style
	controlPaint = style.Paint
)

var defaultViewerStyle = style.Default

func styleOf(th *theme.Theme) *viewerStyle { return style.Of(th) }

func viewerTheme() theme.Set {
	palette := defaultViewerStyle
	base := theme.FromAccent(palette.Control.Selected)
	c := &base.Dark.Color
	c.Raised, c.Canvas, c.Field = palette.Surface.Panel, palette.Surface.Background, palette.Surface.Bar
	c.Card, c.Control, c.Hair = palette.Surface.Card, palette.Control.Idle, palette.Surface.Border
	c.Ink, c.Ink2, c.AccentInk = palette.Text.Primary, palette.Text.Secondary, palette.Status.Accent
	set := theme.WithExtensionPair(base, defaultBodyPalette, defaultBodyPalette)
	set = theme.WithExtensionPair(set, defaultViewerStyle, defaultViewerStyle)
	set = theme.WithExtensionPair(set, defaultBodyChipMetrics, defaultBodyChipMetrics)
	return theme.WithExtensionPair(set, defaultBadgePalette, defaultBadgePalette)
}
