package lua

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"go-screeps/internal/engine"
)

// BotScript is where a bot's Lua comes from: a local directory, reloaded when a file changes,
// or a script set built into the binary.
type BotScript struct {
	// Dir is a directory holding main.lua.
	Dir string
	// Embedded names a built-in script set, such as "starter", read from FS under that name.
	// With FS nil, the runner's embedded scripts (SetEmbeddedScripts) supply it.
	Embedded string
	FS       fs.FS
}

// SavedBot is a bot in a save file: its name and its script, so a save brings back the bots it
// was made with, including those placed, replaced or removed while the simulation ran.
type SavedBot struct {
	Name     string `json:"name"`
	Dir      string `json:"dir,omitempty"`
	Embedded string `json:"embedded,omitempty"`
}

// ErrBotExists is returned for a name a bot already has.
var ErrBotExists = errors.New("a bot has that name")

// Label names the script for people: the directory, or the built-in set's name.
func (s BotScript) Label() string {
	if s.Dir != "" {
		return s.Dir
	}
	r, n := utf8.DecodeRuneInString(s.Embedded)
	return string(unicode.ToUpper(r)) + s.Embedded[n:]
}

// Same reports whether s and o name the same script.
func (s BotScript) Same(o BotScript) bool { return s.Dir == o.Dir && s.Embedded == o.Embedded }

// Script is where the bot's Lua comes from now. It is safe to call while the bot runs.
func (vm *BotVM) Script() BotScript {
	vm.sourceMu.RLock()
	defer vm.sourceMu.RUnlock()
	if vm.dirPath != "" {
		return BotScript{Dir: vm.dirPath}
	}
	return BotScript{Embedded: vm.subdir, FS: vm.fsys}
}

// setSource sets where the bot's Lua comes from: fsys and subdir, or dir.
func (vm *BotVM) setSource(fsys fs.FS, subdir, dir string) {
	vm.sourceMu.Lock()
	vm.fsys, vm.subdir, vm.dirPath = fsys, subdir, dir
	vm.sourceMu.Unlock()
}

func (vm *BotVM) loadScript(s BotScript) error {
	if s.Dir != "" {
		return vm.LoadDir(s.Dir)
	}
	if s.FS == nil {
		return fmt.Errorf("no built-in script %q", s.Embedded)
	}
	return vm.LoadFS(s.FS, s.Embedded)
}

// SetEmbeddedScripts gives the built-in script sets by name, for scripts named without an FS:
// those in a save file, and those the viewer offers. scripts returns nil for a name it does not
// know.
func (r *LocalRunner) SetEmbeddedScripts(scripts func(name string) fs.FS) {
	r.stateMu.Lock()
	r.embedded = scripts
	r.stateMu.Unlock()
}

// ScriptMap looks names up in m, for SetEmbeddedScripts.
func ScriptMap(m map[string]fs.FS) func(string) fs.FS {
	return func(name string) fs.FS { return m[name] }
}

func (r *LocalRunner) resolve(s BotScript) BotScript {
	if s.Dir == "" && s.FS == nil {
		r.stateMu.RLock()
		if r.embedded != nil {
			s.FS = r.embedded(s.Embedded)
		}
		r.stateMu.RUnlock()
	}
	return s
}

// ReplaceBotScript gives username's bot a new script between ticks, whether running or paused.
// The bot keeps its name, rooms, creeps, Memory and log, as a hot reload does, and the change is
// kept as its last reload. If the new script does not load, the bot keeps running the old one,
// and the error is returned and logged.
func (r *LocalRunner) ReplaceBotScript(username string, s BotScript) error {
	s = r.resolve(s)
	if err := r.lockStep(); err != nil {
		return err
	}
	defer r.stepMu.Unlock()
	vm := r.botLocked(username)
	if vm == nil {
		return fmt.Errorf("%w: %q", ErrNoSuchBot, username)
	}
	if vm.R == nil {
		return fmt.Errorf("bot VM %q is closed", vm.Username)
	}
	r.world.RLock()
	vm.gameTime = r.world.GameTime
	r.world.RUnlock()
	vm.world = r.world

	edited := r.beforeEditLocked("Before changing " + username + "'s script")
	oldFS, oldSubdir, oldDir, oldTimes := vm.fsys, vm.subdir, vm.dirPath, vm.modTimes
	if err := vm.loadScript(s); err != nil {
		vm.setSource(oldFS, oldSubdir, oldDir)
		vm.modTimes = oldTimes
		msg := "replace script error: " + luaErrorText(err)
		vm.logError(msg, msg)
		return err
	}
	st := ReloadStatus{Tick: vm.gameTime, Forced: true, Script: s.Label()}
	st.Files = len(vm.modTimes)
	st.CPU, st.Wall = vm.lastLoad.CPU, vm.lastLoad.Wall
	vm.noteReload(st)
	vm.logSystem("", "Script replaced with "+s.Label())
	edited()
	return nil
}

// RemoveBot takes username's bot out of the simulation: its player leaves the world
// (engine.World.RemoveUser), so its creeps die and its structures become ruins.
func (r *LocalRunner) RemoveBot(username string) error {
	if err := r.lockStep(); err != nil {
		return err
	}
	defer r.stepMu.Unlock()
	i := slices.IndexFunc(r.bots, func(vm *BotVM) bool { return vm != nil && vm.Username == username })
	if i < 0 {
		return fmt.Errorf("%w: %q", ErrNoSuchBot, username)
	}
	edited := r.beforeEditLocked("Before removing " + username)
	if _, err := r.world.RemoveUser(username); err != nil {
		return err
	}
	edited()
	r.bots[i].Close()
	r.listMu.Lock()
	r.bots = slices.Delete(r.bots, i, i+1)
	r.listMu.Unlock()
	r.refreshSummariesLocked()
	return nil
}

// PlaceBot starts a new bot named username in roomName, which no player may own, with a spawn
// placed as a new player's first. The script is loaded first, so a script that does not load
// places nothing.
func (r *LocalRunner) PlaceBot(username, roomName string, s BotScript) error {
	username = strings.TrimSpace(username)
	roomName = strings.ToUpper(strings.TrimSpace(roomName))
	if username == "" {
		return errors.New("a bot needs a name")
	}
	s = r.resolve(s)
	if err := r.lockStep(); err != nil {
		return err
	}
	defer r.stepMu.Unlock()
	if r.botLocked(username) != nil {
		return fmt.Errorf("%w: %q", ErrBotExists, username)
	}
	if id := r.world.UserByName[username]; engine.IsNPC(id) {
		return fmt.Errorf("%q is an NPC's name", username)
	}
	room := r.world.GetRoom(roomName)
	if room == nil {
		return fmt.Errorf("no room %q", roomName)
	}
	if room.FindController() == nil {
		return fmt.Errorf("room %s has no controller", roomName)
	}
	if owner, _ := r.world.RoomOwner(roomName); owner != "" {
		return fmt.Errorf("room %s is owned", roomName)
	}
	vm := NewBotVM(username, "")
	if err := vm.loadScript(s); err != nil {
		vm.Close()
		return err
	}
	edited := r.beforeEditLocked("Before adding " + username)
	spawn, err := r.world.SpawnBot(username, roomName)
	if err != nil {
		vm.Close()
		return err
	}
	vm.UserID = spawn.User
	r.registerLocked(vm)
	vm.logSystem(roomName, fmt.Sprintf("Placed in %s with %s", roomName, s.Label()))
	edited()
	return nil
}

// AttachBot runs username's existing player with a script, without placing anything: a bot
// brought back from a save.
func (r *LocalRunner) AttachBot(username string, s BotScript) error {
	s = r.resolve(s)
	if err := r.lockStep(); err != nil {
		return err
	}
	defer r.stepMu.Unlock()
	if r.botLocked(username) != nil {
		return fmt.Errorf("%w: %q", ErrBotExists, username)
	}
	id := r.world.UserByName[username]
	if id == "" {
		return fmt.Errorf("no player %q", username)
	}
	vm := NewBotVM(username, id)
	if err := vm.loadScript(s); err != nil {
		vm.Close()
		return fmt.Errorf("load bot %q: %w", username, err)
	}
	r.registerLocked(vm)
	return nil
}

func (r *LocalRunner) savedBotsLocked() []SavedBot {
	out := make([]SavedBot, 0, len(r.bots))
	for _, vm := range r.bots {
		if vm == nil {
			continue
		}
		s := vm.Script()
		out = append(out, SavedBot{Name: vm.Username, Dir: s.Dir, Embedded: s.Embedded})
	}
	return out
}
