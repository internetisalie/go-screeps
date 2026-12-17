package ui

import (
	"fmt"
	"testing"

	"go-screeps/internal/lua"

	"github.com/bankai-tensei/gowaku/core"
	"github.com/bankai-tensei/gowaku/gowakutest"
)

// bannerHost stands in for the viewer: it rebuilds the banners with what
// failures holds when refresh is called, as a new snapshot does.
type bannerHost struct {
	core.StatefulBase
	failures *[]lua.TurnFailure
	refresh  *func()
	openLogs func(string)
}

func (bannerHost) CreateState() core.State { return &bannerHostState{} }

type bannerHostState struct{ core.StateOf[bannerHost] }

func (h *bannerHostState) InitState() { *h.Widget().refresh = func() { h.SetState(func() {}) } }

func (h *bannerHostState) Build(core.BuildContext) core.Widget {
	return failureBanners{failures: *h.Widget().failures, openLogs: h.Widget().openLogs}
}

func testFailure(bot string, id uint64, count int, frames int) lua.TurnFailure {
	var trace []string
	for i := range frames {
		trace = append(trace, fmt.Sprintf("main.lua:%d: in function 'f%d'", 10+i, i))
	}
	return lua.TurnFailure{
		ID: id, FirstTick: 10, Count: count, Ongoing: true,
		Entry: lua.LogEntry{Seq: id + uint64(count) - 1, Tick: 10 + int64(count) - 1, Level: lua.LogError, Bot: bot, Message: "main.lua:10: boom " + bot, Trace: trace},
	}
}

// A failing bot gets a banner with its error and the top of its stack. Copy
// error copies all of it, Logs opens the bot's log, and Dismiss hides the
// banner until the bot starts a new run of failures.
func TestFailureBanners(t *testing.T) {
	failures := []lua.TurnFailure{testFailure("Alpha", 5, 3, 6)}
	var refresh func()
	var opened string
	tt := gowakutest.New(t, bannerHost{failures: &failures, refresh: &refresh, openLogs: func(bot string) { opened = bot }},
		gowakutest.Options{Fonts: testFonts, Width: 1100, Height: 400, Theme: viewerTheme(), Dark: true})
	shows := func(label string) bool { _, ok := tt.Find(label); return ok }

	for _, want := range []string{
		"Alpha", "main.lua:10: boom Alpha", "failed 3 turns in a row, t10–t12 · still failing",
		"main.lua:13: in function 'f3'", "… 2 more frames",
	} {
		if !shows(want) {
			t.Fatalf("banner lacks %q:\n%s", want, tt.Dump())
		}
	}
	if shows("main.lua:14: in function 'f4'") {
		t.Errorf("banner shows more than %d frames", bannerTraceFrames)
	}

	tt.Tap("Copy error")
	want := "[Alpha] failed 3 turns in a row, t10–t12 · still failing: main.lua:10: boom Alpha\nstack traceback:\n"
	for i := range 6 {
		want += fmt.Sprintf("\tmain.lua:%d: in function 'f%d'\n", 10+i, i)
	}
	if got := tt.Clipboard(); got != want {
		t.Errorf("Copy error = %q, want %q", got, want)
	}
	tt.Tap("Logs")
	if opened != "Alpha" {
		t.Errorf("Logs opened %q, want Alpha", opened)
	}

	tt.Tap("Dismiss")
	if shows("Copy error") {
		t.Fatalf("banner shows after Dismiss:\n%s", tt.Dump())
	}
	failures[0] = testFailure("Alpha", 5, 4, 6)
	failures[0].Ongoing = false
	refresh()
	tt.Pump()
	if shows("Copy error") {
		t.Errorf("a dismissed run's banner came back when the run grew")
	}

	failures = []lua.TurnFailure{testFailure("Alpha", 9, 1, 0), testFailure("Beta", 7, 1, 1)}
	refresh()
	tt.Pump()
	if n := len(tt.FindAll("Copy error")); n != 2 {
		t.Fatalf("%d banners after Alpha's new run and Beta's first, want 2:\n%s", n, tt.Dump())
	}
	if !shows("failed at t10 · still failing") {
		t.Errorf("a single failure's banner:\n%s", tt.Dump())
	}
}

// botFailures keeps only the bots that have failed.
func TestBotFailures(t *testing.T) {
	sums := []lua.BotSummary{{Username: "Alpha"}, {Username: "Beta", Failure: testFailure("Beta", 3, 1, 0)}}
	if got := botFailures(sums); len(got) != 1 || got[0].Entry.Bot != "Beta" {
		t.Errorf("botFailures = %+v, want Beta's alone", got)
	}
}
