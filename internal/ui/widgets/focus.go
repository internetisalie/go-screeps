package widgets

import (
	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
)

// FocusFirst gives the keyboard to the first control in Child when it is first laid out. A dialog
// lets a focus taken inside it during its first layout stand over its own (gowaku ADR 0126). It is
// for a WideButton: interact.Pressable has no Autofocus, as control.Button has.
type FocusFirst struct{ Child core.Widget }

// Key implements core.Widget.
func (FocusFirst) Key() core.Key { return nil }

// CreateRenderObject implements core.RenderWidget.
func (FocusFirst) CreateRenderObject() core.RenderObject { return &renderFocusFirst{} }

// UpdateRenderObject implements core.RenderWidget.
func (FocusFirst) UpdateRenderObject(core.RenderObject) {}

// ChildWidget implements core.SingleChildWidget.
func (f FocusFirst) ChildWidget() core.Widget { return f.Child }

type renderFocusFirst struct {
	layout.RenderProxy
	done bool
}

// Layout implements core.RenderObject.
func (r *renderFocusFirst) Layout(c layout.Constraints) geom.Size {
	sz := r.RenderProxy.Layout(c)
	if !r.done {
		r.done = true
		if t := firstFocusable(r); t != nil {
			t.(interface{ RequestFocus() }).RequestFocus()
		}
	}
	return sz
}

// firstFocusable is the first object at or below ro, depth first, that takes the keyboard.
func firstFocusable(ro core.RenderObject) core.FocusTarget {
	if t, ok := ro.(core.FocusTarget); ok && t.CanFocus() {
		return t
	}
	for i := range ro.ChildCount() {
		if t := firstFocusable(ro.ChildAt(i)); t != nil {
			return t
		}
	}
	return nil
}
