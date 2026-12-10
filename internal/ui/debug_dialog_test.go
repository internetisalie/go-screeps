package ui

import "testing"

// The all-bots debugger dialog gives a count of the bots it attaches, not their names, so it
// reads the same with two bots or two hundred.
func TestAttachesAll(t *testing.T) {
	for n, want := range map[int]string{0: "No bots are loaded.", 1: "Attaches the one bot.", 2: "Attaches all 2 bots.", 200: "Attaches all 200 bots."} {
		if got := attachesAll(n); got != want {
			t.Errorf("attachesAll(%d) = %q, want %q", n, got, want)
		}
	}
}
