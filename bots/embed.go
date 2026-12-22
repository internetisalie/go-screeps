package bots

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"testing/fstest"

	"go-screeps/bots/shared"
	"go-screeps/internal/engine"
)

// StarterFS embeds the starter bot: its main.lua composes modules from the shared library
// (bots/shared).
//
//go:embed starter/*.lua
var StarterFS embed.FS

// RaiderFS embeds the raider bot: its main.lua composes modules from the shared library.
//
//go:embed raider/*.lua
var RaiderFS embed.FS

// ScenariosFS embeds the scenario files (scenarios/*.lua): their tests, and the scenes the
// viewer opens (lua.Scenes).
//
//go:embed scenarios/*.lua
var ScenariosFS embed.FS

// MerchantFS embeds the merchant, an economic rival: its main.lua is a mix of modules.
//
//go:embed merchant/*.lua
var MerchantFS embed.FS

// NPCFS embeds the NPC scripts, one directory each (npc/keeper, npc/invader), for
// lua.NewNPCScript.
//
//go:embed npc
var NPCFS embed.FS

// NPCScriptFS is the files of the NPC script src names for user: "lua" for the bundled
// script (npc/keeper or npc/invader), else a directory holding main.lua.
func NPCScriptFS(user, src string) (fs.FS, error) {
	if src == "lua" {
		switch user {
		case engine.KeeperUserID:
			return fs.Sub(NPCFS, "npc/keeper")
		case engine.InvaderUserID:
			return fs.Sub(NPCFS, "npc/invader")
		}
		return nil, errors.New("no bundled script for NPC user " + user)
	}
	if info, err := os.Stat(src); err != nil || !info.IsDir() {
		return nil, errors.New("not a directory")
	}
	return os.DirFS(src), nil
}

// Compositions names the stock compositions, each a bot with a main.lua of its own.
var Compositions = map[string]fs.FS{"starter": StarterFS, "raider": RaiderFS, "merchant": MerchantFS}

// CompositionModules are the modules each stock composition composes, in its order.
var CompositionModules = map[string][]string{
	"starter":  {"defense", "economy", "scouting", "remotes", "expansion", "industry", "deposits", "powerbanks", "assault"},
	"raider":   {"defense", "economy", "raid", "scouting"},
	"merchant": {"defense", "economy", "scouting", "remotes", "expansion", "market", "industry", "deposits"},
}

// ModuleOrder is the order a mix runs the modules in, the stock compositions' orders merged:
// the viewer lists them so and joins the ones chosen in it.
var ModuleOrder = []string{"defense", "economy", "raid", "scouting", "remotes", "expansion", "market", "industry", "deposits", "powerbanks", "assault"}

// Composition is the files and subdirectory of the bot spec names: a stock composition
// ("starter", "raider", "merchant") or a list of the shared library's modules joined by '+'
// ("economy+defense+raid"), run with the starter's settings by mix.lua (docs/strategy.md).
func Composition(spec string) (fs.FS, string, error) {
	spec = strings.TrimSpace(spec)
	if fsys, ok := Compositions[spec]; ok {
		return fsys, spec, nil
	}
	var names, quoted []string
	for n := range strings.SplitSeq(spec, "+") {
		n = strings.TrimSpace(n)
		if !shared.Has("mod/" + n + ".lua") {
			return nil, "", fmt.Errorf("composition %q: want starter, raider, merchant or modules joined by '+'; no module %q (have %s)", spec, n, strings.Join(Modules(), ", "))
		}
		names, quoted = append(names, n), append(quoted, fmt.Sprintf("%q", n))
	}
	// The script set is named by its modules, so a save that records the name brings the mix back.
	name := strings.Join(names, "+")
	main := fmt.Sprintf("-- %s\nreturn require(\"mix\") { %s }\n", name, strings.Join(quoted, ", "))
	return fstest.MapFS{name + "/main.lua": {Data: []byte(main)}}, name, nil
}

// Script is the built-in script set of a name saves and the viewer use, a Composition such as
// "starter" or "economy+defense+raid", or nil: for lua.LocalRunner.SetEmbeddedScripts.
func Script(name string) fs.FS {
	fsys, sub, err := Composition(name)
	if err != nil || sub != name {
		return nil
	}
	return fsys
}

// Modules is the shared library's module names, sorted.
func Modules() []string {
	entries, err := fs.ReadDir(shared.Lib, "mod")
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if n, ok := strings.CutSuffix(e.Name(), ".lua"); ok {
			out = append(out, n)
		}
	}
	return out
}
