package ui

import (
	"encoding/json"
	"strings"
	"testing"

	"go-screeps/internal/screeps"

	"github.com/bankai-tensei/gowaku/gowakutest"
)

func TestCreepAssignmentOf(t *testing.T) {
	objs := []screeps.RoomObject{{ID: "site123456789", Type: "constructionSite", X: 12, Y: 30}}
	cases := []struct {
		mem        string
		role, task string
	}{
		{`{"role":"harvester","job":{"action":"harvest","id":"site123456789"}}`, "harvester", "harvest → constructionSite (12, 30)"},
		{`{"role":"builder","builderOrder":{"action":"build","target":"abcdef0123456"}}`, "builder", "build → abcdef01…"},
		{`{"role":"claimer","targetRoom":"W8N7"}`, "claimer", "Heading to W8N7"},
		{`{"role":"pioneer","job":{"action":"build","id":"site123456789"},"targetRoom":"W8N7"}`, "pioneer", "build → constructionSite (12, 30) • for W8N7"},
		{`{"working":true}`, "", ""},
	}
	for _, c := range cases {
		var mem map[string]any
		if err := json.Unmarshal([]byte(c.mem), &mem); err != nil {
			t.Fatal(err)
		}
		if got := creepAssignmentOf(mem, objs); got.role != c.role || got.task != c.task {
			t.Errorf("%s: got %+v, want role %q task %q", c.mem, got, c.role, c.task)
		}
	}
}

// The selection card shows a creep's role and task from its bot's Memory, read through
// MemoryJSON as the card does.
func TestSelectionCardCreepAssignment(t *testing.T) {
	sc, _, _ := testScene(t)
	alpha := ""
	for id, name := range sc.snap.Users {
		if name == "Alpha" {
			alpha = id
		}
	}
	runner := sc.session.localRunner
	if _, err := runner.EvalConsole("Alpha", `Memory.creeps = {x = {role = "miner", job = {action = "harvest", id = "src1"}}}`); err != nil {
		t.Fatal(err)
	}
	creep := screeps.RoomObject{ID: "c1", Type: "creep", Name: "x", User: alpha, X: 5, Y: 5, Hits: 100, HitsMax: 100}
	sc.snap.Objects = append(sc.snap.Objects, creep, screeps.RoomObject{ID: "src1", Type: "source", X: 6, Y: 5})
	sc.cam.SelectedX, sc.cam.SelectedY = 5, 5

	text, err := runner.MemoryJSON("Alpha", creepMemoryPath(creep))
	if err != nil {
		t.Fatal(err)
	}
	var mem map[string]any
	if err := json.Unmarshal([]byte(text), &mem); err != nil {
		t.Fatal(err)
	}
	m := worldModel{creepMem: creepMemoryRead{who: "Alpha\x00x", tick: sc.snap.GameTime, mem: mem}}
	tt := gowakutest.New(t, worldHost{model: &m, scene: sc}, gowakutest.Options{Fonts: testFonts, Width: 1280, Height: 800, Theme: viewerTheme(), Dark: true})
	dump := tt.Dump()
	for _, want := range []string{"Role:", "miner", "Task:", "harvest → source (6, 5)"} {
		if !strings.Contains(dump, want) {
			t.Errorf("card lacks %q:\n%s", want, dump)
		}
	}
}
