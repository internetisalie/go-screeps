package ui

import (
	"errors"
	"fmt"
	"testing"

	"github.com/bankai-tensei/gowaku/gowakutest"
	"github.com/bankai-tensei/gowaku/semantics"
)

func TestConsoleTranscript(t *testing.T) {
	var log []consoleEntry
	if _, ok := consoleBegin(log, "Bot", "  "); ok {
		t.Fatal("a blank command must not run")
	}
	log, ok := consoleBegin(log, "Bot", " Game.time ")
	if !ok || len(log) != 1 || log[0].cmd != "Game.time" || !log[0].running {
		t.Fatalf("begin = %+v, %v", log, ok)
	}
	if again, ok := consoleBegin(log, "Bot", "1"); ok || len(again) != 1 {
		t.Fatal("a second command must wait for the running one")
	}
	log = consoleFinish(log, "42", nil)
	if e := log[0]; e.running || e.failed || e.out != "42" {
		t.Fatalf("finish = %+v", e)
	}
	if again := consoleFinish(log, "late", nil); again[0].out != "42" {
		t.Fatal("finish must only settle a running command")
	}

	log, _ = consoleBegin(log, "Bot", "print(1) error('x')")
	log = consoleFinish(log, "1", errors.New("boom"))
	if e := log[1]; !e.failed || e.out != "1\nboom" {
		t.Fatalf("failed command = %+v; want its output, then the error", e)
	}

	checkConsoleKeepsRecent(t, log)
}

// checkConsoleKeepsRecent runs consoleKeep+5 more commands after the two in
// log and checks that the transcript keeps only the latest consoleKeep.
func checkConsoleKeepsRecent(t *testing.T, log []consoleEntry) {
	t.Helper()
	for i := range consoleKeep + 5 {
		log, _ = consoleBegin(log, "Bot", fmt.Sprint(i))
		log = consoleFinish(log, "", nil)
	}
	if len(log) != consoleKeep || log[0].cmd != "5" || log[len(log)-1].cmd != fmt.Sprint(consoleKeep+4) {
		t.Fatalf("transcript keeps %d entries from %q to %q", len(log), log[0].cmd, log[len(log)-1].cmd)
	}
}

// The Console pane keeps what the user typed in the model, so a page switch
// loses neither the command nor the Memory search, and Clear empties the
// transcript the viewer keeps.
func TestConsolePane(t *testing.T) {
	m := &consoleModel{entries: []consoleEntry{{bot: "Bot", cmd: "Game.time", out: "42"}}}
	m.memory.reset("Bot") // as the pane does after its first build
	opts := gowakutest.Options{Fonts: testFonts, Width: 1100, Height: 500, Theme: viewerTheme(), Dark: true}
	tt := gowakutest.New(t, consolePane{model: m, bot: "Bot"}, opts)
	shows := func(tt *gowakutest.Tester, label string) bool { _, ok := tt.Find(label); return ok }
	if !shows(tt, "Bot> Game.time") || !shows(tt, "42") || !shows(tt, "Console · Bot") || !shows(tt, "Memory · Bot") {
		t.Fatalf("pane:\n%s", tt.Dump())
	}
	tt.Tap("Lua console")
	tt.Type("Memory.rooms")
	tt.Tap("Go to a Memory path")
	tt.Type("rooms")
	if m.draft != "Memory.rooms" || m.memory.search != "rooms" {
		t.Errorf("draft %q, search %q", m.draft, m.memory.search)
	}
	tt2 := gowakutest.New(t, consolePane{model: m, bot: "Bot"}, opts)
	for label, want := range map[string]string{"Lua console": "Memory.rooms", "Go to a Memory path": "rooms"} {
		if n, ok := tt2.FindRole(semantics.RoleTextField, label); !ok || n.Value != want {
			t.Errorf("%s after a rebuild: %+v\n%s", label, n, tt2.Dump())
		}
	}
	tt2.Tap("Clear")
	if len(m.entries) != 0 || shows(tt2, "Bot> Game.time") {
		t.Errorf("clear: %v\n%s", m.entries, tt2.Dump())
	}
}

// A command's result lands in the model while no Console pane shows it.
func TestConsoleModelUpdatesUnmounted(t *testing.T) {
	var m consoleModel
	m.update(func() { m.entries = consoleFinish([]consoleEntry{{cmd: "x", running: true}}, "1", nil) })
	if len(m.entries) != 1 || m.entries[0].out != "1" || m.entries[0].running {
		t.Errorf("entries %+v", m.entries)
	}
}
