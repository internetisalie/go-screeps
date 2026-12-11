package ui

import (
	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/widgets/basic"
)

// fitScroll is a Scroll no taller than its content. A Scroll takes all the
// height it is given, so in a column with room to spare a short card would
// leave a gap under it; this one shrinks to the card and scrolls only what
// does not fit.
type fitScroll struct {
	core.StatefulBase
	Controller *basic.ScrollController
	Child      core.Widget
}

// CreateState implements core.StatefulWidget.
func (fitScroll) CreateState() core.State { return &fitScrollState{} }

// fitScrollState keeps the content's height from layout to layout: the
// measure inside the Scroll writes it, the cap outside reads it.
type fitScrollState struct {
	core.StateOf[fitScroll]
	height float32
}

func (s *fitScrollState) Build(core.BuildContext) core.Widget {
	w := s.Widget()
	return capHeight{height: &s.height, Child: basic.Scroll{Controller: w.Controller, Child: measureHeight{height: &s.height, Child: w.Child}}}
}

// measureHeight records its child's height.
type measureHeight struct {
	height *float32
	Child  core.Widget
}

// Key implements core.Widget.
func (measureHeight) Key() core.Key { return nil }

// CreateRenderObject implements core.RenderWidget.
func (m measureHeight) CreateRenderObject() core.RenderObject {
	return &renderMeasureHeight{height: m.height}
}

// UpdateRenderObject implements core.RenderWidget.
func (m measureHeight) UpdateRenderObject(ro core.RenderObject) {
	ro.(*renderMeasureHeight).height = m.height
}

// ChildWidget implements core.SingleChildWidget.
func (m measureHeight) ChildWidget() core.Widget { return m.Child }

type renderMeasureHeight struct {
	layout.RenderProxy
	height *float32
}

// Layout implements core.RenderObject.
func (r *renderMeasureHeight) Layout(c layout.Constraints) geom.Size {
	sz := r.RenderProxy.Layout(c)
	*r.height = sz.H
	return sz
}

// capHeight lays its child out in what it is given, then again no taller
// than height, when height is the smaller.
type capHeight struct {
	height *float32
	Child  core.Widget
}

// Key implements core.Widget.
func (capHeight) Key() core.Key { return nil }

// CreateRenderObject implements core.RenderWidget.
func (h capHeight) CreateRenderObject() core.RenderObject { return &renderCapHeight{height: h.height} }

// UpdateRenderObject implements core.RenderWidget.
func (h capHeight) UpdateRenderObject(ro core.RenderObject) {
	r := ro.(*renderCapHeight)
	if r.height != h.height {
		r.height = h.height
		r.MarkNeedsLayout()
	}
}

// ChildWidget implements core.SingleChildWidget.
func (h capHeight) ChildWidget() core.Widget { return h.Child }

type renderCapHeight struct {
	layout.RenderProxy
	height *float32
}

// Layout implements core.RenderObject.
func (r *renderCapHeight) Layout(c layout.Constraints) geom.Size {
	sz := r.RenderProxy.Layout(c)
	if h := max(*r.height, c.MinH); h < sz.H {
		capped := c
		capped.MaxH = h
		sz = r.RenderProxy.Layout(capped)
	}
	return sz
}
