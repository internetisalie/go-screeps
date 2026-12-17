package ui

import (
	"slices"
	"testing"

	"go-screeps/internal/lua"

	"github.com/bankai-tensei/gowaku/gowakutest"
	"github.com/bankai-tensei/gowaku/semantics"
)

func TestFilterLogs(t *testing.T) {
	entries := []lua.LogEntry{
		{Seq: 1, Level: lua.LogInfo, Message: "Reloaded scripts", System: true},
		{Seq: 2, Level: lua.LogInfo, Message: "spawning upgrader", Room: "W9N7"},
		{Seq: 3, Level: lua.LogWarn, Message: "Tower: low energy", Room: "W9N8"},
		{Seq: 4, Level: lua.LogError, Message: "attempt to index nil", Trace: []string{"combat.lua:412: in function 'evaluateTargets'"}},
	}
	seqs := func(es []lua.LogEntry) []uint64 {
		var out []uint64
		for _, e := range es {
			out = append(out, e.Seq)
		}
		return out
	}
	for _, c := range []struct {
		name    string
		level   logFilter
		query   string
		cleared uint64
		want    []uint64
	}{
		{"all", logAll, "", 0, []uint64{1, 2, 3, 4}},
		{"info", logInfoOnly, "", 0, []uint64{1, 2}},
		{"warn", logWarnOnly, "", 0, []uint64{3}},
		{"error", logErrorOnly, "", 0, []uint64{4}},
		{"message, any case", logAll, "TOWER", 0, []uint64{3}},
		{"room", logAll, " w9n7 ", 0, []uint64{2}},
		{"traceback", logAll, "evaluateTargets", 0, []uint64{4}},
		{"cleared", logAll, "", 2, []uint64{3, 4}},
		{"all three", logInfoOnly, "spawn", 1, []uint64{2}},
	} {
		if got := seqs(filterLogs(entries, c.level, c.query, c.cleared)); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}

	for _, c := range []struct {
		e    lua.LogEntry
		want string
	}{
		{entries[0], "SYS"},
		{entries[1], "W9N7"},
		{lua.LogEntry{System: true, Room: "W1N1"}, "W1N1"},
		{entries[3], ""},
	} {
		if got := logBadge(c.e); got != c.want {
			t.Errorf("badge of %+v = %q, want %q", c.e, got, c.want)
		}
	}
}

// The Bots rail lists every loaded bot, including one with no turns yet, then
// the NPC scripts.
func TestWorkbenchBotsListsIdleBots(t *testing.T) {
	vms := []*lua.BotVM{{Username: "A"}, nil, {Username: "B"}}
	metrics := []lua.BotMetrics{{Username: "B", Turns: []lua.TurnSample{{}}}, {Username: "Gone"}, {Username: "Invader", NPC: true, Turns: []lua.TurnSample{{}, {}}}}
	got := workbenchBots(vms, []string{"Source Keeper", "Invader"}, metrics)
	if len(got) != 4 || got[0].Username != "A" || len(got[0].Turns) != 0 || got[1].Username != "B" || len(got[1].Turns) != 1 {
		t.Fatalf("bots = %+v", got)
	}
	if !got[2].NPC || got[2].Username != "Source Keeper" || len(got[2].Turns) != 0 || !got[3].NPC || len(got[3].Turns) != 2 {
		t.Fatalf("npc scripts = %+v", got[2:])
	}
}

// Scrolled away from the end, the page keeps showing the lines it had and
// counts the new ones; following, it shows the live log.
func TestHeldLogs(t *testing.T) {
	held := []lua.LogEntry{{Seq: 3}, {Seq: 4}}
	live := []lua.LogEntry{{Seq: 4}, {Seq: 5}, {Seq: 6}} // 3 dropped, 5 and 6 new
	if shown, fresh := heldLogs(live, held, true); len(shown) != 2 || shown[0].Seq != 3 || fresh != 2 {
		t.Errorf("holding: shown %v, fresh %d", shown, fresh)
	}
	if shown, fresh := heldLogs(live, held, false); len(shown) != 3 || fresh != 0 {
		t.Errorf("following: shown %v, fresh %d", shown, fresh)
	}
	if shown, _ := heldLogs(live, nil, true); len(shown) != 3 {
		t.Errorf("holding nothing: shown %v", shown)
	}
}

// The Logs pane runs on its own, as a user drives it: the level filter, the
// search box and Clear act on the model the viewer keeps between pages.
func TestLogsPane(t *testing.T) {
	var m logsModel
	live := []lua.LogEntry{
		{Seq: 1, Tick: 10, Level: lua.LogInfo, Message: "spawning upgrader", Room: "W9N7"},
		{Seq: 2, Tick: 11, Level: lua.LogError, Message: "attempt to index nil"},
	}
	tt := gowakutest.New(t, logsPane{model: &m, bot: "Bot", live: live}, gowakutest.Options{Fonts: testFonts, Width: 900, Height: 500, Theme: viewerTheme(), Dark: true})
	shows := func(label string) bool { _, ok := tt.Find(label); return ok }
	if !shows("spawning upgrader") || !shows("attempt to index nil") || !shows("Logs · Bot") {
		t.Fatalf("pane:\n%s", tt.Dump())
	}
	tt.Tap("Error")
	if m.level != logErrorOnly || shows("spawning upgrader") || !shows("attempt to index nil") {
		t.Errorf("Error filter: level %v\n%s", m.level, tt.Dump())
	}
	tt.Tap("All")
	tt.Tap("Search logs")
	tt.Type("upgrader")
	if m.search != "upgrader" || !shows("spawning upgrader") || shows("attempt to index nil") {
		t.Errorf("search %q:\n%s", m.search, tt.Dump())
	}
	// A page switch takes the pane out of the tree; built again, the box
	// shows the search it still applies.
	tt2 := gowakutest.New(t, logsPane{model: &m, bot: "Bot", live: live}, gowakutest.Options{Fonts: testFonts, Width: 900, Height: 500, Theme: viewerTheme(), Dark: true})
	if n, ok := tt2.FindRole(semantics.RoleTextField, "Search logs"); !ok || n.Value != "upgrader" {
		t.Errorf("search box after a rebuild: %+v\n%s", n, tt2.Dump())
	}
	tt.Tap("Clear")
	if m.cleared["Bot"] != 2 || !shows("No log lines match.") {
		t.Errorf("clear: %v\n%s", m.cleared, tt.Dump())
	}
}
