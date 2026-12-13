package engine

import "testing"

// path-finder.js serialize: the reference's words for these costs, dumped with node from a
// Uint8Array indexed x*50+y read through a Uint32Array.
func TestCostMatrixSerializeMatchesReference(t *testing.T) {
	sets := [][3]int{{0, 0, 1}, {1, 0, 2}, {0, 1, 3}, {49, 49, 255}, {10, 20, 7}, {20, 10, 9}, {3, 0, 200}, {0, 3, 100}, {25, 49, 42}}
	want := map[int]uint32{0: 1677722369, 12: 131072, 37: 13107200, 130: 7, 252: 589824, 324: 704643072, 624: 4278190080}
	cm := NewCostMatrix()
	for _, s := range sets {
		cm.Set(s[0], s[1], uint8(s[2]))
	}
	words := cm.Serialize()
	for i, w := range words {
		if w != want[i] {
			t.Errorf("word %d = %d, want %d", i, w, want[i])
		}
	}
	if back := DeserializeCostMatrix(words); *back != *cm {
		t.Error("deserialize does not give the matrix back")
	}
}
