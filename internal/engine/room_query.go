package engine

import "sort"

// FIND_* constants matching Screeps Room.find() API.
const (
	FindExitTop                  = 1
	FindExitRight                = 3
	FindExitBottom               = 5
	FindExitLeft                 = 7
	FindExit                     = 10
	FindCreeps                   = 101
	FindMyCreeps                 = 102
	FindHostileCreeps            = 103
	FindSourcesActive            = 104
	FindSources                  = 105
	FindDroppedResources         = 106
	FindStructures               = 107
	FindMyStructures             = 108
	FindHostileStructures        = 109
	FindFlags                    = 110
	FindConstructionSites        = 111
	FindMySpawns                 = 112
	FindHostileSpawns            = 113
	FindMyConstructionSites      = 114
	FindHostileConstructionSites = 115
	FindMinerals                 = 116
	FindTombstones               = 118
	FindPowerCreeps              = 119
	FindMyPowerCreeps            = 120
	FindHostilePowerCreeps       = 121
	FindDeposits                 = 122
	FindRuins                    = 123
)

// EntitiesAt returns all entities located at (x, y) sorted deterministically by ID.
func (r *Room) EntitiesAt(x, y int) []*Entity {
	var out []*Entity
	for _, e := range r.Entities {
		if e.X == x && e.Y == y {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// FindController returns the room's controller entity, or nil if none.
func (r *Room) FindController() *Entity {
	for _, e := range r.Entities {
		if e.Type == StructureController {
			return e
		}
	}
	return nil
}
