package ui

import (
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/theme"
)

// Body-part colors are semantic tokens shared by all views of a creep.
type chipColors struct{ fill, ink geom.Color }
type bodyPalette map[string]chipColors

type bodyPartSpec struct {
	letter string
	order  int
	colors chipColors
}

var bodyParts = func() map[string]bodyPartSpec {
	dark, light := geom.Hex(0x111827), geom.Hex(0xffffff)
	return map[string]bodyPartSpec{
		"work":          {"W", 0, chipColors{geom.Hex(0xffe56d), dark}},
		"carry":         {"C", 1, chipColors{geom.Hex(0x90a4ae), light}},
		"move":          {"M", 2, chipColors{geom.Hex(0x4fc3f7), dark}},
		"attack":        {"A", 3, chipColors{geom.Hex(0xef5350), light}},
		"ranged_attack": {"R", 4, chipColors{geom.Hex(0x5c6bc0), light}},
		"heal":          {"H", 5, chipColors{geom.Hex(0x66bb6a), dark}},
		"claim":         {"K", 6, chipColors{geom.Hex(0xab47bc), light}},
		"tough":         {"T", 7, chipColors{geom.Hex(0xeceff1), dark}},
		"":              {"?", 8, chipColors{geom.Hex(0xb0bec5), light}},
	}
}()

func bodyPart(typ string) bodyPartSpec {
	if part, ok := bodyParts[typ]; ok {
		return part
	}
	return bodyParts[""]
}

var defaultBodyPalette = func() bodyPalette {
	p := make(bodyPalette, len(bodyParts))
	for k, v := range bodyParts {
		p[k] = v.colors
	}
	return p
}()

func viewerTheme() theme.Set {
	set := theme.WithExtensionPair(theme.Default(), defaultBodyPalette, defaultBodyPalette)
	set = theme.WithExtensionPair(set, defaultBodyChipMetrics, defaultBodyChipMetrics)
	return theme.WithExtensionPair(set, defaultBadgePalette, defaultBadgePalette)
}

// Compact body tiles have a smaller radius than a button. The bottom inset
// optically centers uppercase glyphs within their square.
type bodyChipMetrics struct {
	edge, radius, bottomInset, gap float32
}

var defaultBodyChipMetrics = bodyChipMetrics{edge: theme.Space16, radius: 3, bottomInset: 1, gap: 3}

func (p bodyPalette) colors(typ string) chipColors {
	if pair, ok := p[typ]; ok {
		return pair
	}
	return p[""]
}
