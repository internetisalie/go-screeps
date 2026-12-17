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
	_, ok := StructureKinds[e.Type]
	return ok
}
