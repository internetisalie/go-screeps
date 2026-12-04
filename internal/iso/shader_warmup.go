package iso

import (
	"sync"

	"github.com/bankai-tensei/gowaku/paint"

	"go-screeps/internal/iso/shaders"
)

// objectShaders lets each frame draw at most one object model whose shader it has not drawn
// before. A driver compiles a shader the first time a frame uses it, on the UI thread, and with an
// empty shader cache (a first start, a driver update) one model can take over a second; all of them
// at once kept the window from answering the desktop. Held-back objects draw as simple boxes until
// their turn, a frame or two later.
var objectShaders shaderWarmup

type shaderWarmup struct {
	mu         sync.Mutex
	drawn      [shaders.ObjectKinds + 1]bool
	introduced bool // this frame has drawn a model for the first time
	waiting    bool // this frame held a model back
}

// beginFrame starts a frame's budget.
func (w *shaderWarmup) beginFrame() {
	w.mu.Lock()
	w.introduced, w.waiting = false, false
	w.mu.Unlock()
}

// shader is the shader for kind if this frame may draw it, or nil.
func (w *shaderWarmup) shader(kind float32) *paint.Shader {
	sh := shaders.Objects(kind)
	if sh == nil {
		return nil
	}
	k := int(kind + 0.5)
	w.mu.Lock()
	defer w.mu.Unlock()
	switch {
	case w.drawn[k]:
	case w.introduced:
		w.waiting = true
		return nil
	default:
		w.introduced, w.drawn[k] = true, true
	}
	return sh
}

// ShadersWarming reports whether the last frame held an object model back, so the view should
// draw another frame soon.
func ShadersWarming() bool {
	objectShaders.mu.Lock()
	defer objectShaders.mu.Unlock()
	return objectShaders.waiting
}
