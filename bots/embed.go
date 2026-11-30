package bots

import (
	"embed"
	"errors"
	"io/fs"
	"os"

	"go-screeps/internal/engine"
)

// StarterFS embeds the starter Lua 5.4 Screeps colony bot scripts.
//
//go:embed starter/*.lua
var StarterFS embed.FS

// RaiderFS embeds the aggressive Raider Lua 5.4 Screeps colony bot scripts.
//
//go:embed raider/*.lua
var RaiderFS embed.FS

// NPCFS embeds the NPC scripts, one directory each (npc/keeper), for lua.NewNPCScript.
//
//go:embed npc
var NPCFS embed.FS

// NPCScriptFS is the files of the NPC script src names for user: "lua" for the bundled
// keeper script, else a directory holding main.lua.
func NPCScriptFS(user, src string) (fs.FS, error) {
	if src == "lua" {
		if user != engine.KeeperUserID {
			return nil, errors.New("only keepers have a bundled script")
		}
		return fs.Sub(NPCFS, "npc/keeper")
	}
	if info, err := os.Stat(src); err != nil || !info.IsDir() {
		return nil, errors.New("not a directory")
	}
	return os.DirFS(src), nil
}
