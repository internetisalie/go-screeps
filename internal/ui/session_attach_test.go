package ui

import (
	"path/filepath"
	"testing"
	"time"

	"go-screeps/internal/lua"
	"go-screeps/internal/presets"
)

// A duel launch starts the same players on the same scripts as sim-bench, and its save reopens
// with the bots as they were left: here the raider removed and the starter's script replaced.
func TestOpenLocalStartsAndRestoresTheDuel(t *testing.T) {
	var s viewerSession
	v := localLaunch{
		source: generatedWorld{}, bots: embeddedBots{rival: "W9N8"}, statePath: filepath.Join(t.TempDir(), "world.json"),
		tickPeriod: time.Hour, seed: 5,
	}
	runner, _ := s.openLocal(v, "W9N7", true)
	scripts := map[string]string{}
	for _, vm := range runner.Bots() {
		scripts[vm.Username] = vm.Script().Embedded
	}
	if len(scripts) != 2 || scripts[presets.HomePlayer] != "starter" || scripts[presets.RivalPlayer] != "raider" {
		t.Fatalf("the duel's bots: %v", scripts)
	}
	if err := runner.RemoveBot(presets.RivalPlayer); err != nil {
		t.Fatal(err)
	}
	if err := runner.ReplaceBotScript(presets.HomePlayer, lua.BotScript{Embedded: "merchant"}); err != nil {
		t.Fatal(err)
	}
	if err := runner.SaveState(v.statePath); err != nil {
		t.Fatal(err)
	}

	runner, _ = s.openLocal(v, "W9N7", false)
	t.Cleanup(runner.Close)
	if b := runner.Bots(); len(b) != 1 || b[0].Username != presets.HomePlayer || b[0].Script().Embedded != "merchant" {
		t.Errorf("reopened with %d bots, want the hivemind on the merchant script alone", len(b))
	}
	if len(s.warnings) != 0 {
		t.Errorf("warnings %q", s.warnings)
	}
}
