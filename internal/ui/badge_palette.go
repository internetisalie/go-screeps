package ui

import "github.com/bankai-tensei/gowaku/geom"

type badgePalette struct {
	byType   map[string]geom.Color
	fallback geom.Color
}

var defaultBadgePalette = badgePalette{
	byType: map[string]geom.Color{
		"spawn":      geom.Hex(0x66bb6a),
		"creep":      geom.Hex(0x42a5f5),
		"powerCreep": geom.Hex(0x42a5f5),
		"controller": geom.Hex(0x80cbc4),
		"source":     geom.Hex(0xffd54f),
		"mineral":    geom.Hex(0x4dd0e1),
		"tower":      geom.Hex(0xef5350),
		"extension":  geom.Hex(0xffee58),
		"storage":    geom.Hex(0xab47bc),
		"terminal":   geom.Hex(0xab47bc),
		"factory":    geom.Hex(0xab47bc),
	},
	fallback: geom.Hex(0xb0bec5),
}

func (p badgePalette) color(typ string) geom.Color {
	if col, ok := p.byType[typ]; ok {
		return col
	}
	return p.fallback
}
