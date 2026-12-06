package lua

import (
	"strings"
	"testing"
)

// Each message is one golua actually produced for a broken bot; the hint
// must be the one written for it, not a later, vaguer match.
func TestExplainErrorMatchesRealMessages(t *testing.T) {
	cases := []struct{ msg, want string }{
		{"main.lua:2: attempt to index a nil value", "died or went out of sight"},
		{"main.lua:2: attempt to index a string value", "Game.getObjectById"},
		{"main.lua:2: attempt to call a nil value", "creep:moveTo"},
		{"main.lua:2: attempt to call a table value", "called like a function"},
		{"main.lua:2: attempt to perform arithmetic on a nil value", "(memory.count or 0)"},
		{"main.lua:2: attempt to perform arithmetic on a string value", "tonumber"},
		{"main.lua:2: attempt to concatenate a nil value", "tostring"},
		{"main.lua:2: attempt to compare a nil value with a number value", "(x or 0)"},
		{"main.lua:2: attempt to get length of a nil value", "(list or {})"},
		{"CPU limit exceeded (20 CPU); turn stopped, Memory changes discarded", "loop that never ends"},
		{"Go panic in host API: runtime error; Memory changes discarded", "bug in go-screeps"},
		{"table: 0x6ae2745f220", "error(\"what went wrong\")"},
		{`require("roles.miner"): roles/miner.lua does not exist`, "roles/miner.lua"},
		{"compile main.lua: main.lua:4:1: expected 'end' near <eof>", "has no end"},
		{"main.lua:2:6: invalid token: illegal character near '!'", "~="},
		{"main.lua:3:3: expected '=' near '+'", "no +="},
		{"main.lua:2:11: unexpected symbol near '='", "could not read this line"},
	}
	for _, c := range cases {
		if got := ExplainError(c.msg); !strings.Contains(got, c.want) {
			t.Errorf("ExplainError(%q) = %q, want it to mention %q", c.msg, got, c.want)
		}
	}
	if got := ExplainError("no target in W3N3"); got != "" {
		t.Errorf("a bot's own error message got a hint: %q", got)
	}
}

// A failing turn's log entry carries the line it failed on and a hint.
func TestBotLogErrorHasSourceAndHint(t *testing.T) {
	runner, vm := logRunner(t, map[string]string{"main.lua": `
return function(game, memory)
    local spawn = nil
    local name = spawn.name
end
`})
	runner.StepTick()
	e := lastEntry(t, vm, notSystem)
	if e.Source != "main.lua:4: local name = spawn.name" {
		t.Errorf("Source = %q", e.Source)
	}
	if !strings.Contains(e.Hint, "nil") {
		t.Errorf("Hint = %q", e.Hint)
	}
}

// An error whose message names no line takes it from the innermost frame.
func TestBotLogErrorSourceFromTrace(t *testing.T) {
	runner, vm := logRunner(t, map[string]string{"main.lua": `
return function(game, memory)
    error({})
end
`})
	runner.StepTick()
	e := lastEntry(t, vm, notSystem)
	if e.Source != "main.lua:3: error({})" || !strings.Contains(e.Hint, "with a table") {
		t.Errorf("message %q source %q hint %q trace %q", e.Message, e.Source, e.Hint, e.Trace)
	}
}
