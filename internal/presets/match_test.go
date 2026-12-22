package presets

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go-screeps/internal/engine"
	"go-screeps/internal/lua"
)

func seat(name, room, script string) Seat {
	return Seat{Name: name, Room: room, Script: lua.BotScript{Embedded: script}}
}

func duelSeats() []Seat {
	return []Seat{seat(HomePlayer, "W9N7", "starter"), seat(RivalPlayer, "W9N8", "raider")}
}

func newRunner(t *testing.T, w *engine.World) *lua.LocalRunner {
	t.Helper()
	runner := lua.NewLocalRunner(w, "W9N7")
	t.Cleanup(runner.Close)
	return runner
}

// roster is each bot as "player:script".
func roster(runner *lua.LocalRunner) []string {
	var out []string
	for _, vm := range runner.Bots() {
		out = append(out, vm.Username+":"+vm.Script().Embedded)
	}
	return out
}

func wantRoster(t *testing.T, runner *lua.LocalRunner, want ...string) {
	t.Helper()
	if got := roster(runner); !slices.Equal(got, want) {
		t.Errorf("bots %q, want %q", got, want)
	}
}

func noErrors(t *testing.T, errs []error) {
	t.Helper()
	for _, err := range errs {
		t.Error(err)
	}
}

// saved starts seats in a new world, runs a tick, marks each bot's Memory with its name and
// returns the save as read back.
func saved(t *testing.T, seats []Seat, edit func(*lua.LocalRunner)) *lua.SaveFile {
	t.Helper()
	w := engine.NewWorld()
	if err := PrepareWorld(w, WorldShape{}, 5, "W9N7"); err != nil {
		t.Fatal(err)
	}
	runner := newRunner(t, w)
	noErrors(t, StartBots(runner, seats))
	for _, vm := range runner.Bots() {
		if err := vm.DoString(`require('screeps').Memory.mark = "` + vm.Username + `"`); err != nil {
			t.Fatal(err)
		}
	}
	if edit != nil {
		edit(runner)
	}
	path := filepath.Join(t.TempDir(), "save.json")
	if err := runner.SaveState(path); err != nil {
		t.Fatal(err)
	}
	sf, err := lua.LoadSaveFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return sf
}

func restore(t *testing.T, sf *lua.SaveFile, seats []Seat) (*lua.LocalRunner, []error) {
	t.Helper()
	w := engine.NewWorld()
	if err := w.ImportState(sf.World); err != nil {
		t.Fatal(err)
	}
	runner := newRunner(t, w)
	return runner, RestoreBots(runner, sf, seats)
}

// giveRoom makes player the owner of room, as a bot that conquered it.
func giveRoom(w *engine.World, room, player string) {
	id := w.EnsureUser(player)
	w.Lock()
	defer w.Unlock()
	for eid, e := range w.Rooms[room].Entities {
		if e.Type == engine.StructureSpawn {
			delete(w.Rooms[room].Entities, eid)
		}
	}
	c := w.Rooms[room].FindController()
	c.User, c.Level = id, 4
}

// A save brings back the bots it lists on their own scripts with their Memory, whatever the seats
// say; a Chosen seat changes its own bot's script only.
func TestRestoreBotsKeepsTheSavedRoster(t *testing.T) {
	sf := saved(t, []Seat{seat("Ann", "W9N7", "merchant"), seat("Bob", "W9N8", "economy+defense")}, nil)

	runner, errs := restore(t, sf, duelSeats())
	noErrors(t, errs)
	wantRoster(t, runner, "Ann:merchant", "Bob:economy+defense")
	for _, vm := range runner.Bots() {
		if err := vm.DoString(`assert(require('screeps').Memory.mark == "` + vm.Username + `")`); err != nil {
			t.Errorf("%s's Memory: %v", vm.Username, err)
		}
	}

	seats := duelSeats()
	seats[1].Chosen = true
	runner, errs = restore(t, sf, seats)
	noErrors(t, errs)
	wantRoster(t, runner, "Ann:merchant", "Bob:raider")
}

// A save whose bots were all removed comes back with none: the seats are not placed in it.
func TestRestoreBotsKeepsAnEmptyRoster(t *testing.T) {
	sf := saved(t, duelSeats(), func(r *lua.LocalRunner) {
		for _, name := range []string{HomePlayer, RivalPlayer} {
			if err := r.RemoveBot(name); err != nil {
				t.Fatal(err)
			}
		}
	})
	runner, errs := restore(t, sf, duelSeats())
	noErrors(t, errs)
	wantRoster(t, runner)
	if _, owner := runner.World().RoomOwner("W9N7"); owner != "" {
		t.Errorf("W9N7 is owned by %q, want nobody", owner)
	}
}

// A save from before bots were listed gets the seats' bots, as their rooms' owners; a seat whose
// room is lost or conquered stays out, whichever seat it is, and a Chosen script does not go to
// the conqueror.
func TestRestoreBotsFromAnOldSave(t *testing.T) {
	old := saved(t, []Seat{seat("Ann", "W9N7", "starter"), seat("Bob", "W9N8", "raider")}, nil)
	old.Bots = nil
	runner, errs := restore(t, old, duelSeats())
	noErrors(t, errs)
	wantRoster(t, runner, "Ann:starter", "Bob:raider")

	for _, c := range []struct{ room, winner, want string }{
		{"W9N8", HomePlayer, "Hivemind:starter"},
		{"W9N7", RivalPlayer, "Raider:raider"},
	} {
		sf := saved(t, duelSeats(), func(r *lua.LocalRunner) { giveRoom(r.World(), c.room, c.winner) })
		bots := sf.Bots
		sf.Bots = nil
		runner, errs = restore(t, sf, duelSeats())
		noErrors(t, errs)
		wantRoster(t, runner, c.want)
		if _, owner := runner.World().RoomOwner(c.room); owner != c.winner {
			t.Errorf("%s owned by %q, want %q", c.room, owner, c.winner)
		}

		sf.Bots = bots
		seats := duelSeats()
		seats[0].Chosen, seats[1].Chosen = true, true
		runner, errs = restore(t, sf, seats)
		noErrors(t, errs)
		wantRoster(t, runner, "Hivemind:starter", "Raider:raider")
	}
}

// A bot whose script does not load is an error, and the others still run.
func TestRestoreBotsReportsAMissingScript(t *testing.T) {
	sf := saved(t, duelSeats(), nil)
	sf.Bots[0] = lua.SavedBot{Name: HomePlayer, Dir: filepath.Join(t.TempDir(), "gone")}
	runner, errs := restore(t, sf, duelSeats())
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), `restore bot "Hivemind"`) {
		t.Errorf("errors %v, want Hivemind's", errs)
	}
	wantRoster(t, runner, "Raider:raider")
}

// In a world with colonies, a seat plays as its room's owner, and a seat in the other's room is
// refused, leaving the room as it was.
func TestStartBotsInAWorldWithOwners(t *testing.T) {
	w := engine.NewWorld()
	EnsureNeighborhood(w, "W9N7", 5, 2)
	giveRoom(w, "W9N7", "Ann")
	runner := newRunner(t, w)
	noErrors(t, StartBots(runner, duelSeats()))
	wantRoster(t, runner, "Ann:starter", "Raider:raider")

	w = engine.NewWorld()
	EnsureNeighborhood(w, "W9N7", 5, 2)
	giveRoom(w, "W9N7", HomePlayer)
	giveRoom(w, "W9N8", HomePlayer)
	runner = newRunner(t, w)
	errs := StartBots(runner, duelSeats())
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), `W9N8: the room is owned by "Hivemind"`) {
		t.Errorf("errors %v, want W9N8 refused", errs)
	}
	wantRoster(t, runner, "Hivemind:starter")
	if c := w.GetRoom("W9N8").FindController(); c.Level != 4 {
		t.Errorf("W9N8 at level %d, want 4", c.Level)
	}
}
