package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"go-screeps/internal/iso"
	"go-screeps/internal/iso/shaders"

	"github.com/bankai-tensei/gowaku/gowakutest"
)

// While the object models compile, the World page shows only the loading card, after
// loadingNoticeDelay, with the count and the next model's name; once they are ready it shows the
// world's controls.
func TestWorldLoadingNotice(t *testing.T) {
	t.Cleanup(func() { iso.SetModelsWarmed(shaders.ObjectShaders) })
	iso.SetModelsWarmed(3)
	sc, _, _ := testScene(t)
	sc.openedAt = time.Now()
	var m worldModel
	opts := gowakutest.Options{Fonts: testFonts, Width: 1280, Height: 800, Theme: viewerTheme(), Dark: true}
	tt := gowakutest.New(t, worldHost{model: &m, scene: sc}, opts)
	// Each test frame draws the world, which warms the next models, so the count moves on.
	notice := func() bool { return strings.Contains(tt.Dump(), "Loading 3D models") }
	if notice() {
		t.Errorf("notice shown before %v:\n%s", loadingNoticeDelay, tt.Dump())
	}
	// The bot card names its home room; the room watermark would be a second W1N1.
	if n := len(tt.FindAll("W1N1")); n != 1 {
		t.Errorf("%d W1N1 labels while loading, want the bot card's alone (no watermark over the cover):\n%s", n, tt.Dump())
	}

	sc.update(func() { sc.openedAt = time.Now().Add(-loadingNoticeDelay) })
	tt.Pump()
	dump := tt.Dump()
	if want := fmt.Sprintf(" / %d", shaders.ObjectShaders); !notice() || !strings.Contains(dump, want) {
		t.Errorf("no loading count after the delay:\n%s", dump)
	}
	named := false
	for i := range shaders.ObjectShaders {
		named = named || strings.Contains(dump, `"`+shaders.ObjectShaderName(i)+`"`)
	}
	if !named {
		t.Errorf("no model named on the loading card:\n%s", dump)
	}

	iso.SetModelsWarmed(shaders.ObjectShaders)
	sc.update(func() {})
	tt.Pump()
	if notice() {
		t.Errorf("notice still shown with the models ready:\n%s", tt.Dump())
	}
	if _, ok := tt.Find("Reset"); !ok {
		t.Errorf("no world controls with the models ready:\n%s", tt.Dump())
	}
	if n := len(tt.FindAll("W1N1")); n != 2 {
		t.Errorf("%d W1N1 labels with the models ready, want the card's and the watermark", n)
	}
}

// The simulation waits for the models while the World page shows, and starts when they are ready
// or another page is shown.
func TestSimHeldForModels(t *testing.T) {
	t.Cleanup(func() { iso.SetModelsWarmed(shaders.ObjectShaders) })
	for _, tc := range []struct {
		name  string
		ready bool
		page  viewerPage
		want  bool
	}{
		{"loading on World", false, worldPage, false},
		{"ready on World", true, worldPage, true},
		{"loading on Logs", false, logsPage, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sc, _, _ := testScene(t)
			sc.session.appCtx = t.Context()
			t.Cleanup(func() {
				if sc.session.simCancel != nil {
					sc.session.simCancel()
				}
			})
			iso.SetModelsWarmed(0)
			if tc.ready {
				iso.SetModelsWarmed(shaders.ObjectShaders)
			}
			s := &viewerState{page: tc.page}
			s.session = sc.session
			s.simHeld = true
			s.releaseSim()
			if started := s.session.simCancel != nil; started != tc.want || s.simHeld == tc.want {
				t.Errorf("started %v, held %v; want started %v", started, s.simHeld, tc.want)
			}
			if s.session.simCancel != nil {
				s.session.simCancel()
			}
		})
	}
}
