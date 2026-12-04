package iso

import "testing"

// A frame draws one model it has not drawn before and holds the rest back until later frames;
// a model once drawn is never held back again.
func TestShaderWarmup(t *testing.T) {
	var w shaderWarmup
	w.beginFrame()
	if w.shader(1) == nil {
		t.Fatal("the first new model of a frame was held back")
	}
	if w.shader(9) != nil || !w.waiting {
		t.Fatal("a second new model in the same frame was drawn")
	}
	if w.shader(1) == nil {
		t.Fatal("a model already drawn was held back")
	}
	w.beginFrame()
	if w.waiting {
		t.Error("a new frame still reports a held-back model")
	}
	if w.shader(9) == nil || w.shader(1) == nil {
		t.Fatal("the held-back model did not get its turn")
	}
	if w.shader(0) != nil || w.shader(99) != nil {
		t.Error("a kind with no model has a shader")
	}
}
