package ui

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/gowakutest"
	"github.com/bankai-tensei/gowaku/input"
)

// viewerSizes are the window sizes every page must fit: the smallest the
// window allows (viewerMinSize), the default and a large one.
var viewerSizes = []geom.Size{viewerMinSize, {W: 1280, H: 800}, {W: 1600, H: 1000}}

// Every page of a local simulation lays out without overflow at every size.
// The Go fonts make the layout the same on every machine.
func TestViewerPagesFitEverySize(t *testing.T) {
	if testing.Short() {
		t.Skip("starts a local simulation per size")
	}
	pages := toolbarPages
	for _, size := range viewerSizes {
		t.Run(fmt.Sprintf("%.0fx%.0f", size.W, size.H), func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			local := localLaunch{
				source: generatedWorld{}, bots: embeddedBots{rival: "auto"}, statePath: filepath.Join(t.TempDir(), "world.json"),
				tickPeriod: 20 * time.Millisecond, seed: 1,
			}
			app := viewerApp{room: "W9N7", launch: local, local: local}
			tt := gowakutest.New(t, app, gowakutest.Options{
				Width: size.W, Height: size.H, Theme: viewerTheme(), Dark: true, Fonts: testFonts,
			})
			// Let the colony get going, so the pages have rows and charts to lay out: paused, as the
			// screen follows the ticks a test steps, then playing again.
			tt.Settle()
			tt.Key(input.KeySpace, 0)
			tt.Settle()
			step(tt, func() int { return tickShown(tt) }, 50)
			tt.Key(input.KeySpace, 0)
			tt.Settle()
			for _, p := range pages {
				sc := pageShortcut(p)
				tt.Key(sc.Key, sc.Modifiers)
				tt.Settle()
				for _, w := range tt.Warnings() {
					if w.Kind == gowakutest.WarnOverflow {
						t.Errorf("%s page: %v (%q, %.0f px)", pageInfo[p].name, w, w.Text, w.Amount)
					}
				}
				// Playback runs the game on every page, so the top bar has it on every page.
				if _, ok := tt.Find("Pause (Space)"); !ok {
					t.Errorf("%s page: no Pause in the top bar", pageInfo[p].name)
				}
			}
		})
	}
}
