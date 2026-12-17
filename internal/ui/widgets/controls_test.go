package widgets

import (
	"testing"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/gowakutest"
	"github.com/bankai-tensei/gowaku/input"
	"github.com/bankai-tensei/gowaku/layout"
	"github.com/bankai-tensei/gowaku/semantics"
	"github.com/bankai-tensei/gowaku/widgets/basic"
)

// choice is a segment group of Slow and Fast and a Grid toggle pill.
type choice struct{ core.StatefulBase }

type choiceState struct {
	core.StateBase
	fast, grid bool
}

func (choice) CreateState() core.State { return &choiceState{} }

func (s *choiceState) Build(ctx core.BuildContext) core.Widget {
	th := basic.ThemeOf(ctx)
	set := func(fast bool) func() { return func() { s.SetState(func() { s.fast = fast }) } }
	return basic.Column{Children: []core.Widget{
		SegmentGroup(th, TextSegment(th, "Slow", !s.fast, set(false), geom.Insets{}), TextSegment(th, "Fast", s.fast, set(true), geom.Insets{})),
		Pill(th, nil, "Grid", s.grid, func() { s.SetState(func() { s.grid = !s.grid }) }),
	}}
}

func has(t *testing.T, tt *gowakutest.Tester, label string, state semantics.State) bool {
	t.Helper()
	n, ok := tt.Find(label)
	if !ok {
		t.Fatalf("no %q:\n%s", label, tt.Dump())
	}
	return n.State&state != 0
}

// Segments and pills say which is chosen, answer the keyboard, and ease from
// one look to the next, also when the OS asks for reduced motion: they only
// change colour, and that setting stops movement, not fades.
func TestControlsEaseAndAnswerTheKeyboard(t *testing.T) {
	for _, reduce := range []bool{false, true} {
		tt := gowakutest.New(t, choice{}, gowakutest.Options{Fonts: testFonts, Width: 400, Height: 200, ReduceMotion: reduce})
		tt.Settle()
		if !has(t, tt, "Slow", semantics.Selected) || has(t, tt, "Fast", semantics.Selected) {
			t.Fatal("Slow should start chosen")
		}

		start := tt.Now()
		tt.Tap("Fast")
		tt.Settle()
		took := tt.Now() - start
		if !has(t, tt, "Fast", semantics.Selected) || has(t, tt, "Slow", semantics.Selected) {
			t.Fatal("tapping Fast did not choose it")
		}
		if took < StateDuration {
			t.Errorf("reduce motion %v: the change took %v of animation", reduce, took)
		}

		// Tab reaches the pill; Space toggles it.
		for range 3 {
			if has(t, tt, "Grid", semantics.Focused) {
				break
			}
			tt.Key(input.KeyTab, 0)
			tt.Settle()
		}
		tt.Key(input.KeySpace, 0)
		tt.Settle()
		if !has(t, tt, "Grid", semantics.Checked) {
			t.Errorf("Space on the focused pill did not turn it on:\n%s", tt.Dump())
		}
	}
}

// card is one PressableCard filling a 200 by 80 box at the top left.
type card struct{ core.StatelessBase }

func (card) Build(ctx core.BuildContext) core.Widget {
	th := basic.ThemeOf(ctx)
	return basic.Align{Alignment: layout.AlignTopLeft, Child: basic.SizedBox{
		Width: 200, Height: 80,
		Child: PressableCard(th, "Bot", false, geom.All(8), func() {}, basic.SizedBox{}),
	}}
}

// A pressable card lightens under the pointer, as the pills do.
func TestPressableCardTintsOnHover(t *testing.T) {
	tt := gowakutest.New(t, card{}, gowakutest.Options{Fonts: testFonts, Width: 300, Height: 120})
	tt.Settle()
	luma := func() int {
		c := tt.Screenshot().NRGBAAt(100, 40)
		return int(c.R) + int(c.G) + int(c.B)
	}
	idle := luma()
	tt.Hover("Bot")
	tt.Settle()
	if hover := luma(); hover <= idle {
		t.Errorf("hovered card is no lighter: %d, idle %d", hover, idle)
	}
}
