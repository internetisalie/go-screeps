// Package shared contains the cooperative Lua library used by both stock bots.
package shared

import _ "embed"

//go:embed hive.lua
var Kernel []byte

// Compose builds a bot's tick loop from strategy modules (docs/strategy.md).
//
//go:embed compose.lua
var Compose []byte
