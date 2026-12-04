package iso

import (
	"sync"
	"time"

	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/paint"

	"go-screeps/internal/iso/shaders"
)

// models compiles the object models' shaders before the world is shown. A driver compiles a
// shader the first time a frame uses it, on the UI thread; with an empty shader cache (a first
// start, a driver update) that takes 0.1 to 1.4 s a model, and all of them in one frame kept the
// window from answering the desktop. So until every model has been drawn once, each frame draws the
// models drawn before and a few new ones, out of sight under the world view's loading notice, and
// the world's objects are not drawn. The UI thread answers the desktop between frames.
var models = modelWarmup{batch: 1}

// fastFrame is a frame interval short enough that the last new models came from the cache, so the
// next frame may take twice as many.
const fastFrame = 100 * time.Millisecond

type modelWarmup struct {
	mu     sync.Mutex
	warmed int       // object shaders 0 to warmed-1 (shaders.ObjectShader) have been drawn
	batch  int       // how many new models the next frame draws
	last   time.Time // when the last warm-up frame was drawn
}

// ModelsReady reports whether every object model has been drawn once, so drawing the world will
// not wait on the driver.
func ModelsReady() bool {
	done, total := ModelsWarmed()
	return done >= total
}

// ModelsWarmed reports how many of the object models have been drawn once.
func ModelsWarmed() (done, total int) {
	models.mu.Lock()
	defer models.mu.Unlock()
	return models.warmed, shaders.ObjectShaders
}

// warm draws, 2 px wide at the frame's corner, every model drawn on earlier frames (so a frame in
// the other render pass compiles them too) and the next batch. One new model while frames are slow,
// doubling while they are fast: a warm cache is through in a few frames.
func (w *modelWarmup) warm(cv *paint.Canvas, now time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.warmed >= shaders.ObjectShaders {
		return
	}
	if !w.last.IsZero() {
		if now.Sub(w.last) < fastFrame {
			w.batch = min(2*w.batch, shaders.ObjectShaders)
		} else {
			w.batch = 1
		}
	}
	w.last = now
	upTo := min(w.warmed+w.batch, shaders.ObjectShaders)
	for i := range upTo {
		kind, flags := shaders.ObjectShader(i)
		if sh := shaders.Objects(kind, flags); sh != nil {
			cv.DrawShader(geom.Rect{W: 2, H: 2}, paint.ShaderCall{Shader: sh, Params: paint.ShaderParams{kind, 1, 0, 0, 0, 0, 0, flags}})
		}
	}
	w.warmed = upTo
}

// SetModelsWarmed sets how many object models count as drawn, for tests, whose frames never reach
// a driver: ObjectShaders or more makes the world draw at once, 0 starts the warm-up again.
func SetModelsWarmed(n int) {
	models.mu.Lock()
	defer models.mu.Unlock()
	models.warmed = min(n, shaders.ObjectShaders)
	models.batch, models.last = 1, time.Time{}
}
