// Package shared contains the Lua library the stock bots are composed from: the kernel, the
// composer, the strategy modules (mod/) and the files they use. A bot's own files come first;
// a file it does not have is read from here (docs/strategy.md).
package shared

import (
	"embed"
	"io/fs"
)

// Lib is the library's files, by the path a bot requires them at (colony.lua, mod/economy.lua).
//
//go:embed *.lua mod/*.lua
var Lib embed.FS

// Has reports whether the library has the file at path rel.
func Has(rel string) bool {
	_, err := fs.Stat(Lib, rel)
	return err == nil
}

//go:embed hive.lua
var Kernel []byte

// Compose builds a bot's tick loop from strategy modules (docs/strategy.md).
//
//go:embed compose.lua
var Compose []byte
