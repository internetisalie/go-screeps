package ui

import (
	"log"
	"strings"

	"github.com/bankai-tensei/gowaku/paint"

	"go-screeps/internal/engine"
	"go-screeps/internal/presets"
	"go-screeps/internal/ui/icons"
)

// matchBot is a bot a match starts: its name, its room, and its script: a
// directory holding main.lua, or else a built-in script set (bots.Script).
type matchBot struct {
	name, script, room string
	dir                string
}

// matchPreset is a world the New World dialog starts: who plays where, and
// whether invaders raid and strongholds grow.
type matchPreset struct {
	key          string // the -preset flag's name for it
	title, blurb string
	icon         *paint.Path
	invaders     bool
	strongholds  bool // when the launch allows them (-strongholds)
	place        func(w *engine.World, home string) []matchBot
	// develop, if set, takes the starter colonies to a mid-game level before the match starts.
	develop *presets.Development
}

// matchPresets are the presets the New World dialog offers, the first chosen
// when it opens: Industry, which is also what a new -local world starts as (defaultPreset).
var matchPresets = []matchPreset{
	{
		key: "industry", title: "Industry", blurb: "Two hiveminds at RCL 7 with stocked storages, trading minerals and commodities; no invaders or strongholds.",
		icon: icons.Glyph("colonies"), place: placeIndustry, develop: &presets.Industry,
	},
	{
		key: "duel", title: "Hivemind vs Raider", blurb: "Your hivemind against a raider in the room next door.",
		icon: icons.Glyph("target"), invaders: true, strongholds: true, place: placeDuel,
	},
	{
		key: "solo", title: "Sandbox Solo", blurb: "A hivemind alone: no rivals, invaders or strongholds.",
		icon: icons.Glyph("flask"), place: placeSolo,
	},
	{
		key: "ffa", title: "4-Way FFA", blurb: "Two hiveminds and two raiders, one in each corner around the middle room.",
		icon: icons.Glyph("bots"), invaders: true, strongholds: true, place: placeFFA,
	},
}

// defaultPreset is the preset a new -local world starts as when the launch names none.
const defaultPreset = "industry"

// presetNamed is the preset whose key is name, ignoring case.
func presetNamed(name string) (matchPreset, bool) {
	for _, p := range matchPresets {
		if strings.EqualFold(p.key, strings.TrimSpace(name)) {
			return p, true
		}
	}
	return matchPreset{}, false
}

// presetKeys lists the presets' keys, for the -preset flag's help and errors.
func presetKeys() string {
	keys := make([]string, len(matchPresets))
	for i, p := range matchPresets {
		keys[i] = p.key
	}
	return strings.Join(keys, ", ")
}

// ffaMiddle is the room the 4-Way FFA's corners are around: the room nearest home
// whose diagonal neighbours are all ordinary rooms, off the highways and the
// keeper rooms around the sector's centre. Counted from the sector's west or
// north highway, that is room 2 or 8 on each axis: W9N7 gives W8N8.
func ffaMiddle(home string) string {
	b, err := presets.SectorBounds(home)
	wx, wy, ok := engine.ParseRoomCoords(home)
	if err != nil || !ok {
		return home
	}
	near := func(v, lo int) int {
		if v-lo > 5 {
			return lo + 8
		}
		return lo + 2
	}
	return engine.FormatRoomCoords(near(wx, b.West), near(wy, b.North))
}

// placeIndustry puts the industry colonies' hiveminds in their rooms.
func placeIndustry(w *engine.World, home string) []matchBot {
	var bots []matchBot
	for _, c := range presets.IndustryColonies(w, home) {
		bots = append(bots, matchBot{name: c.Name, script: "starter", room: c.Room})
	}
	return bots
}

func placeSolo(_ *engine.World, home string) []matchBot {
	return []matchBot{{name: presets.HomePlayer, script: "starter", room: home}}
}

// placeDuel puts the raider where the launch's automatic rival goes: the first
// room joined to home by an exit, one with a controller first.
func placeDuel(w *engine.World, home string) []matchBot {
	bots := placeSolo(w, home)
	if rival := pickAutoRivalRoom(w, home, presets.HomePlayer); rival != "" && rival != home {
		bots = append(bots, matchBot{name: presets.RivalPlayer, script: "raider", room: rival})
	}
	return bots
}

// placeFFA puts a bot in each room diagonal to the middle room (ffaMiddle), or
// the nearest room beyond it in that corner with a controller.
func placeFFA(w *engine.World, home string) []matchBot {
	middle := ffaMiddle(home)
	corners := []struct {
		dx, dy       int
		name, script string
	}{
		{-1, -1, "Hivemind", "starter"},
		{1, -1, "Raider", "raider"},
		{1, 1, "Hivemind 2", "starter"},
		{-1, 1, "Raider 2", "raider"},
	}
	var bots []matchBot
	for _, c := range corners {
		for _, step := range [][2]int{{1, 1}, {2, 2}, {2, 1}, {1, 2}} {
			room, ok := engine.AdjacentRoomName(middle, c.dx*step[0], c.dy*step[1])
			if r := w.GetRoom(room); ok && r != nil && r.FindController() != nil {
				bots = append(bots, matchBot{name: c.name, script: c.script, room: room})
				break
			}
		}
	}
	return bots
}

// builtMatch is a world a preset made, its bots already in their rooms; the
// New World dialog shows it and starting it runs this very world.
type builtMatch struct {
	world *engine.World
	home  string
	seed  int64
	bots  []matchBot
	// preview is the world as the New World dialog's map draws it.
	preview worldPreview
	// title and develop are the preset's: develop, if set, is the level the starter colonies are
	// taken to when the match starts (developColonies), not when the dialog builds it.
	title   string
	develop *presets.Development
}

// buildMatch makes p's world from seed, undeveloped (developColonies): the world of shape, as the launch
// generates it, with p's bots claiming their rooms in home's sector.
// strongholds is whether the launch allows strongholds at all.
func buildMatch(p matchPreset, home string, seed int64, strongholds bool, shape presets.WorldShape) builtMatch {
	w := engine.NewWorld()
	_ = shape.Generate(w, seed, home) // a home outside the world gets no bots
	w.SetInvaders(p.invaders)
	w.SetStrongholds(p.strongholds && strongholds)
	m := builtMatch{world: w, home: home, seed: seed, preview: previewOf(w), title: p.title, develop: p.develop}
	for _, b := range p.place(w, home) {
		if _, err := w.SpawnBot(b.name, b.room); err == nil {
			m.bots = append(m.bots, b)
		}
	}
	return m
}

// developColonies takes m's starter colonies to the preset's level, once. It takes most of a
// second for Industry, so the New World dialog leaves it to Start.
func (m *builtMatch) developColonies() {
	if m.develop == nil {
		return
	}
	var colonies []presets.Colony
	for _, b := range m.bots {
		if b.script == "starter" {
			colonies = append(colonies, presets.Colony{Name: b.name, Room: b.room})
		}
	}
	if err := presets.Develop(m.world, colonies, *m.develop); err != nil {
		log.Printf("%s preset: %v", m.title, err)
	}
	m.develop = nil
}
