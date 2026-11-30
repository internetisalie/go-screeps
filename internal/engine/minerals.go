package engine

import (
	"hash/fnv"
	"strconv"
)

// Minerals (creeps/harvest.js, minerals/tick.js, extractors/tick.js): a mineral is harvested
// only through an active extractor its harvester may use, which then cools down; once empty
// it regenerates after MINERAL_REGEN_TIME, to the amount its density gives, and its density
// may change.
const (
	ExtractorCooldown    = 5
	MineralRegenTime     = 50000
	MineralDensityChange = 0.05

	DensityLow      = 1
	DensityModerate = 2
	DensityHigh     = 3
	DensityUltra    = 4
)

// MineralDensity is the amount a mineral of each density holds (MINERAL_DENSITY).
var MineralDensity = [...]int{DensityLow: 15000, DensityModerate: 35000, DensityHigh: 70000, DensityUltra: 100000}

// mineralDensityProbability is MINERAL_DENSITY_PROBABILITY: cumulative, by density.
var mineralDensityProbability = [...]float64{DensityLow: 0.1, DensityModerate: 0.5, DensityHigh: 0.9, DensityUltra: 1.0}

// pickDensity is the density MINERAL_DENSITY_PROBABILITY gives the draw r in [0, 1).
func pickDensity(r float64) int {
	for d := DensityLow; d < DensityUltra; d++ {
		if r <= mineralDensityProbability[d] {
			return d
		}
	}
	return DensityUltra
}

// densityOrDefault is d, or DENSITY_HIGH (the 70000 every mineral held before densities) when
// a save or db.json gives none.
func densityOrDefault(d int) int {
	if d < DensityLow || d > DensityUltra {
		return DensityHigh
	}
	return d
}

// mineralRandom stands in for minerals/tick.js's Math.random: a draw from the mineral's id,
// the tick and the draw's number, so replays and reloaded saves regenerate alike.
func mineralRandom(id string, tick int64, n int) float64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(id + ":" + strconv.FormatInt(tick, 10) + ":" + strconv.Itoa(n)))
	return float64(h.Sum64()>>11) / (1 << 53)
}

// tickMineral follows minerals/tick.js. As in tickController, the reference's gameTime is
// GameTime-1 here.
func tickMineral(e *Entity, w *World) {
	if e.MineralAmount > 0 {
		return
	}
	now := w.GameTime - 1
	e.Density = densityOrDefault(e.Density)
	if e.NextRegenerationTime == 0 {
		e.NextRegenerationTime = now + MineralRegenTime
	}
	if now < e.NextRegenerationTime-1 {
		return
	}
	e.NextRegenerationTime = 0
	e.MineralAmount = MineralDensity[e.Density]
	if e.Density == DensityLow || e.Density == DensityUltra || mineralRandom(e.ID, now, 0) < MineralDensityChange {
		old := e.Density
		for n := 1; e.Density == old; n++ {
			e.Density = pickDensity(mineralRandom(e.ID, now, n))
		}
	}
}

// tickExtractor follows extractors/tick.js: the cooldown counts down each tick, and an
// extractor harvested through this tick starts EXTRACTOR_COOLDOWN. Harvests check the
// cooldown the tick started with, so every creep at the mineral can harvest on the same tick.
func tickExtractor(e *Entity) {
	if e.Cooldown > 0 {
		e.Cooldown--
	}
	if e.extracted {
		e.Cooldown = ExtractorCooldown
		e.extracted = false
	}
}

// mineralExtractor returns the extractor on the mineral's tile, if any.
func mineralExtractor(room *Room, mineral *Entity) *Entity {
	for _, e := range room.Entities {
		if e.Type == StructureExtractor && e.X == mineral.X && e.Y == mineral.Y {
			return e
		}
	}
	return nil
}

// mineralHarvestCode is game/creeps.js's extractor checks for harvesting a mineral.
func mineralHarvestCode(room *Room, mineral *Entity, user string) int {
	ext := mineralExtractor(room, mineral)
	switch {
	case ext == nil:
		return ErrNotFound
	case ext.User != "" && ext.User != user:
		return ErrNotOwner
	case !structureActive(room, ext):
		return ErrRCLNotEnough
	case ext.Cooldown > 0:
		return ErrTired
	}
	return OK
}
