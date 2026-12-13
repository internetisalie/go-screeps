package lua

import (
	"fmt"

	"go-screeps/internal/engine"
)

// Colony is a starter bot's colony to develop: its player's name and room.
type Colony struct {
	Name, Room string
}

// Development is how far Develop takes colonies.
type Development struct {
	RCL int // controller level
	GCL int // the players' GCL, for their CPU limit
	// StorageEnergy and StorageMineral are what Develop puts in each colony's storage: energy,
	// and the room's own mineral.
	StorageEnergy, StorageMineral int
	// MaxTicks caps the ticks the planner runs; Settle is how many ticks with nothing new to
	// build but walls and ramparts end development early (the planner's perimeter grows a
	// few pieces at a time for thousands of ticks).
	MaxTicks, Settle int
}

// Develop raises each colony's controller to d.RCL and its player's GCL to d.GCL, then runs
// runner, whose bots must include each colony's starter, with every construction site they
// place built at once, until they place nothing but walls and ramparts for d.Settle ticks, so
// the colonies have the structures the starter's planner builds at that level. Their spawns,
// extensions, towers and storages are then stocked. The bots keep the Memory they made.
func Develop(runner *LocalRunner, colonies []Colony, d Development) error {
	w := runner.World()
	for _, c := range colonies {
		if err := w.SandboxRCL(c.Room, d.RCL); err != nil {
			return err
		}
		w.SandboxGCL(w.EnsureUser(c.Name), d.GCL)
	}
	quiet := 0
	for t := 0; t < d.MaxTicks && quiet < d.Settle; t++ {
		runner.StepTick()
		quiet++
		for _, c := range colonies {
			for _, st := range w.SandboxCompleteSites(c.Room) {
				if st != engine.StructureWall && st != engine.StructureRampart {
					quiet = 0
				}
			}
		}
	}
	for _, c := range colonies {
		if err := w.SandboxStockColony(c.Room, d.StorageEnergy, d.StorageMineral); err != nil {
			return fmt.Errorf("develop %s: %w", c.Room, err)
		}
	}
	return nil
}
