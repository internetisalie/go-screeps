package engine

// Structure type constants.
const (
	StructureSpawn      = "spawn"
	StructureExtension  = "extension"
	StructureRoad       = "road"
	StructureWall       = "constructedWall"
	StructureRampart    = "rampart"
	StructureLink       = "link"
	StructureStorage    = "storage"
	StructureTower      = "tower"
	StructureContainer  = "container"
	StructureController = "controller"
	StructureExtractor  = "extractor"
	StructureTerminal   = "terminal"
	StructureLab        = "lab"
	StructureFactory    = "factory"
	StructurePowerBank  = "powerBank"
)

// IsStructure reports whether this entity is a built structure (including controller).
func (e *Entity) IsStructure() bool {
	switch e.Type {
	case StructureSpawn, StructureExtension, StructureRoad, StructureWall,
		StructureRampart, StructureLink, StructureStorage, StructureTower,
		StructureContainer, StructureController, StructureExtractor, StructureKeeperLair,
		StructureInvaderCore, StructureTerminal, StructureLab, StructureFactory, StructurePowerBank,
		StructurePowerSpawn, StructureObserver:
		return true
	default:
		return false
	}
}
