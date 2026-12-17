package engine

import "sort"

// StrongholdExpandInterval is how often deployed cores of level > 0 are checked for
// spreading a level-0 core to a neighbouring room (backend/lib/strongholds.js).
const StrongholdExpandInterval = 900

// expandStrongholdsLocked is expandStrongholds (backend/lib/strongholds.js): every
// StrongholdExpandInterval ticks, each deployed core of level > 0 whose nextExpandTime has
// passed tries to place a level-0 core in a reachable unowned room of the sector.
// w.mu is held for writing.
func (w *World) expandStrongholdsLocked() {
	if !w.Strongholds || w.GameTime%StrongholdExpandInterval != 0 {
		return
	}
	names := make([]string, 0, len(w.Rooms))
	for name := range w.Rooms {
		names = append(names, name)
	}
	sort.Strings(names)
	var cores []*Entity
	for _, name := range names {
		room := w.Rooms[name]
		for _, id := range sortedEntityIDs(room) {
			e := room.Entities[id]
			if e.Type == StructureInvaderCore && e.Level > 0 && e.Core != nil &&
				e.Core.DeployTime == 0 && e.Core.NextExpandTime > 0 && e.Core.NextExpandTime < w.GameTime {
				cores = append(cores, e)
			}
		}
	}
	for _, core := range cores {
		w.expandStrongholdLocked(core)
	}
}

func (w *World) expandStrongholdLocked(core *Entity) bool {
	core.Core.NextExpandTime = w.GameTime + InvaderCoreExpandTime[core.Level]
	rnd := &strongholdRandom{key: core.ID + ":expand", tick: w.GameTime}

	targetRoom, ctrl := w.findExpandTarget(core.Room, rnd)
	if targetRoom == nil || ctrl == nil {
		return false
	}
	x, y, ok := findFreePosNear(targetRoom, ctrl.X, ctrl.Y, 5, rnd)
	if !ok {
		return false
	}
	id := w.nextEntityID("core")
	targetRoom.Entities[id] = &Entity{
		ID: id, Type: StructureInvaderCore, Room: targetRoom.Name, X: x, Y: y,
		User: InvaderUserID, Level: 0, Hits: InvaderCoreHits, HitsMax: InvaderCoreHits,
		Store: map[string]int{}, StrongholdID: core.StrongholdID,
		DecayTime: core.DecayTime, Effects: cloneEffects(core.Effects),
		Core: &CoreInfo{},
	}
	return true
}

func (w *World) findExpandTarget(startRoom string, rnd *strongholdRandom) (*Room, *Entity) {
	open := []string{startRoom}
	visited := map[string]bool{startRoom: true}
	for len(open) > 0 {
		curName := open[0]
		open = open[1:]
		cur := w.Rooms[curName]
		if cur == nil {
			continue
		}
		exits := shuffledRoomExits(cur, rnd)
		for _, d := range exits {
			nextName, ok := AdjacentRoomName(curName, d[0], d[1])
			if !ok || IsHighwayRoom(nextName) {
				continue
			}
			nextRoom := w.Rooms[nextName]
			if nextRoom == nil {
				continue
			}
			ctrl := nextRoom.FindController()
			hasCore := roomHasInvaderCore(nextRoom)
			if ctrl != nil && ctrl.User == "" && !hasCore {
				return nextRoom, ctrl
			}
			if (ctrl == nil || hasCore) && !visited[nextName] {
				visited[nextName] = true
				open = append(open, nextName)
			}
		}
	}
	return nil, nil
}

func shuffledRoomExits(room *Room, rnd *strongholdRandom) [][2]int {
	type exitDef struct {
		edge   int
		dx, dy int
	}
	all := []exitDef{
		{FindExitTop, 0, -1},
		{FindExitRight, 1, 0},
		{FindExitBottom, 0, 1},
		{FindExitLeft, -1, 0},
	}
	var open [][2]int
	for _, e := range all {
		if room.RoomHasExitEdge(e.edge) {
			open = append(open, [2]int{e.dx, e.dy})
		}
	}
	out := make([][2]int, len(open))
	for i, item := range open {
		r := int(rnd.next() * float64(i+1))
		if r != i {
			out[i] = out[r]
		}
		out[r] = item
	}
	return out
}

// IsHighwayRoom reports whether name lies on a highway line (a coordinate on a multiple of 10);
// a name that is not a room counts as one.
func IsHighwayRoom(name string) bool {
	wx, wy, ok := ParseRoomCoords(name)
	if !ok {
		return true
	}
	mod10 := func(v int) int {
		if v < 0 {
			v = -v - 1
		}
		return v % 10
	}
	return mod10(wx) == 0 || mod10(wy) == 0
}

func roomHasInvaderCore(room *Room) bool {
	for _, e := range room.Entities {
		if e.Type == StructureInvaderCore {
			return true
		}
	}
	return false
}

func findFreePosNear(room *Room, cx, cy, radius int, rnd *strongholdRandom) (int, int, bool) {
	blocked := map[[2]int]bool{}
	for _, e := range room.Entities {
		if e.Type == StructureRampart || IsObstacleType(e.Type) {
			blocked[[2]int{e.X, e.Y}] = true
		}
	}
	x1, x2 := max(1, cx-radius), min(RoomSize-2, cx+radius)
	y1, y2 := max(1, cy-radius), min(RoomSize-2, cy+radius)
	var free [][2]int
	for x := x1; x <= x2; x++ {
		for y := y1; y <= y2; y++ {
			if room.TerrainAt(x, y) != TerrainMaskWall && !blocked[[2]int{x, y}] {
				free = append(free, [2]int{x, y})
			}
		}
	}
	if len(free) == 0 {
		return 0, 0, false
	}
	p := free[rnd.sample(len(free))]
	return p[0], p[1], true
}

// sectorHasActiveCore reports whether the sector containing roomName holds a deployed
// invader core of level > 0 (used to gate invader raids when Strongholds are enabled).
func (w *World) sectorHasActiveCore(roomName string) bool {
	wx, wy, ok := ParseRoomCoords(roomName)
	if !ok {
		return false
	}
	want := sectorOf(wx, wy)
	for name, rm := range w.Rooms {
		rx, ry, ok := ParseRoomCoords(name)
		if !ok || sectorOf(rx, ry) != want {
			continue
		}
		for _, e := range rm.Entities {
			if e.Type == StructureInvaderCore && e.Level > 0 && (e.Core == nil || e.Core.DeployTime == 0) {
				return true
			}
		}
	}
	return false
}
