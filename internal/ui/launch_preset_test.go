package ui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go-screeps/internal/lua"
	"go-screeps/internal/presets"
)

// -preset names the world a new -local world starts as: Industry by default, the duel when -rival
// is given alone or -preset duel, and an error for an unknown name or -rival with another preset.
func TestLaunchPreset(t *testing.T) {
	cases := []struct {
		name    string
		set     map[string]bool
		want    string
		wantErr string
	}{
		{name: defaultPreset, want: "industry"},
		{name: "Solo", set: map[string]bool{"preset": true}, want: "solo"},
		{name: "duel", set: map[string]bool{"preset": true}, want: ""},
		{name: defaultPreset, set: map[string]bool{"rival": true}, want: ""},
		{name: "duel", set: map[string]bool{"preset": true, "rival": true}, want: ""},
		{name: "chess", set: map[string]bool{"preset": true}, wantErr: "want one of industry, duel, solo, ffa"},
		{name: "ffa", set: map[string]bool{"preset": true, "rival": true}, wantErr: "cannot be combined with -preset ffa"},
	}
	for _, c := range cases {
		got, err := launchPreset(c.name, c.set)
		if c.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Errorf("%q %v: err %v, want %q", c.name, c.set, err, c.wantErr)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("%q %v: %q, %v; want %q", c.name, c.set, got, err, c.want)
		}
	}
}

// Only a new generated world with the built-in bots starts as the preset: a save, a database or
// -bot directories keep their own world.
func TestNewWorldPreset(t *testing.T) {
	industry := localLaunch{source: generatedWorld{}, bots: embeddedBots{preset: "industry"}}
	if p, ok := newWorldPreset(industry, nil); !ok || p.key != "industry" {
		t.Errorf("a new world: %q %v, want industry", p.key, ok)
	}
	others := map[string]struct {
		v    localLaunch
		save *lua.SaveFile
	}{
		"a save":     {industry, &lua.SaveFile{}},
		"a database": {localLaunch{source: roomDatabase("db.json"), bots: embeddedBots{preset: "industry"}}, nil},
		"-bot":       {localLaunch{source: generatedWorld{}, bots: directoryBots("A=x@W9N7")}, nil},
		"the duel":   {localLaunch{source: generatedWorld{}, bots: embeddedBots{rival: "auto"}}, nil},
	}
	for name, c := range others {
		if _, ok := newWorldPreset(c.v, c.save); ok {
			t.Errorf("%s started as a preset", name)
		}
	}
}

// A new -local world starts as Industry: two hiveminds at RCL 7, and its autosave reopens as it is.
func TestOpenLocalStartsIndustry(t *testing.T) {
	var s viewerSession
	v := localLaunch{
		source: generatedWorld{}, bots: embeddedBots{preset: defaultPreset, rival: "auto"},
		statePath: filepath.Join(t.TempDir(), "world.json"), tickPeriod: time.Hour, seed: 5,
	}
	runner, _ := s.openLocal(v, "W9N7", false)
	w := runner.World()
	var rooms []string
	for _, name := range w.RoomNames() {
		if r := w.GetRoom(name); r.FindController() != nil && r.FindController().Level == presets.Industry.RCL {
			rooms = append(rooms, name)
		}
	}
	if len(rooms) != 2 || w.Invaders {
		t.Fatalf("RCL %d rooms %v, invaders %v; want two and none", presets.Industry.RCL, rooms, w.Invaders)
	}
	if err := runner.SaveState(v.statePath); err != nil {
		t.Fatal(err)
	}
	runner.Close()
	again, _ := s.openLocal(v, "W9N7", false)
	t.Cleanup(again.Close)
	if c := again.World().GetRoom(rooms[0]).FindController(); c.Level != presets.Industry.RCL || again.World().GameTime != w.GameTime {
		t.Errorf("the save reopened at RCL %d, tick %d; want %d at %d", c.Level, again.World().GameTime, presets.Industry.RCL, w.GameTime)
	}
}
