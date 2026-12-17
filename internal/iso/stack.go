package iso

import (
	"slices"

	"go-screeps/internal/screeps"
)

// stackStep is how far an object on a tile is raised for each object under it, as a share of
// that object's box height: models overlap rather than stand on each other's tops.
const stackStep = 0.65

// stackLifts walks objs, a tile's objects in drawing order, calling at with each one, how far it
// is raised and its box; an object with no height, as a road, raises nothing.
func stackLifts(objs []screeps.RoomObject, z float32, at func(obj screeps.RoomObject, lift, h, scale float32)) {
	var lift float32
	for _, obj := range objs {
		h, sc := objectBoxMetrics(obj.Type, z)
		at(obj, lift, h, sc)
		lift += max(h, 0) * stackStep
	}
}

// stackLift is how far an object drawn on top of objs is raised.
func stackLift(objs []screeps.RoomObject, z float32) float32 {
	var top float32
	stackLifts(objs, z, func(_ screeps.RoomObject, lift, h, _ float32) { top = lift + max(h, 0)*stackStep })
	return top
}

// stackTop is how far above the tile's centre the stack of objs, in drawing order, reaches as
// drawn, and the widest box in it.
func stackTop(objs []screeps.RoomObject, z float32) (top, scale float32) {
	stackLifts(objs, z, func(_ screeps.RoomObject, lift, h, sc float32) {
		if h > 0 {
			top, scale = max(top, lift+h+sc*(BaseH/2)*z), max(scale, sc)
		}
	})
	return top, scale
}

// tileObjects are the objects drawn on (x, y), in the order they are drawn: by layer, creeps last.
func tileObjects(snap *screeps.RoomSnapshot, x, y int) []screeps.RoomObject {
	var objs []screeps.RoomObject
	for _, obj := range snap.Objects {
		if obj.X == x && obj.Y == y && !isSpawningCreep(obj) {
			objs = append(objs, obj)
		}
	}
	slices.SortStableFunc(objs, func(a, b screeps.RoomObject) int { return layerOrder(a.Type) - layerOrder(b.Type) })
	return objs
}
