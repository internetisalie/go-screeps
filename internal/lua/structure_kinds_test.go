package lua

import (
	"testing"

	"go-screeps/internal/engine"
)

// Every structure type has its STRUCTURE_ constant and a prototype, so it has methods in Lua and
// a store where its type keeps one.
func TestStructureKindsInLua(t *testing.T) {
	vm := NewBotVM("Carol", "u1")
	defer vm.Close()
	consts := structureConstants()
	for typ, k := range engine.StructureKinds {
		if consts[k.Const] != typ {
			t.Errorf("STRUCTURE.%s is %q, want %q", k.Const, consts[k.Const], typ)
		}
		if vm.newEntWrap("id", typ).tbl.Metatable() == nil {
			t.Errorf("%s has no prototype", typ)
		}
		if got := entityHasStore(&engine.Entity{Type: typ}, typ); got != k.HasStore() {
			t.Errorf("%s: has a store %v, want %v", typ, got, k.HasStore())
		}
	}
	if len(consts) != len(engine.StructureKinds) {
		t.Errorf("%d STRUCTURE constants for %d types", len(consts), len(engine.StructureKinds))
	}
}
