package ui

import (
	"testing"

	"go-screeps/internal/lua"
)

func TestGroupDigits(t *testing.T) {
	for v, want := range map[float64]string{0: "0", 999: "999", 1000: "1,000", 9985.4: "9,985", 1234567: "1,234,567", -2500: "-2,500"} {
		if got := groupDigits(v); got != want {
			t.Errorf("groupDigits(%v) = %q, want %q", v, got, want)
		}
	}
}

// The status dot ranks failures over interrupts over a low bucket.
func TestBotHealth(t *testing.T) {
	sty := defaultViewerStyle
	for _, tc := range []struct {
		st   lua.TurnStats
		want string
	}{
		{lua.TurnStats{}, "no turns yet"},
		{lua.TurnStats{Turns: 5, Failed: 1, Interrupted: 2, Bucket: 100}, "1 failed turns"},
		{lua.TurnStats{Turns: 5, Interrupted: 2, Bucket: 100}, "2 interrupted"},
		{lua.TurnStats{Turns: 5, Bucket: bucketLow - 1}, "bucket low"},
		{lua.TurnStats{Turns: 5, Bucket: bucketLow}, "running"},
	} {
		if _, got := botHealth(sty, tc.st); got != tc.want {
			t.Errorf("botHealth(%+v) = %q, want %q", tc.st, got, tc.want)
		}
	}
}
