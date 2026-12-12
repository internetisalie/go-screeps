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
var Compositions = map[string]fs.FS{"starter": StarterFS, "raider": RaiderFS}

// Composition is the files and subdirectory of the bot spec names: a stock composition
// ("starter", "raider") or a list of the shared library's modules joined by '+'
// ("economy+defense+raid"), run with the starter's settings by mix.lua (docs/strategy.md).
func Composition(spec string) (fs.FS, string, error) {
	spec = strings.TrimSpace(spec)
	if fsys, ok := Compositions[spec]; ok {
		return fsys, spec, nil
	}
	if !strings.Contains(spec, "+") {
		return nil, "", fmt.Errorf("composition %q: want starter, raider or modules joined by '+'", spec)
	}
	var names []string
	for n := range strings.SplitSeq(spec, "+") {
		n = strings.TrimSpace(n)
		if !shared.Has("mod/" + n + ".lua") {
			return nil, "", fmt.Errorf("composition %q: no module %q (have %s)", spec, n, strings.Join(Modules(), ", "))
		}
		names = append(names, fmt.Sprintf("%q", n))
	}
	main := fmt.Sprintf("-- %s, composed by sim-bench\nreturn require(\"mix\") { %s }\n", spec, strings.Join(names, ", "))
	return fstest.MapFS{"mix/main.lua": {Data: []byte(main)}}, "mix", nil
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
