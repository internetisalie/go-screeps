//go:build race

package lua

// raceSlowdown scales wall-clock bounds in tests: the race detector makes code several times
// slower.
const raceSlowdown = 5
