package lua

import (
	"reflect"
	"testing"
	"testing/fstest"
)

// TestPlanCounts reads what a bot counts in Memory.plans, and nothing from a bot that counts none
// or keeps something else there.
func TestPlanCounts(t *testing.T) {
	for _, c := range []struct {
		name, plans string
		want        []PlanCounts
	}{
		{"none", "nil", nil},
		{"not a table", "3", nil},
		{"two roles", `{hauler = {made = {pile = 2, budget = 1}, ended = {done = 1}}, builder = {made = {}}}`, []PlanCounts{
			{Role: "builder", Made: map[string]int{}, Ended: map[string]int{}},
			{Role: "hauler", Made: map[string]int{"pile": 2, "budget": 1}, Ended: map[string]int{"done": 1}},
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := metaWorld(t)
			vm := NewBotVM("Alice", w.EnsureUser("Alice"))
			t.Cleanup(vm.Close)
			src := `local sc = require("screeps") return function() sc.Memory.plans = ` + c.plans + ` end`
			if err := vm.LoadFS(fstest.MapFS{"bot/main.lua": &fstest.MapFile{Data: []byte(src)}}, "bot"); err != nil {
				t.Fatal(err)
			}
			if err := vm.RunTick(w); err != nil {
				t.Fatal(err)
			}
			if got := vm.PlanCounts(); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}
