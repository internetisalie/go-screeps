package ui

import (
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/theme"
)

// Body-part colors are semantic tokens shared by all views of a creep.
type chipColors struct{ fill, ink geom.Color }
type bodyPalette map[string]chipColors

var defaultBodyPalette = func() bodyPalette {
	dark, light := geom.Hex(0x111827), geom.Hex(0xffffff)
	return bodyPalette{
		"work": {geom.Hex(0xffe56d), dark}, "carry": {geom.Hex(0x90a4ae), light},
		"move": {geom.Hex(0x4fc3f7), dark}, "attack": {geom.Hex(0xef5350), light},
		"ranged_attack": {geom.Hex(0x5c6bc0), light}, "heal": {geom.Hex(0x66bb6a), dark},
		"claim": {geom.Hex(0xab47bc), light}, "tough": {geom.Hex(0xeceff1), dark},
		"": {geom.Hex(0xb0bec5), light},
	}
}()

func viewerTheme() theme.Set {
	return theme.WithExtensionPair(theme.Default(), defaultBodyPalette, defaultBodyPalette)
}

func (p bodyPalette) colors(typ string) chipColors {
	if pair, ok := p[typ]; ok {
		return pair
	}
	return p[""]
}
