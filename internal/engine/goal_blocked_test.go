package engine

import (
	"fmt"
	"math/rand"
	"testing"
)

// GoalTilesBlocked must agree with SearchPath: from one step outside the goal
// range, the search returns an empty path exactly when every goal tile is blocked.
func TestGoalTilesBlockedMatchesSearchPath(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	agreeBlocked := 0
	for trial := 0; trial < 4000; trial++ {
		gx, gy := 2+rng.Intn(46), 2+rng.Intn(46)
		r := rng.Intn(3)
		room := crowdedGoalRoom(rng, gx, gy, r)
		sx, sy, found := startOutsideGoalRange(rng, room, gx, gy, r)
		if !found {
			continue
		}
		goal := Goal{X: gx, Y: gy, Range: r}
		opts := PathOpts{MoverUser: "me"}
		empty := len(SearchPath(room, sx, sy, []Goal{goal}, opts).Path) == 0
		blocked := GoalTilesBlocked(room, goal, opts)
		if blocked && !empty {
			t.Fatalf("trial %d: GoalTilesBlocked true but SearchPath found a path (goal %+v start %d,%d)", trial, goal, sx, sy)
		}
		if blocked {
			agreeBlocked++
		}
	}
	if agreeBlocked < 100 {
		t.Fatalf("only %d blocked cases exercised", agreeBlocked)
	}
}

// crowdedGoalRoom builds a room with random walls around the goal square of range r at
// (gx, gy) and random creeps and structures, blocking and not, on most goal tiles.
func crowdedGoalRoom(rng *rand.Rand, gx, gy, r int) *Room {
	room := &Room{Name: "W0N0", Entities: make(map[string]*Entity)}
	for y := gy - r - 2; y <= gy+r+2; y++ {
		for x := gx - r - 2; x <= gx+r+2; x++ {
			if InBounds(x, y) && rng.Intn(6) == 0 {
				room.Terrain[y*RoomSize+x] = TerrainMaskWall
			}
		}
	}
	// Crowd the goal square; vary obstacle types, including non-blocking ones.
	types := []string{TypeCreep, TypeCreep, TypeCreep, StructureRoad, StructureContainer, StructureExtension, StructureRampart}
	for y := gy - r; y <= gy+r; y++ {
		for x := gx - r; x <= gx+r; x++ {
			if rng.Intn(10) < 8 {
				typ := types[rng.Intn(len(types))]
				id := fmt.Sprintf("e%d_%d", x, y)
				room.Entities[id] = &Entity{ID: id, Type: typ, X: x, Y: y, User: []string{"me", "foe"}[rng.Intn(2)]}
			}
		}
	}
	return room
}

// startOutsideGoalRange picks a random free tile exactly one step outside range r of
// (gx, gy), giving up after 40 draws.
func startOutsideGoalRange(rng *rand.Rand, room *Room, gx, gy, r int) (sx, sy int, found bool) {
	// Start one step outside the range on a free tile.
	for tries := 0; tries < 40 && !found; tries++ {
		dx, dy := rng.Intn(2*r+3)-(r+1), rng.Intn(2*r+3)-(r+1)
		if max(abs(dx), abs(dy)) != r+1 {
			continue
		}
		sx, sy = gx+dx, gy+dy
		found = InBounds(sx, sy) && room.Terrain[sy*RoomSize+sx] != TerrainMaskWall
	}
	return sx, sy, found
}
