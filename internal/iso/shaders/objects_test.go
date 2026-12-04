//go:build linux || darwin

package shaders

import "testing"

// Every model kind, and every creep role, has its own shader, and no other kind has one.
func TestObjects(t *testing.T) {
	seen := map[any]bool{}
	for k := 1; k <= ObjectKinds; k++ {
		roles := 1
		if k == CreepKind {
			roles = CreepRoles
		}
		for r := range roles {
			sh := Objects(float32(k), float32(r))
			if sh == nil || seen[sh] {
				t.Fatalf("kind %d role %d: shader %p", k, r, sh)
			}
			seen[sh] = true
		}
	}
	if len(seen) != ObjectShaders {
		t.Errorf("%d shaders, want %d", len(seen), ObjectShaders)
	}
	// Flags other than the creep's role do not pick another shader.
	if Objects(4, 1) != Objects(4, 0) {
		t.Error("flags picked another shader for kind 4")
	}
	if Objects(CreepKind, -3) != Objects(CreepKind, 0) || Objects(CreepKind, 99) != Objects(CreepKind, CreepRoles-1) {
		t.Error("out-of-range creep roles not clamped")
	}
	for _, k := range []float32{0, ObjectKinds + 1} {
		if Objects(k, 0) != nil {
			t.Errorf("kind %v has a shader", k)
		}
	}
}

// ObjectShader names each shader once, and each has a name of its own.
func TestObjectShader(t *testing.T) {
	seen := map[any]int{}
	names := map[string]bool{}
	for i := range ObjectShaders {
		name := ObjectShaderName(i)
		if name == "" || names[name] {
			t.Errorf("shader %d: name %q", i, name)
		}
		names[name] = true
		kind, flags := ObjectShader(i)
		sh := Objects(kind, flags)
		if sh == nil {
			t.Fatalf("shader %d: kind %v flags %v has none", i, kind, flags)
		}
		if j, ok := seen[sh]; ok {
			t.Fatalf("shaders %d and %d are both kind %v flags %v", j, i, kind, flags)
		}
		seen[sh] = i
	}
}
