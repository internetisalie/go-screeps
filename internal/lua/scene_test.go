package lua

import (
	"testing"

	"go-screeps/bots"
	"go-screeps/internal/engine"
)

const sceneSrc = `
local function helper() end

-- not a scene's comment: a blank line follows

-- Scene: Running factory
-- Topic: Industry
-- Camera: w9n7 24 21
-- RCL 7 colony making wire.
-- It sells it.
function scene_running_factory()
    sim.room("W9N7", { sources = { { 10, 10 } }, controller = { 25, 8 } })
    sim.bot("Starter", "starter", "W9N7", { spawn = { 25, 25 } })
end

-- Camera: W8N7
scene_two_bots = function() end

function scene_bare() end

-- Icon: flask
-- Camera: w9n7 Lab
function scene_labs() end

function test_not_a_scene() end
`

func TestScenesReadTheirComments(t *testing.T) {
	got := Scenes([]byte(sceneSrc))
	want := []Scene{
		{
			Func: "scene_running_factory", Line: 11, Title: "Running factory", Topic: "Industry",
			Blurb: "RCL 7 colony making wire", About: "RCL 7 colony making wire. It sells it.", Room: "W9N7", X: 24, Y: 21,
		},
		{Func: "scene_two_bots", Line: 17, Title: "two bots", Topic: "Other", Room: "W8N7", X: 25, Y: 25},
		{Func: "scene_bare", Line: 19, Title: "bare", Topic: "Other"},
		{Func: "scene_labs", Line: 23, Title: "labs", Topic: "Other", Icon: "flask", Room: "W9N7", Target: "lab", X: 25, Y: 25},
	}
	if len(got) != len(want) {
		t.Fatalf("Scenes = %+v, want %d scenes", got, len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("scene %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestBuildSceneBuildsTheWorldAndNamesItsBots(t *testing.T) {
	runner := NewLocalRunner(engine.NewWorld(), "")
	defer runner.Close()
	codes := map[string]ScenarioBot{"starter": {FS: bots.StarterFS, Subdir: "starter"}}
	got, err := BuildScene(runner, "x.lua", []byte(sceneSrc), "scene_running_factory", codes, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != (SceneBot{User: "Starter", Code: "starter", Room: "W9N7"}) {
		t.Errorf("bots = %+v, want Starter on starter in W9N7", got)
	}
	if runner.World().GetRoom("W9N7") == nil {
		t.Error("the scene built no W9N7")
	}
	if _, err := BuildScene(runner, "x.lua", []byte(sceneSrc), "test_not_a_scene", codes, nil); err == nil {
		t.Error("BuildScene ran a test")
	}
}
