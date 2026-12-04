package ui

import (
	"fmt"

	"go-screeps/internal/screeps"
)

// tileCost is what a tile costs a moving creep, as the engine reckons it: the step cost a
// path search gives it by default (rooms.js getPathfindingGrid2 over plainCost 1, swampCost
// 5) and the fatigue each body part other than MOVE gains stepping onto it.
type tileCost struct {
	path    int    // the step cost; 255 blocks
	why     string // what sets path, when not the terrain
	fatigue int    // per part; 0 on a tile nothing can enter
	// owner is a private rampart's or an obstacle site's owner, the one player whose creeps
	// see the tile differently: a rampart lets only them through, a site blocks only them.
	owner, ownerWhy string
	ownerPath       int
	creep           bool // a creep stands here, which blocks a search that does not ignore creeps
}

// walkableTypes are the objects a creep can stand on (movement.js checkObstacleAtXY); every
// other object is an obstacle, a rampart and a construction site aside.
var walkableTypes = map[string]bool{
	"road": true, "container": true, "resource": true, "tombstone": true, "ruin": true,
	"flag": true, "portal": true, "creep": true, "powerCreep": true,
}

// obstacleSiteTypes are the structures whose construction sites block their owner's creeps.
var obstacleSiteTypes = map[string]bool{
	"spawn": true, "constructedWall": true, "extension": true, "link": true, "storage": true,
	"tower": true, "observer": true, "powerSpawn": true, "lab": true, "terminal": true,
	"nuker": true, "factory": true, "invaderCore": true,
}

func tileCostOf(terrain string, objs []screeps.RoomObject, users map[string]string) tileCost {
	c := terrainCost(terrain)
	for _, o := range objs {
		if o.Type == "road" {
			c.path, c.why, c.fatigue = 1, "road", 1
		}
	}
	name := func(id string) string {
		if n := users[id]; n != "" {
			return n
		}
		return id
	}
	for _, o := range objs {
		if !c.add(o, name) {
			return c
		}
	}
	return c
}

// terrainCost is a bare tile's cost: plain 1, swamp 5, wall blocked.
func terrainCost(terrain string) tileCost {
	switch terrain {
	case "wall", "wall+swamp":
		return tileCost{path: 255, why: "wall"}
	case "swamp":
		return tileCost{path: 5, fatigue: 10}
	}
	return tileCost{path: 1, fatigue: 2}
}

// add counts one object on the tile, roads already counted. It reports false once an
// obstacle has blocked the tile to everyone, when nothing else can change the cost.
func (c *tileCost) add(o screeps.RoomObject, name func(string) string) bool {
	switch {
	case o.Type == "creep" || o.Type == "powerCreep":
		c.creep = true
	case walkableTypes[o.Type]:
	case o.Type == "rampart":
		if public, _ := o.Raw["isPublic"].(bool); !public && o.User != "" {
			c.owner, c.ownerPath, c.ownerWhy = name(o.User), c.path, c.why
			c.path, c.why = 255, "rampart"
		}
	case o.Type == "constructionSite":
		if st, _ := o.Raw["structureType"].(string); obstacleSiteTypes[st] && o.User != "" {
			c.owner, c.ownerPath, c.ownerWhy = name(o.User), 255, st+" site"
		}
	default:
		c.path, c.why, c.fatigue, c.owner = 255, o.Type, 0, ""
		return false
	}
	return true
}

// terrainLine is the terrain and the fatigue a step onto it costs.
func (c tileCost) terrainLine(terrain string) string {
	if c.fatigue == 0 {
		return "Terrain: " + terrain
	}
	return fmt.Sprintf("Terrain: %s • Fatigue %d per part", terrain, c.fatigue)
}

// pathLine is the step cost a path search gives the tile, and to whom it differs.
func (c tileCost) pathLine() string {
	line := fmt.Sprintf("Path cost: %d", c.path)
	if c.why != "" {
		line += " (" + c.why + ")"
	}
	if c.owner != "" {
		owner := fmt.Sprintf("%d for %s", c.ownerPath, c.owner)
		if c.ownerWhy != "" {
			owner += " (" + c.ownerWhy + ")"
		}
		line += " • " + owner
	}
	if c.creep {
		line += " • creep here"
	}
	return line
}
