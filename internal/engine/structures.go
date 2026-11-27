package engine

// Structure type constants.
const (
	STRUCTURE_SPAWN      = "spawn"
	STRUCTURE_EXTENSION  = "extension"
	STRUCTURE_ROAD       = "road"
	STRUCTURE_WALL       = "constructedWall"
	STRUCTURE_RAMPART    = "rampart"
	STRUCTURE_LINK       = "link"
	STRUCTURE_STORAGE    = "storage"
	STRUCTURE_TOWER      = "tower"
	STRUCTURE_CONTAINER  = "container"
	STRUCTURE_CONTROLLER = "controller"
	STRUCTURE_EXTRACTOR  = "extractor"
)

// IsStructure reports whether this entity is a built structure (including controller).
func (e *Entity) IsStructure() bool {
	switch e.Type {
	case STRUCTURE_SPAWN, STRUCTURE_EXTENSION, STRUCTURE_ROAD, STRUCTURE_WALL,
		STRUCTURE_RAMPART, STRUCTURE_LINK, STRUCTURE_STORAGE, STRUCTURE_TOWER,
		STRUCTURE_CONTAINER, STRUCTURE_CONTROLLER, STRUCTURE_EXTRACTOR:
		return true
	default:
		return false
	}
}
