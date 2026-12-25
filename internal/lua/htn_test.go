package lua

import (
	"testing"
	"testing/fstest"
)

// TestPlanSaysWhyThereIsNone: htn.plan's second result tells a goal that cannot be reached from
// one the slice was too small to decide, and is nil with a plan.
func TestPlanSaysWhyThereIsNone(t *testing.T) {
	w := metaWorld(t)
	vm := NewBotVM("Alice", w.EnsureUser("Alice"))
	t.Cleanup(vm.Close)
	if err := vm.LoadFS(fstest.MapFS{"bot/main.lua": &fstest.MapFile{Data: []byte(`
local htn = require("htn")
local eat = htn.primitive("eat", {food = 1}, {food = -1})
local function check(name, food, slice, steps, why)
    local got, reason = htn.plan(htn.compound("meal", {eat, eat}, {eat}), {food = food}, slice)
    assert((got and #got) == steps and reason == why,
        name .. ": " .. tostring(got and #got) .. " steps, " .. tostring(reason))
end
return function()
    check("two meals", 2, nil, 2, nil)
    check("the second method", 1, nil, 1, nil)
    check("no food", 0, nil, nil, "none")
    check("no CPU", 2, 0.0001, nil, "budget")
end`)}}, "bot"); err != nil {
		t.Fatal(err)
	}
	if err := vm.RunTick(w); err != nil {
		t.Fatal(err)
	}
	if got := vm.planning.BudgetStops; got != 1 {
		t.Errorf("budget stops: %d, want 1", got)
	}
}
