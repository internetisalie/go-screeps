package iso

import (
	"testing"
	"time"

	"github.com/bankai-tensei/gowaku/paint"

	"go-screeps/internal/iso/shaders"
)

// The warm-up takes one new model a slow frame and doubles while frames are fast, and the world is
// ready once every model has been drawn.
func TestModelWarmup(t *testing.T) {
	w := modelWarmup{batch: 1}
	var cv paint.Canvas
	start := time.Unix(0, 0)
	slow := 2 * fastFrame

	// Slow frames, as with an empty shader cache: one model each.
	for i := 1; i <= 3; i++ {
		w.warm(&cv, start.Add(time.Duration(i)*slow))
		if w.warmed != i {
			t.Fatalf("after slow frame %d: warmed %d, want %d", i, w.warmed, i)
		}
	}
	// Fast frames, as with a warm cache: 2, 4, 8 … new models.
	now := start.Add(3 * slow)
	want := 3
	for _, batch := range []int{2, 4, 8} {
		now = now.Add(time.Millisecond)
		w.warm(&cv, now)
		want = min(want+batch, shaders.ObjectShaders)
		if w.warmed != want {
			t.Fatalf("fast frame with batch %d: warmed %d, want %d", batch, w.warmed, want)
		}
	}
	// A slow frame drops back to one.
	now = now.Add(slow)
	w.warm(&cv, now)
	if want = min(want+1, shaders.ObjectShaders); w.warmed != want {
		t.Fatalf("slow frame after fast ones: warmed %d, want %d", w.warmed, want)
	}
	for w.warmed < shaders.ObjectShaders {
		now = now.Add(time.Millisecond)
		w.warm(&cv, now)
	}
	// Done: further frames change nothing.
	w.warm(&cv, now.Add(time.Millisecond))
	if w.warmed != shaders.ObjectShaders {
		t.Fatalf("warmed %d past the end, want %d", w.warmed, shaders.ObjectShaders)
	}
}

func TestModelsReady(t *testing.T) {
	before, _ := ModelsWarmed()
	t.Cleanup(func() { SetModelsWarmed(before) })
	SetModelsWarmed(0)
	if ModelsReady() {
		t.Fatal("ready with no model drawn")
	}
	if done, total := ModelsWarmed(); done != 0 || total != shaders.ObjectShaders {
		t.Fatalf("ModelsWarmed = %d, %d; want 0, %d", done, total, shaders.ObjectShaders)
	}
	SetModelsWarmed(shaders.ObjectShaders + 5)
	if !ModelsReady() {
		t.Fatal("not ready with every model drawn")
	}
}
