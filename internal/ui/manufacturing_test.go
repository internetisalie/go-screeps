package ui

import (
	"maps"
	"strings"
	"testing"

	"github.com/bankai-tensei/gowaku/geom"
	"github.com/bankai-tensei/gowaku/gowakutest"

	"go-screeps/bots"
	"go-screeps/internal/engine"
	"go-screeps/internal/lua"
)

func states(working, noInput int32) [engine.ProducerStates]int32 {
	var s [engine.ProducerStates]int32
	s[engine.ProducerWorking], s[engine.ProducerNoInput] = working, noInput
	return s
}

// A summary counts what a producer made and used since the last sample at or before the window's
// start, its states inside the window, and its output in columns by when it was made.
func TestSummarizeProducers(t *testing.T) {
	factory := factoryHistory()
	gone := lua.ProducerHistory{ProducerStatus: engine.ProducerStatus{Key: "old"}, Samples: []lua.ManufacturingSample{{Tick: 900}}}
	sums := summarizeProducers([]lua.ProducerHistory{factory, gone}, 1000)
	if len(sums) != 1 {
		t.Fatalf("%d summaries, want the factory alone: a producer with no sample in the window is left out", len(sums))
	}
	s := sums[0]
	if !maps.Equal(s.made, map[string]int{"wire": 60, "utrium_bar": 100}) || !maps.Equal(s.used, map[string]int{"U": 500}) {
		t.Errorf("made %v, used %v; want 60 wire and 100 bars from 500 U since t1000", s.made, s.used)
	}
	if s.states != states(4, 16) || s.utilisation() != .2 {
		t.Errorf("states %v, utilisation %v; want 4 working of 20", s.states, s.utilisation())
	}
	if s.from != 1000 || s.to != 2000 || len(s.buckets) != manufacturingBuckets {
		t.Errorf("window t%d–t%d in %d columns", s.from, s.to, len(s.buckets))
	}
	if b := s.buckets[(1500-1000-1)*manufacturingBuckets/1000]; !maps.Equal(b, map[string]int{"wire": 60, "utrium_bar": 100}) {
		t.Errorf("the t1500 column %v, want what was made since t1000", b)
	}
	if got := s.idleText(); got != "no input 80%" {
		t.Errorf("idle %q, want no input 80%%", got)
	}
	if got := s.products(); len(got) != 2 || got[0] != "utrium_bar" {
		t.Errorf("products %v, want utrium_bar first, most made", got)
	}
	// With the whole history in the window, counters start at the first sample.
	if all := summarizeProducers([]lua.ProducerHistory{factory}, 10000)[0]; all.made["wire"] != 120 || all.states != states(22, 18) {
		t.Errorf("whole history: made %v, states %v", all.made, all.states)
	}
}

// A summary counts what was made in the window before when the history reaches back to its start.
func TestSummarizeWindowBefore(t *testing.T) {
	factory := factoryHistory()
	if s := summarizeProducers([]lua.ProducerHistory{factory}, 1000)[0]; s.hasPrev {
		t.Error("a window before t1000 with history only from t500")
	}
	// The last 500 ticks made nothing; the 500 before them, 60 wire and 100 bars.
	if half := summarizeProducers([]lua.ProducerHistory{factory}, 500)[0]; !half.hasPrev || len(half.made) != 0 || !maps.Equal(half.prev, map[string]int{"wire": 60, "utrium_bar": 100}) {
		t.Errorf("last 500 ticks: made %v, before %v (%v)", half.made, half.prev, half.hasPrev)
	}
}

// factoryHistory is a factory sampled every 500 ticks from t500 to t2000.
func factoryHistory() lua.ProducerHistory {
	return lua.ProducerHistory{
		ProducerStatus: engine.ProducerStatus{Key: "f1", Kind: engine.ProducerFactory, Room: "W9N7", Making: "wire"},
		Samples: []lua.ManufacturingSample{
			{Tick: 500, Made: map[string]int{"wire": 40}, Used: map[string]int{"U": 100}, States: states(10, 0)},
			{Tick: 1000, Made: map[string]int{"wire": 100}, Used: map[string]int{"U": 300}, States: states(8, 2)},
			{Tick: 1500, Made: map[string]int{"wire": 160, "utrium_bar": 100}, Used: map[string]int{"U": 800}, States: states(4, 6)},
			{Tick: 2000, Made: map[string]int{"wire": 160, "utrium_bar": 100}, Used: map[string]int{"U": 800}, States: states(0, 10)},
		},
	}
}

func TestManufacturingTotals(t *testing.T) {
	sums := []producerSummary{
		{ProducerStatus: engine.ProducerStatus{Kind: engine.ProducerFactory}, made: map[string]int{"wire": 60, "utrium_bar": 100}, states: states(3, 1)},
		{ProducerStatus: engine.ProducerStatus{Kind: engine.ProducerLabs}, made: map[string]int{"KH": 40}, states: states(5, 7)},
		{ProducerStatus: engine.ProducerStatus{Kind: engine.ProducerDeposit}, made: map[string]int{"mist": 90}, states: states(0, 100)},
	}
	got := totalManufacturing(sums)
	if got.commodities != 160 || got.compounds != 40 || !maps.Equal(got.harvested, map[string]int{"mist": 90}) || got.utilisation != .5 {
		t.Errorf("totals %+v, want 160 commodities, 40 compounds, 90 mist, half the factory and lab ticks worked", got)
	}
	if u := totalManufacturing(nil).utilisation; u != -1 {
		t.Errorf("utilisation with no ticks %v, want -1", u)
	}
}

func TestManufacturingText(t *testing.T) {
	if got := countsText(map[string]int{"energy": 200, "U": 500, "H": 200, "O": 5}, 3); got != "500 U · 200 H · 200 energy" {
		t.Errorf("counts %q", got)
	}
	if got := countsText(nil, 2); got != "—" {
		t.Errorf("no counts %q", got)
	}
	if got := sharePercent(.004); got != "<1%" {
		t.Errorf("a sliver %q, want <1%%", got)
	}
	s := producerSummary{states: states(0, 0)}
	s.states[engine.ProducerNoEnergy], s.states[engine.ProducerNoInput], s.states[engine.ProducerWorking] = 1, 3, 6
	if got := s.idleText(); got != "no input 30% · no energy 10%" {
		t.Errorf("idle %q", got)
	}
	if sh := s.shares(); sh[0].state != engine.ProducerWorking {
		t.Errorf("shares %v, want working first", sh)
	}
	if got := producerName(engine.ProducerStatus{Kind: engine.ProducerLabs, Labs: 6}); got != "Labs ×6" {
		t.Errorf("name %q", got)
	}
}

// The Manufacturing page shows the picked player's producers in its table, the first in detail,
// and the window can be widened.
func TestManufacturingPage(t *testing.T) {
	e, err := findScene("scene_labs_reacting")
	if err != nil {
		t.Fatal(err)
	}
	runner := lua.NewLocalRunner(engine.NewWorld(), "")
	defer runner.Close()
	runner.SetEmbeddedScripts(bots.Script)
	if _, err := lua.BuildScene(runner, e.path, e.src, e.Func, sceneBots(), nil); err != nil {
		t.Fatal(err)
	}
	for range 40 {
		runner.StepTick()
	}
	var m coloniesModel
	tt := gowakutest.New(t, coloniesPane{model: &m, runner: runner, manufacturing: true}, gowakutest.Options{Fonts: testFonts, Width: 1400, Height: 900, Theme: viewerTheme(), Dark: true})
	dump := tt.Dump()
	for _, want := range []string{"Manufacturing · Starter", "Compounds reacted", "Labs ×3", "KH", "Labs ×3 · W9N7", "Working"} {
		if !strings.Contains(dump, want) {
			t.Errorf("no %q:\n%s", want, dump)
		}
	}
	tt.Tap("10,000 ticks")
	if m.manufacturingWindow != 1 {
		t.Errorf("window %d after picking 10,000 ticks, want 1", m.manufacturingWindow)
	}
}

// Stacked products that share a resource colour are drawn apart.
func TestSeriesColor(t *testing.T) {
	th := viewerTheme().Dark
	sty := styleOf(th)
	first := seriesColor(sty, "KH", nil)
	if first != resourceInkOf(sty, "KH") {
		t.Errorf("the first series has %v, want its resource colour", first)
	}
	if second := seriesColor(sty, "GH", []geom.Color{first}); second == first {
		t.Errorf("a second series in the same colour %v", second)
	}
}

func TestWindowChange(t *testing.T) {
	for _, c := range []struct {
		now, prev int
		has       bool
		want      string
	}{{112, 100, true, "+12%"}, {58, 100, true, "−42%"}, {50, 0, true, ""}, {50, 100, false, ""}} {
		if got, ok := windowChange(c.now, c.prev, c.has); got != c.want || ok != (c.want != "") {
			t.Errorf("windowChange(%d, %d, %v) = %q, %v; want %q", c.now, c.prev, c.has, got, ok, c.want)
		}
	}
	sums := []producerSummary{
		{ProducerStatus: engine.ProducerStatus{Kind: engine.ProducerFactory}, made: map[string]int{"wire": 30}, prev: map[string]int{"wire": 20}, hasPrev: true},
		{ProducerStatus: engine.ProducerStatus{Kind: engine.ProducerLabs}, prev: map[string]int{"KH": 40}},
		{ProducerStatus: engine.ProducerStatus{Kind: engine.ProducerDeposit}, prev: map[string]int{"mist": 7}},
	}
	if got := totalManufacturing(sums); !got.hasPrev || got.prevCommodities != 20 || got.prevCompounds != 40 || got.prevHarvested != 7 {
		t.Errorf("totals before %+v", got)
	}
}

func TestCrewAndAxis(t *testing.T) {
	if crewText(0) != "—" || crewText(1) != "1 harvester" || crewText(3) != "3 harvesters" {
		t.Errorf("crew %q %q %q", crewText(0), crewText(1), crewText(3))
	}
	for v, want := range map[float32]int{0: 4, 5: 8, 40: 60, 41: 60, 100: 120, 1000: 1200, 3: 4} {
		if got := axisTop(v); got != want {
			t.Errorf("axisTop(%v) = %d, want %d", v, got, want)
		}
	}
}
