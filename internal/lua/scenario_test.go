package lua

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go-screeps/bots"
)

// TestScenarios runs every test_* function of the Lua scenarios in bots/scenarios.
func TestScenarios(t *testing.T) {
	files, err := filepath.Glob("../../bots/scenarios/*.lua")
	if err != nil || len(files) == 0 {
		t.Fatalf("no scenario files: %v", err)
	}
	codes := map[string]ScenarioBot{
		"starter":  {FS: bots.StarterFS, Subdir: "starter"},
		"raider":   {FS: bots.RaiderFS, Subdir: "raider"},
		"merchant": {FS: bots.MerchantFS, Subdir: "merchant"},
	}
	for _, path := range files {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		tests := ScenarioTests(src)
		if len(tests) == 0 {
			t.Errorf("%s: no test_ functions", path)
		}
		for _, st := range tests {
			t.Run(strings.TrimSuffix(filepath.Base(path), ".lua")+"/"+st.Name, func(t *testing.T) {
				t.Parallel()
				var log strings.Builder
				if err := RunScenarioTest(filepath.Base(path), src, st.Name, codes, &log); err != nil {
					t.Fatalf("%v\n%s", err, log.String())
				}
			})
		}
	}
}

// The sim module reports misuse and failed assertions as test failures with the scenario's
// file and line.
func TestScenarioFailuresCarryLocation(t *testing.T) {
	src := []byte(`
function test_bad_room()
    sim.room("nowhere")
end

function test_assert()
    sim.room("W1N1")
    assert(sim.get("ghost") ~= nil, "no ghost")
end

function test_must()
    sim.room("W1N1")
    sim.must("ghost")
end
`)
	for name, want := range map[string]string{
		"test_bad_room": `s.lua:3: sim.room: invalid room name "NOWHERE"`,
		"test_assert":   "s.lua:8: no ghost",
		"test_must":     `s.lua:13: sim.must: no creep named "ghost"`,
	} {
		err := RunScenarioTest("s.lua", src, name, nil, nil)
		if err == nil || err.Error() != want {
			t.Errorf("%s: error %v, want %q", name, err, want)
		}
	}
	if got := ScenarioTests(src); len(got) != 3 || got[0] != (ScenarioTest{"test_bad_room", 2}) || got[1] != (ScenarioTest{"test_assert", 6}) {
		t.Errorf("ScenarioTests = %+v", got)
	}
}
