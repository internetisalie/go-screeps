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
//go:embed starter/*.lua starter/mod/*.lua
var StarterFS embed.FS

// RaiderFS embeds the aggressive Raider Lua 5.4 Screeps colony bot scripts.
//
//go:embed raider/*.lua raider/mod/*.lua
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
