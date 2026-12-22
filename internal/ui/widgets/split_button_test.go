package widgets

import (
	"testing"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/gowakutest"
	"github.com/bankai-tensei/gowaku/semantics"
	"github.com/bankai-tensei/gowaku/widgets/basic"
	"github.com/bankai-tensei/gowaku/widgets/interact"
	"github.com/bankai-tensei/gowaku/widgets/overlay"
)

// split is a Home split button whose caret offers a Grid option; it counts
// presses and flips grid.
type split struct {
	core.StatefulBase
	presses *int
	grid    *bool
}

type splitState struct{ core.StateOf[split] }

func (split) CreateState() core.State { return &splitState{} }

func (s *splitState) Build(core.BuildContext) core.Widget {
	w := s.Widget()
	return basic.Center{Child: SplitIconButton("Home", "Home (F1)", nil, true, func() { s.SetState(func() { *w.presses++ }) }, "Options", []overlay.MenuItem{
		{Action: interact.Action{Label: "Grid", Checkable: true, Checked: *w.grid, OnInvoke: func() { s.SetState(func() { *w.grid = !*w.grid }) }}},
	})}
}

// The button does its own thing; the caret opens the menu, whose item runs.
func TestSplitIconButton(t *testing.T) {
	presses, grid := 0, false
	tt := gowakutest.New(t, split{presses: &presses, grid: &grid}, gowakutest.Options{Fonts: testFonts, Width: 400, Height: 300})
	if _, ok := tt.Find("Grid"); ok {
		t.Fatal("the menu is open before the caret is pressed")
	}
	tt.Tap("Home")
	if presses != 1 {
		t.Errorf("Home pressed %d times", presses)
	}
	tt.Tap("Options")
	tt.Settle()
	if _, ok := tt.Find("Grid"); !ok {
		t.Fatalf("the caret opened no menu:\n%s", tt.Dump())
	}
	tt.Tap("Grid")
	tt.Settle()
	if _, ok := tt.Find("Grid"); ok || !grid || presses != 1 {
		t.Errorf("after Grid: menu open %v, grid %v, presses %d", ok, grid, presses)
	}
	tt.Tap("Options")
	tt.Settle()
	if n, ok := tt.Find("Grid"); !ok || n.State&semantics.Checked == 0 {
		t.Errorf("the menu opened again does not show Grid checked:\n%s", tt.Dump())
	}
}
