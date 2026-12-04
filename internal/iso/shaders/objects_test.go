//go:build linux || darwin

package shaders

import "testing"

// Every model kind has its own shader, and no other kind has one.
func TestObjects(t *testing.T) {
	seen := map[any]bool{}
	for k := 1; k <= ObjectKinds; k++ {
		sh := Objects(float32(k))
		if sh == nil || seen[sh] {
			t.Fatalf("kind %d: shader %p", k, sh)
		}
		seen[sh] = true
	}
	for _, k := range []float32{0, ObjectKinds + 1} {
		if Objects(k) != nil {
			t.Errorf("kind %v has a shader", k)
		}
	}
}
