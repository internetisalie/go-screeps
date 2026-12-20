//go:build !race

package lua

// raceSlowdown scales wall-clock bounds in tests: 1 without the race detector.
const raceSlowdown = 1
