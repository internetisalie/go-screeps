package main

import (
	"slices"
	"strings"
	"testing"

	"go-screeps/internal/engine"
	"go-screeps/internal/presets"
)

func TestParseSeeds(t *testing.T) {
	got, err := parseSeeds("1-3,7, 9")
	if err != nil || !slices.Equal(got, []int64{1, 2, 3, 7, 9}) {
		t.Fatalf("got %v, %v", got, err)
	}
	for _, bad := range []string{"", "x", "3-1", "1-"} {
		if _, err := parseSeeds(bad); err == nil {
			t.Errorf("%q: want an error", bad)
		}
	}
}

// TestMeasureObserver follows one player's controllers and spawns: levels reached (several in
// one tick), rooms owned, and the tick it lost its last spawn, though it kept the controller.
func TestMeasureObserver(t *testing.T) {
	world := engine.NewWorld()
	world.GenerateRoom("W9N7", 1)
	b := world.GenerateRoom("W9N8", 2).FindController()
	spawn, err := world.SpawnBot("Hivemind", "W9N7")
	if err != nil {
		t.Fatal(err)
	}
	user := spawn.User
	a := world.GetRoom("W9N7").FindController()
	p := &playerMeasure{Name: "Hivemind", id: user, ticks: 2000}
	o := &measureObserver{m: &matchMeasure{Ticks: 2000, Players: []*playerMeasure{p}}, ctrls: map[string]*engine.Entity{}}

	a.User, a.Level = user, 1
	o.observe(world, 0)
	a.Level = 3
	o.observe(world, 10)
	b.User, b.Level = user, 4
	o.observe(world, 20)
	b.Level = 2 // a downgrade does not undo a level reached, nor does regaining it count again
	o.observe(world, 30)
	b.Level = 4
	o.observe(world, 35)
	if want := [9]int{0, 0, 10, 10, 20}; p.RCLAt != want {
		t.Errorf("RCLAt %v, want %v", p.RCLAt, want)
	}
	if p.Rooms != 2 || p.Spawns != 1 || p.LostAt != 0 {
		t.Errorf("rooms %d spawns %d lost at %d, want 2, 1 and never", p.Rooms, p.Spawns, p.LostAt)
	}
	spawn.User = ""
	o.observe(world, 40)
	o.observe(world, 50)
	if p.Rooms != 2 || p.Spawns != 0 || p.LostAt != 40 {
		t.Errorf("rooms %d spawns %d lost at %d, want 2, 0 and 40", p.Rooms, p.Spawns, p.LostAt)
	}
}

func TestMeasureSummary(t *testing.T) {
	m := func(seed int64, rcl3, spawns, lost int, harvested int64) *matchMeasure {
		p := &playerMeasure{Name: "Hivemind", Harvested: harvested, Late: 500, Used: harvested / 2, LateUsed: 250, Rooms: 1, Spawns: spawns, LostAt: lost, ticks: 1000}
		p.RCLAt[3] = rcl3
		return &matchMeasure{Seed: seed, Ticks: 1000, Players: []*playerMeasure{p}}
	}
	matches := []*matchMeasure{m(1, 100, 1, 0, 1000), m(2, 300, 0, 700, 3000), m(3, 0, 1, 0, 8000)}
	s := summarise(matches)
	if len(s) != 1 {
		t.Fatalf("%d summaries", len(s))
	}
	got := s[0]
	if got.rcl[3] != "200(2/3)" || got.rcl[2] != "-" || got.energy != 3 || got.late != 0.5 || got.used != 1.5 || got.lateUsed != 0.25 || got.kept != "2/3" || got.lost != "1/3" {
		t.Errorf("summary %+v", got)
	}
	var out strings.Builder
	printMeasure(&out, matches)
	if !strings.Contains(out.String(), "median Hivemind") || !strings.Contains(out.String(), "200(2/3)") {
		t.Errorf("table:\n%s", out.String())
	}
}

// TestIntegrationPlayMeasure plays a short match: both bots harvest, and the late window counts only
// its own ticks.
func TestIntegrationPlayMeasure(t *testing.T) {
	t.Parallel()
	m, err := playMeasure(1, 1500, "W9N7", "W9N8", "starter", "raider", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Players) != 2 {
		t.Fatalf("%d players", len(m.Players))
	}
	for _, p := range m.Players {
		if p.Harvested == 0 || p.Late == 0 || p.Late >= p.Harvested || p.Used == 0 || p.LateUsed == 0 || p.LateUsed >= p.Used || p.Rooms != 1 {
			t.Errorf("%s: harvested %d late %d used %d late used %d rooms %d", p.Name, p.Harvested, p.Late, p.Used, p.LateUsed, p.Rooms)
		}
	}
}

// TestEndSafeMode: -no-safe-mode ends the safe mode SpawnBot gives both starting rooms, and
// leaves other rooms alone.
func TestEndSafeMode(t *testing.T) {
	world := engine.NewWorld()
	loadMatch(world, "", "", "W9N7", 1, presets.WorldShape{})
	for _, room := range []string{"W9N7", "W9N8", "W8N7"} {
		if _, err := world.SpawnBot("p"+room, room); err != nil {
			t.Fatal(err)
		}
	}
	endSafeMode(world, "W9N7", "w9n8")
	for room, want := range map[string]bool{"W9N7": false, "W9N8": false, "W8N7": true} {
		if got := world.Rooms[room].FindController().SafeMode > world.GameTime; got != want {
			t.Errorf("%s in safe mode %v, want %v", room, got, want)
		}
	}
}
