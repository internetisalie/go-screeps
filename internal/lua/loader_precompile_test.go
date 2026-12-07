package lua

import (
	"fmt"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// bigModule is Lua source that is slow to compile and quick to run: it only
// defines functions.
func bigModule(n int) string {
	var b strings.Builder
	b.WriteString("local M = {}\n")
	for i := range n {
		fmt.Fprintf(&b, `function M.f%d(t)
	local p = t and t.pos or nil
	local s = 0
	for k = 1, 10 do if k %% 2 == 0 then s = s + k else s = s - k end end
	return function() return p, s end
end
`, i)
	}
	b.WriteString("return M\n")
	return b.String()
}

// The load limit bounds the bot's own code, not the compiler: a module that
// takes longer to compile than the whole limit still loads.
func TestLoadLimitExcludesModuleCompile(t *testing.T) {
	src := bigModule(1500)

	probe := NewBotVM("Probe", "u_probe")
	start := time.Now()
	if _, _, err := probe.R.CompileLuaChunk("big.lua", []byte(src)); err != nil {
		t.Fatalf("compile big.lua: %v", err)
	}
	compileTime := time.Since(start)
	probe.Close()

	vm := NewBotVM("Alice", "u_alice")
	defer vm.Close()
	vm.loadLimit = max(compileTime/4, 10*time.Millisecond)
	if vm.loadLimit >= compileTime {
		t.Skipf("compile took %v, too fast to exceed a %v limit", compileTime, vm.loadLimit)
	}
	fsys := fstest.MapFS{
		"bot/main.lua":   {Data: []byte(`local big = require("big"); return { loop = function() end }`)},
		"bot/big.lua":    {Data: []byte(src)},
		"bot/broken.lua": {Data: []byte(`local x = `)},
	}
	if err := vm.LoadFS(fsys, "bot"); err != nil {
		t.Fatalf("LoadFS with compile %v and limit %v: %v", compileTime, vm.loadLimit, err)
	}

	// A file that does not compile fails only when required.
	err := vm.DoString(`require("broken")`)
	if err == nil || !strings.Contains(err.Error(), `require("broken")`) {
		t.Fatalf("require(broken) = %v, want a compile error naming the module", err)
	}
}
