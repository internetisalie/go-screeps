package ui

import (
	"testing"

	"go-screeps/internal/engine"
)

func TestRoomAlerts(t *testing.T) {
	events := []engine.WorldEvent{
		{Room: "W1N1", Kind: "raid", Tick: 950},
		{Room: "W1N1", Kind: "combat", Tick: 960}, // fighting outranks the raid
		{Room: "W2N1", Kind: "raid", Tick: 990},
		{Room: "W3N1", Kind: "danger", Tick: 899}, // past the window
		{Room: "W4N1", Kind: "build", Tick: 999},
	}
	got := roomAlerts(events, 1000, []string{"W5N1"})
	want := map[string]roomAlert{"W1N1": combatAlert, "W2N1": raidAlert, "W5N1": raidAlert}
	if len(got) != len(want) {
		t.Fatalf("alerts %v, want %v", got, want)
	}
	for room, a := range want {
		if got[room] != a {
			t.Errorf("%s: %v, want %v", room, got[room], a)
		}
	}
}
