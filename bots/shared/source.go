// Package shared contains the cooperative Lua library used by both stock bots.
package shared

import _ "embed"

//go:embed hive.lua
var Kernel []byte
