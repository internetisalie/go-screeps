package iso

import (
	"testing"

	"github.com/bankai-tensei/gowaku/geom"

	"go-screeps/internal/screeps"
)

// A mineral's crystals take its type's colour, and dull to metal (flags 0) while it regenerates;
// one whose snapshot has no amount counts as holding some.
func TestMineralLook(t *testing.T) {
	ink := func(res string) geom.Color {
		if res == "O" {
			return geom.Hex(0x60a5fa)
		}
		return geom.Hex(0xffffff)
	}
	for _, c := range []struct {
		name  string
		raw   map[string]any
		full  bool
		flags float32
	}{
		{"holding", map[string]any{"mineralType": "O", "mineralAmount": 35000.0}, true, 1},
		{"regenerating", map[string]any{"mineralType": "O", "mineralAmount": 0.0}, false, 0},
		{"no amount", map[string]any{"mineralType": "O"}, true, 1},
	} {
		obj := screeps.RoomObject{Type: "mineral", Raw: c.raw}
		if typ, full := mineralOf(obj); typ != "O" || full != c.full {
			t.Errorf("%s: mineralOf = %q, %v; want O, %v", c.name, typ, full, c.full)
		}
		if got := objectShaderFlags(obj); got != c.flags {
			t.Errorf("%s: flags %v, want %v", c.name, got, c.flags)
		}
		if got := objectFactionColor(obj, ink); got != geom.Hex(0x60a5fa) {
			t.Errorf("%s: colour %v, want O's", c.name, got)
		}
	}
}
