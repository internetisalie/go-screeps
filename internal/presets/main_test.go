package presets

import (
	"os"
	"testing"

	rt "github.com/internetisalie/golua/runtime"

	"go-screeps/internal/lua"
	"go-screeps/internal/luacover"
)

// TestMain records the lines of the bots' Lua the tests run, for the Lua coverage.
func TestMain(m *testing.M) {
	os.Exit(luacover.Main(m, func(chunk func(*rt.Runtime, string, []byte)) { lua.OnBotChunk = chunk }))
}
