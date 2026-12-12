package main

import (
	"strings"
	"testing"
)

func TestRoundRobinPairingsPlayEachPairInBothSeats(t *testing.T) {
	got := roundRobinPairings([]string{"a", "b", "c"}, []int64{1, 2})
	if len(got) != 12 {
		t.Fatalf("got %d matches, want 3 pairs x 2 seats x 2 seeds = 12", len(got))
	}
	seats := map[pairing]int{}
	for _, p := range got {
		seats[p]++
	}
	for _, p := range []pairing{{1, "a", "b"}, {1, "b", "a"}, {2, "c", "b"}, {2, "a", "c"}} {
		if seats[p] != 1 {
			t.Fatalf("%v played %d times, want 1", p, seats[p])
		}
	}
}

func TestParseBotsRejectsRepeatsAndSingles(t *testing.T) {
	if _, err := parseBots("starter,raider,economy+defense"); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"starter", "starter,starter", "starter,nosuch"} {
		if _, err := parseBots(bad); err == nil {
			t.Fatalf("parseBots(%q): want an error", bad)
		}
	}
}

func match(seed int64, a, b string, aSpawns, bSpawns int) *matchMeasure {
	return &matchMeasure{Seed: seed, Ticks: 2000, Players: []*playerMeasure{
		{Name: "H", Bot: a, Spawns: aSpawns, ticks: 2000},
		{Name: "R", Bot: b, Spawns: bSpawns, ticks: 2000},
	}}
}

func TestPrintRoundRobinCountsWinsBySpawnsLeft(t *testing.T) {
	ms := []*matchMeasure{
		match(1, "starter", "raider", 1, 0), // starter wins
		match(1, "raider", "starter", 1, 1), // drawn
		match(2, "starter", "raider", 0, 2), // raider wins
		match(2, "raider", "starter", 0, 1), // starter wins
	}
	var out strings.Builder
	printRoundRobin(&out, []string{"starter", "raider"}, ms)
	rows := map[string][][]string{}
	for l := range strings.SplitSeq(out.String(), "\n") {
		if f := strings.Fields(l); len(f) > 1 && !strings.HasPrefix(l, " ") {
			rows[f[0]] = append(rows[f[0]], f)
		}
	}
	// Standings first, then the head-to-head row.
	if s := rows["starter"]; len(s) != 2 || s[0][1] != "2-1-1" || s[1][2] != "2-1-1" {
		t.Fatalf("starter rows %v, want 2-1-1 in the standings and against raider:\n%s", s, out.String())
	}
	if r := rows["raider"]; len(r) != 2 || r[0][1] != "1-1-2" || r[1][1] != "1-1-2" {
		t.Fatalf("raider rows %v, want 1-1-2 in the standings and against starter:\n%s", r, out.String())
	}
}
