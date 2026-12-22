package presets

import (
	"errors"
	"fmt"

	"go-screeps/bots"
	"go-screeps/internal/engine"
	"go-screeps/internal/lua"
)

// The players of a new match's two seats.
const (
	HomePlayer  = "Hivemind"
	RivalPlayer = "Raider"
)

// Seat is a bot a match is set up with. The viewer and sim-bench both start and restore matches
// from seats (StartBots, RestoreBots), so the same world and seats give the same match in either.
type Seat struct {
	// Name is the player's name when Room has no owner; a room that has one is played by its owner.
	Name string
	Room string
	// Script is a directory, or a composition (bots.Composition) in Embedded.
	Script lua.BotScript
	// Chosen is set for a script the user asked for: the seat's bot in a save runs it in place of
	// the script it was saved with.
	Chosen bool
}

// PrepareWorld readies a world for a match: one with no rooms is made the world of shape, and one
// loaded without bounds gets the sectors holding its rooms (BoundWorld). The error says room, the
// launch room, is not in the new world, which is made anyway.
func PrepareWorld(w *engine.World, shape WorldShape, seed int64, room string) error {
	var err error
	if len(w.RoomNames()) == 0 {
		err = shape.Generate(w, seed, room)
	}
	BoundWorld(w, seed)
	EnsureNeighborhood(w, room, seed, 2)
	return err
}

// StartBots starts seats' bots in a new world or one from a database: each as its room's owner, or
// as a new player where there is none. A seat whose room belongs to another seat's player is an
// error. It starts all the bots it can and returns the errors of the others.
func StartBots(runner *lua.LocalRunner, seats []Seat) []error {
	runner.SetEmbeddedScripts(bots.Script)
	var errs []error
	players := seatPlayers(runner.World(), seats)
	for i, s := range seats {
		player := players[i]
		if player == "" {
			if _, owner := runner.World().RoomOwner(s.Room); owner != "" {
				errs = append(errs, fmt.Errorf("start %s in %s: the room is owned by %q", s.Script.Label(), s.Room, owner))
				continue
			}
			player = s.Name
		}
		if err := attach(runner, player, s); err != nil {
			errs = append(errs, err)
		}
	}
	return errs
}

// RestoreBots brings back the bots of the save the runner's world came from, with their Memory and
// CPU buckets. They are the bots the save lists, on their saved scripts or their seats' Chosen
// ones. A save from before bots were listed has those of seats whose rooms are owned. A
// bot that has lost its room is never placed anew. A bot that does not load is an error, and
// its saved state is held (ApplySavedBots).
func RestoreBots(runner *lua.LocalRunner, sf *lua.SaveFile, seats []Seat) []error {
	runner.SetEmbeddedScripts(bots.Script)
	defer runner.ApplySavedBots(sf)
	var errs []error
	players := seatPlayers(runner.World(), seats)
	if sf.Bots == nil {
		for i, s := range seats {
			if players[i] == "" {
				continue
			}
			if err := attach(runner, players[i], s); err != nil {
				errs = append(errs, err)
			}
		}
		return errs
	}
	chosen := map[string]lua.BotScript{}
	for i, s := range seats {
		if s.Chosen && players[i] != "" {
			chosen[players[i]] = s.Script
		}
	}
	for _, b := range sf.Bots {
		script := lua.BotScript{Dir: b.Dir, Embedded: b.Embedded}
		if c, ok := chosen[b.Name]; ok {
			script = c
		}
		if err := runner.AttachBot(b.Name, script); err != nil {
			errs = append(errs, fmt.Errorf("restore bot %q: %w; its Memory stays in the save until its script loads", b.Name, err))
		}
	}
	return errs
}

// seatPlayers is the player holding each seat, its room's owner, or "" for a room with none or one
// held by another seat's player: that seat's bot has lost it.
func seatPlayers(w *engine.World, seats []Seat) []string {
	seatOf := map[string]int{}
	for i, s := range seats {
		seatOf[s.Name] = i
	}
	players := make([]string, len(seats))
	taken := map[string]bool{}
	for i, s := range seats {
		_, owner := w.RoomOwner(s.Room)
		if j, named := seatOf[owner]; owner == "" || taken[owner] || named && j != i {
			continue
		}
		players[i], taken[owner] = owner, true
	}
	return players
}

// attach runs seat s's script as player in its room.
func attach(runner *lua.LocalRunner, player string, s Seat) error {
	if s.Script.Dir != "" {
		return runner.AttachDirBot(player, s.Room, s.Script.Dir)
	}
	fsys, sub, err := bots.Composition(s.Script.Embedded)
	if err != nil {
		return errors.Join(fmt.Errorf("start %q in %s", player, s.Room), err)
	}
	return runner.AttachEmbeddedBot(player, s.Room, fsys, sub)
}
