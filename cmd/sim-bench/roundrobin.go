package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"runtime"
	"strings"
	"sync"

	"go-screeps/bots"
)

// pairing is one match of a round robin: home in the home room, rival in the rival room.
type pairing struct {
	seed        int64
	home, rival string
}

// roundRobinPairings is every pair of bots in both seats on each seed.
func roundRobinPairings(bots []string, seeds []int64) []pairing {
	var out []pairing
	for _, seed := range seeds {
		for i, a := range bots {
			for _, b := range bots[i+1:] {
				out = append(out, pairing{seed, a, b}, pairing{seed, b, a})
			}
		}
	}
	return out
}

// parseBots reads a comma-separated list of compositions, checking each and that none is
// listed twice.
func parseBots(list string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for b := range strings.SplitSeq(list, ",") {
		b = strings.TrimSpace(b)
		if _, _, err := bots.Composition(b); err != nil {
			return nil, err
		}
		if seen[b] {
			return nil, fmt.Errorf("round robin: %s listed twice", b)
		}
		seen[b] = true
		out = append(out, b)
	}
	if len(out) < 2 {
		return nil, fmt.Errorf("round robin %q: want at least two compositions", list)
	}
	return out, nil
}

// runRoundRobin plays every pair of the compositions in list in both seats on each seed, at
// most half the CPUs at a time (the bots run under real CPU limits), prints the standings and
// the head-to-head table and, given a path, writes the matches as JSON.
func runRoundRobin(list, seedSpec string, ticks int, home, rival, jsonPath string, noSafeMode bool) {
	names, err := parseBots(list)
	if err != nil {
		log.Fatal(err)
	}
	if seedSpec == "" {
		log.Fatal("-round-robin needs -measure seeds (\"1-3\")")
	}
	seeds, err := parseSeeds(seedSpec)
	if err != nil {
		log.Fatal(err)
	}
	if ticks < measureWindow {
		log.Fatalf("-round-robin needs -ticks of at least %d", measureWindow)
	}
	plays := roundRobinPairings(names, seeds)
	matches := make([]*matchMeasure, len(plays))
	errs := make([]error, len(plays))
	slots := make(chan struct{}, max(1, runtime.NumCPU()/2))
	var wg sync.WaitGroup
	for i, pl := range plays {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			matches[i], errs[i] = playMeasure(pl.seed, ticks, home, rival, pl.home, pl.rival, noSafeMode)
		})
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			log.Fatal(err)
		}
	}
	printRoundRobin(os.Stdout, names, matches)
	if jsonPath != "" {
		data, err := json.MarshalIndent(matches, "", "  ")
		if err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(jsonPath, data, 0o644); err != nil {
			log.Fatal(err)
		}
	}
}

// result is how a match ended for each of its two players: a player won when it ended with a
// spawn and the other without one; otherwise the match is drawn.
type result int

const (
	drawn result = iota
	won
	lost
)

func matchResult(m *matchMeasure, p *playerMeasure) result {
	for _, o := range m.Players {
		if o == p {
			continue
		}
		switch {
		case p.Spawns > 0 && o.Spawns == 0:
			return won
		case p.Spawns == 0 && o.Spawns > 0:
			return lost
		}
	}
	return drawn
}

// record is won, drawn and lost counts.
type record [3]int

func (r record) String() string { return fmt.Sprintf("%d-%d-%d", r[won], r[drawn], r[lost]) }

// printRoundRobin writes the standings, one row per composition over all its matches, and
// the head-to-head table, row against column, as won-drawn-lost.
func printRoundRobin(w io.Writer, names []string, matches []*matchMeasure) {
	if len(matches) == 0 {
		return
	}
	pf := func(format string, a ...any) { _, _ = fmt.Fprintf(w, format, a...) } // a failed write to the report is not worth stopping for
	total := map[string]record{}
	vs := map[[2]string]record{}
	for _, m := range matches {
		for _, p := range m.Players {
			r := matchResult(m, p)
			t := total[p.Bot]
			t[r]++
			total[p.Bot] = t
			for _, o := range m.Players {
				if o != p {
					v := vs[[2]string{p.Bot, o.Bot}]
					v[r]++
					vs[[2]string{p.Bot, o.Bot}] = v
				}
			}
		}
	}
	width := 8
	for _, n := range names {
		width = max(width, len(n))
	}
	pf("=== Round robin: %d compositions, %d matches of %d ticks (each pair in both seats per seed) ===\n",
		len(names), len(matches), matches[0].Ticks)
	pf("%-*s %7s %6s %6s %6s %9s %9s %9s %6s\n", width, "bot", "W-D-L", "RCL2", "RCL3", "RCL4", "energy/t", "late/t", "used/t", "kept")
	sums := summariseBy(matches, func(p *playerMeasure) string { return p.Bot })
	for _, n := range names {
		for _, s := range sums {
			if s.name == n {
				pf("%-*s %7s %6s %6s %6s %9.2f %9.2f %9.2f %6s\n", width, n, total[n], s.rcl[2], s.rcl[3], s.rcl[4], s.energy, s.late, s.used, s.kept)
			}
		}
	}
	pf("\nHead to head (row against column, won-drawn-lost):\n%-*s", width, "")
	for _, n := range names {
		pf(" %*s", width, n)
	}
	pf("\n")
	for _, a := range names {
		pf("%-*s", width, a)
		for _, b := range names {
			cell := "-"
			if a != b {
				cell = vs[[2]string{a, b}].String()
			}
			pf(" %*s", width, cell)
		}
		pf("\n")
	}
}
