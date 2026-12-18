package bots

import (
	"slices"
	"strings"
	"testing"
)

// The contracts are read from the modules as they declare them, roles from their roles table only.
func TestContracts(t *testing.T) {
	c := Contracts()
	for _, tc := range []struct {
		mod  string
		want Contract
	}{
		{"raid", Contract{Provides: []string{"raiding", "explore"}, Needs: []string{"income", "scout"}, Roles: []string{"brawler", "skirmisher", "medic"}}},
		{"scouting", Contract{Roles: []string{"scout"}}},
		{"market", Contract{Provides: []string{"claimMinerals", "contestDeposits", "reserve"}}},
		{"defense", Contract{Provides: []string{"threatLevel"}, Roles: []string{"defender"}}},
	} {
		got := c[tc.mod]
		if !slices.Equal(got.Provides, tc.want.Provides) || !slices.Equal(got.Needs, tc.want.Needs) || !slices.Equal(got.Roles, tc.want.Roles) {
			t.Errorf("%s: %+v, want %+v", tc.mod, got, tc.want)
		}
	}
	if s := Slots(); len(s) != 1 || s[0].Fact != "raiding" || !slices.Equal(s[0].Modules, []string{"raid", "assault"}) {
		t.Errorf("slots %+v, want raiding: raid, assault", s)
	}
}

// Every module with what it needs loads, alone, with each slot's choice, and all but the other
// choices together: the New World dialog makes no mix the bot refuses.
func TestWithNeedsLoads(t *testing.T) {
	specs := map[string]bool{}
	for _, m := range ModuleOrder {
		specs[strings.Join(WithNeeds([]string{m}), "+")] = true
		specs[strings.Join(WithNeeds([]string{"economy", m}), "+")] = true
	}
	for _, s := range Slots() {
		for _, pick := range s.Modules {
			all := slices.DeleteFunc(slices.Clone(ModuleOrder), func(m string) bool { return m != pick && slices.Contains(s.Modules, m) })
			specs[strings.Join(WithNeeds(all), "+")] = true
		}
	}
	for spec := range specs {
		if err := attach(t, spec); err != nil {
			t.Errorf("%s: %v", spec, err)
		}
	}
	if got := WithNeeds([]string{"raid"}); !slices.Equal(got, []string{"economy", "raid", "scouting"}) {
		t.Errorf("raid with its needs: %v", got)
	}
	if got := WithNeeds([]string{"remotes"}); !slices.Equal(got, []string{"defense", "scouting", "remotes"}) {
		t.Errorf("remotes with its needs: %v", got)
	}
}

// A module is needed by those that need what only it meets in the mix.
func TestNeededBy(t *testing.T) {
	starter, raider := CompositionModules["starter"], CompositionModules["raider"]
	for _, tc := range []struct {
		mods   []string
		module string
		want   []string
	}{
		{starter, "defense", []string{"remotes", "expansion", "industry", "assault"}},
		{starter, "scouting", []string{"remotes"}},
		{starter, "powerbanks", nil},
		{raider, "economy", []string{"raid"}},
		{raider, "scouting", []string{"raid"}},
		{raider, "defense", nil},
	} {
		if got := NeededBy(tc.mods, tc.module); !slices.Equal(got, tc.want) {
			t.Errorf("%s in %v needed by %v, want %v", tc.module, tc.mods, got, tc.want)
		}
	}
}
