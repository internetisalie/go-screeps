package ui

import (
	"testing"

	"go-screeps/internal/engine"
	"go-screeps/internal/lua"
	"go-screeps/internal/screeps"
)

func TestBlueprintOverlayTracksConstruction(t *testing.T) {
	plan := []lua.PlannedStructure{{Kind: engine.StructureRoad, X: 5, Y: 6}, {Kind: engine.StructureRampart, X: 5, Y: 6}}
	objects := []screeps.RoomObject{{Type: engine.TypeCreep, X: 5, Y: 6}}
	if got := len(blueprintMarkers(plan, objects)); got != 2 {
		t.Fatalf("creep obscured planned structures: %d markers", got)
	}
	objects = append(objects, screeps.RoomObject{Type: engine.TypeConstructionSite, X: 5, Y: 6, Raw: map[string]any{"structureType": engine.StructureRoad}})
	if ops := blueprintMarkers(plan, objects); len(ops) != 1 || ops[0].Fill != "" {
		t.Fatalf("road site should leave only the rampart outline: %+v", ops)
	}
	objects = append(objects, screeps.RoomObject{Type: engine.StructureRampart, X: 5, Y: 6})
	if got := len(blueprintMarkers(plan, objects)); got != 0 {
		t.Fatalf("finished plan still has %d markers", got)
	}
}
