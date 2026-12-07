package ui

import (
	"github.com/bankai-tensei/gowaku/paint"

	"go-screeps/internal/engine"
	"go-screeps/internal/ui/icons"
)

// matchBot is a built-in bot a match starts: its name, its script set (a key
// of embeddedScripts) and its room.
type matchBot struct {
	name, script, room string
}

// matchPreset is a world the New World dialog starts: who plays where, and
// whether invaders raid and strongholds grow.
type matchPreset struct {
	title, blurb string
	icon         *paint.Path
	invaders     bool
	strongholds  bool // when the launch allows them (-strongholds)
	place        func(w *engine.World, home string) []matchBot
}

// matchPresets are the presets the New World dialog offers, the first chosen
// when it opens.
var matchPresets = []matchPreset{
	{
		title: "Hivemind vs Raider", blurb: "Your hivemind against a raider in the room next door.",
		icon: icons.Glyph("target"), invaders: true, strongholds: true, place: placeDuel,
	},
	{
		title: "Sandbox Solo", blurb: "A hivemind alone: no rivals, invaders or strongholds.",
		icon: icons.Glyph("flask"), place: placeSolo,
	},
	{
		title: "4-Way FFA", blurb: "Two hiveminds and two raiders, one in each corner around the middle room.",
		icon: icons.Glyph("bots"), invaders: true, strongholds: true, place: placeFFA,
	},
}

func placeSolo(_ *engine.World, home string) []matchBot {
	return []matchBot{{name: "Hivemind", script: "starter", room: home}}
}

// placeDuel puts the raider where the launch's automatic rival goes: the first
// room joined to home by an exit, one with a controller first.
func placeDuel(w *engine.World, home string) []matchBot {
	bots := placeSolo(w, home)
	if rival := pickAutoRivalRoom(w, home, "Hivemind"); rival != "" && rival != home {
		bots = append(bots, matchBot{name: "Raider", script: "raider", room: rival})
	}
	return bots
}

// placeFFA puts a bot in each room diagonal to home, or the nearest room
// beyond it in that corner with a controller.
func placeFFA(w *engine.World, home string) []matchBot {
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
			room, ok := engine.AdjacentRoomName(home, c.dx*step[0], c.dy*step[1])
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
}

// buildMatch makes p's world from seed: the 5×5 rooms around home, as the
// launch generates them, with p's bots claiming their rooms. strongholds is
// whether the launch allows strongholds at all.
func buildMatch(p matchPreset, home string, seed int64, strongholds bool) builtMatch {
	w := engine.NewWorld()
	ensureNeighborhood(w, home, seed, 2)
	w.SetInvaders(p.invaders)
	w.SetStrongholds(p.strongholds && strongholds)
	m := builtMatch{world: w, home: home, seed: seed}
	for _, b := range p.place(w, home) {
		if _, err := w.SpawnBot(b.name, b.room); err == nil {
			m.bots = append(m.bots, b)
		}
	}
	return m
}
