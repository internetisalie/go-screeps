package engine

// Room dimensions and terrain bitmasks.
const (
	RoomSize           = 50
	TERRAIN_MASK_PLAIN = 0
	TERRAIN_MASK_WALL  = 1
	TERRAIN_MASK_SWAMP = 2
)

// InBounds reports whether (x, y) is inside the 50x50 room grid.
func InBounds(x, y int) bool {
	return x >= 0 && x < RoomSize && y >= 0 && y < RoomSize
}

// TerrainAt returns the terrain code (0=plain, 1=wall, 2=swamp) at (x, y). Out-of-bounds returns wall.
func (r *Room) TerrainAt(x, y int) uint8 {
	if !InBounds(x, y) {
		return TERRAIN_MASK_WALL
	}
	return r.Terrain[y*RoomSize+x]
}

// TerrainString encodes the 50x50 terrain grid as a 2500-char string ('0', '1', '2').
func (r *Room) TerrainString() string {
	buf := make([]byte, RoomSize*RoomSize)
	for i, t := range r.Terrain {
		switch t {
		case TERRAIN_MASK_WALL:
			buf[i] = '1'
		case TERRAIN_MASK_SWAMP:
			buf[i] = '2'
		default:
			buf[i] = '0'
		}
	}
	return string(buf)
}

// HasRoad reports whether there is a built road at (x, y).
func (r *Room) HasRoad(x, y int) bool {
	for _, e := range r.Entities {
		if e.Type == STRUCTURE_ROAD && e.X == x && e.Y == y {
			return true
		}
	}
	return false
}

// IsWalkable reports whether (x, y) is passable terrain with no blocking structures (and optionally no creeps).
func (r *Room) IsWalkable(x, y int, ignoreCreeps bool) bool {
	return r.IsWalkableFor(x, y, "", ignoreCreeps)
}

// IsWalkableFor reports whether (x, y) is passable for moverUser.
func (r *Room) IsWalkableFor(x, y int, moverUser string, ignoreCreeps bool) bool {
	if !InBounds(x, y) {
		return false
	}
	if r.TerrainAt(x, y) == TERRAIN_MASK_WALL {
		return false
	}
	for _, e := range r.Entities {
		if e.X != x || e.Y != y {
			continue
		}
		if e.Type == TYPE_CREEP && ignoreCreeps {
			continue
		}
		if e.IsObstacle(moverUser) {
			return false
		}
	}
	return true
}
