package iso

import (
	"testing"

	"go-screeps/internal/engine"
)

// Every structure type that stands up from the ground has a model.
func TestStructureKindsHaveModels(t *testing.T) {
	for typ := range engine.StructureKinds {
		if _, ok := objectModels[typ]; !ok && typ != engine.StructureRoad && typ != engine.StructureRampart {
			t.Errorf("%s has no model", typ)
		}
	}
}
