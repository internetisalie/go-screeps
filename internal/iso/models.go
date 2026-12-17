package iso

import "go-screeps/internal/screeps"

// objectModel is how an object type is drawn and how much of the screen it takes. All lengths
// are in half tile widths (BaseW/2 at the camera's zoom), from the tile's centre.
type objectModel struct {
	// kind is the model the objects shader raymarches; x, top and bottom bound the quad it draws
	// in: x to either side, top above and bottom below.
	kind, x, top, bottom float32
	// height is how far above the tile's centre the drawn model reaches, and width how far to
	// either side, as measured in the viewer; picking, stacking and the bars over objects take
	// them. Each is inside the quad.
	height, width float32
}

// objectModels are the types drawn with a model. Heights and widths were measured from the
// viewer at zoom 3.9 against the empty tile; the invader core's, the power creep's, the
// tombstone's and the ruin's, which no scene places, are estimated from like models.
var objectModels = map[string]objectModel{
	"spawn":           {1, 1.65, 1.95, 0.85, 1.32, 1.15},
	"keeperLair":      {1, 1.65, 1.95, 0.85, 1.32, 1.15}, // the spawn's model, coloured by the theme
	"controller":      {2, 1.65, 2.55, 0.85, 1.48, 0.88},
	"source":          {3, 1.50, 1.75, 0.80, 0.99, 0.90},
	"mineral":         {4, 1.50, 1.75, 0.80, 0.99, 0.90},
	"extension":       {5, 1.30, 1.45, 0.75, 0.55, 0.80},
	"tower":           {6, 1.60, 1.90, 0.85, 1.07, 0.90},
	"storage":         {7, 1.60, 1.85, 0.85, 0.99, 1.00},
	"factory":         {19, 1.60, 2.05, 0.85, 1.04, 0.90},
	"container":       {8, 1.25, 1.35, 0.72, 0.74, 0.73},
	"creep":           {9, 1.45, 1.72, 0.76, 0.69, 0.55},
	"powerCreep":      {24, 1.45, 2.40, 0.76, 0.96, 0.55},
	"resource":        {10, 1.10, 1.20, 0.65, 0.47, 0.27},
	"constructedWall": {11, 1.35, 1.40, 0.72, 1.04, 0.92},
	"tombstone":       {12, 1.30, 1.65, 0.72, 0.58, 0.40},
	"ruin":            {12, 1.30, 1.65, 0.72, 0.58, 0.40},
	"extractor":       {13, 1.55, 1.95, 0.82, 1.07, 0.88},
	"link":            {14, 1.32, 1.35, 0.72, 0.63, 0.88},
	"terminal":        {15, 1.50, 1.95, 0.80, 0.99, 0.96},
	"lab":             {18, 1.40, 1.85, 0.80, 1.02, 0.88},
	"invaderCore":     {17, 1.55, 2.05, 0.85, 1.13, 0.85},
	"deposit":         {20, 1.55, 2.70, 0.85, 1.37, 0.60},
	"powerBank":       {21, 1.60, 2.30, 0.85, 1.10, 0.90},
	"powerSpawn":      {22, 1.60, 2.20, 0.85, 1.02, 0.71},
	"observer":        {23, 1.45, 2.30, 0.82, 0.99, 0.75},
}

// ruinedTowerModel is the model for a ruin left by a tower, in place of the generic ruin
// headstone; it is picked as a ruin.
var ruinedTowerModel = objectModel{16, 1.60, 1.90, 0.85, 0.58, 0.40}

func sdfObjectKind(obj screeps.RoomObject) (kind float32, padX, padTop, padBot float32, ok bool) {
	m, ok := objectModels[obj.Type]
	if obj.Type == "ruin" && ruinStructureType(obj) == "tower" {
		m = ruinedTowerModel
	}
	return m.kind, m.x, m.top, m.bottom, ok
}

// objectBoxMetrics is the box an object of typ stands in at zoom z: a diamond scale times the
// tile's, raised height pixels, whose top is the drawn model's. Flat objects have none.
func objectBoxMetrics(typ string, z float32) (height, scale float32) {
	if m, ok := objectModels[typ]; ok {
		return m.height*(BaseW/2)*z - m.width*(BaseH/2)*z, m.width
	}
	switch typ {
	case "road", "rampart", "constructionSite":
		return 0, 1.0
	default:
		return 5.5 * z, 0.45
	}
}
