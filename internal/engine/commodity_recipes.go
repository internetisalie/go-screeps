package engine

// Commodity is one of COMMODITIES: what a factory makes, how many at a time, the cooldown it
// leaves, the factory level it needs (0 for none) and what it takes.
type Commodity struct {
	Amount, Cooldown, Level int
	Components              map[string]int
}

// Commodities is common/constants.js COMMODITIES, keyed by product (testdata/commodities.json
// holds the reference dump TestCommoditiesMatchReference compares it with).
var Commodities = map[string]Commodity{
	"utrium_bar":    {Amount: 100, Cooldown: 20, Components: map[string]int{"U": 500, "energy": 200}},
	"U":             {Amount: 500, Cooldown: 20, Components: map[string]int{"utrium_bar": 100, "energy": 200}},
	"lemergium_bar": {Amount: 100, Cooldown: 20, Components: map[string]int{"L": 500, "energy": 200}},
	"L":             {Amount: 500, Cooldown: 20, Components: map[string]int{"lemergium_bar": 100, "energy": 200}},
	"zynthium_bar":  {Amount: 100, Cooldown: 20, Components: map[string]int{"Z": 500, "energy": 200}},
	"Z":             {Amount: 500, Cooldown: 20, Components: map[string]int{"zynthium_bar": 100, "energy": 200}},
	"keanium_bar":   {Amount: 100, Cooldown: 20, Components: map[string]int{"K": 500, "energy": 200}},
	"K":             {Amount: 500, Cooldown: 20, Components: map[string]int{"keanium_bar": 100, "energy": 200}},
	"ghodium_melt":  {Amount: 100, Cooldown: 20, Components: map[string]int{"G": 500, "energy": 200}},
	"G":             {Amount: 500, Cooldown: 20, Components: map[string]int{"ghodium_melt": 100, "energy": 200}},
	"oxidant":       {Amount: 100, Cooldown: 20, Components: map[string]int{"O": 500, "energy": 200}},
	"O":             {Amount: 500, Cooldown: 20, Components: map[string]int{"oxidant": 100, "energy": 200}},
	"reductant":     {Amount: 100, Cooldown: 20, Components: map[string]int{"H": 500, "energy": 200}},
	"H":             {Amount: 500, Cooldown: 20, Components: map[string]int{"reductant": 100, "energy": 200}},
	"purifier":      {Amount: 100, Cooldown: 20, Components: map[string]int{"X": 500, "energy": 200}},
	"X":             {Amount: 500, Cooldown: 20, Components: map[string]int{"purifier": 100, "energy": 200}},
	"battery":       {Amount: 50, Cooldown: 10, Components: map[string]int{"energy": 600}},
	"energy":        {Amount: 500, Cooldown: 10, Components: map[string]int{"battery": 50}},
	"composite":     {Amount: 20, Cooldown: 50, Level: 1, Components: map[string]int{"utrium_bar": 20, "zynthium_bar": 20, "energy": 20}},
	"crystal":       {Amount: 6, Cooldown: 21, Level: 2, Components: map[string]int{"lemergium_bar": 6, "keanium_bar": 6, "purifier": 6, "energy": 45}},
	"liquid":        {Amount: 12, Cooldown: 60, Level: 3, Components: map[string]int{"oxidant": 12, "reductant": 12, "ghodium_melt": 12, "energy": 90}},
	"wire":          {Amount: 20, Cooldown: 8, Components: map[string]int{"utrium_bar": 20, "silicon": 100, "energy": 40}},
	"switch":        {Amount: 5, Cooldown: 70, Level: 1, Components: map[string]int{"wire": 40, "oxidant": 95, "utrium_bar": 35, "energy": 20}},
	"transistor":    {Amount: 1, Cooldown: 59, Level: 2, Components: map[string]int{"switch": 4, "wire": 15, "reductant": 85, "energy": 8}},
	"microchip":     {Amount: 1, Cooldown: 250, Level: 3, Components: map[string]int{"transistor": 2, "composite": 50, "wire": 117, "purifier": 25, "energy": 16}},
	"circuit":       {Amount: 1, Cooldown: 800, Level: 4, Components: map[string]int{"microchip": 1, "transistor": 5, "switch": 4, "oxidant": 115, "energy": 32}},
	"device":        {Amount: 1, Cooldown: 600, Level: 5, Components: map[string]int{"circuit": 1, "microchip": 3, "crystal": 110, "ghodium_melt": 150, "energy": 64}},
	"cell":          {Amount: 20, Cooldown: 8, Components: map[string]int{"lemergium_bar": 20, "biomass": 100, "energy": 40}},
	"phlegm":        {Amount: 2, Cooldown: 35, Level: 1, Components: map[string]int{"cell": 20, "oxidant": 36, "lemergium_bar": 16, "energy": 8}},
	"tissue":        {Amount: 2, Cooldown: 164, Level: 2, Components: map[string]int{"phlegm": 10, "cell": 10, "reductant": 110, "energy": 16}},
	"muscle":        {Amount: 1, Cooldown: 250, Level: 3, Components: map[string]int{"tissue": 3, "phlegm": 3, "zynthium_bar": 50, "reductant": 50, "energy": 16}},
	"organoid":      {Amount: 1, Cooldown: 800, Level: 4, Components: map[string]int{"muscle": 1, "tissue": 5, "purifier": 208, "oxidant": 256, "energy": 32}},
	"organism":      {Amount: 1, Cooldown: 600, Level: 5, Components: map[string]int{"organoid": 1, "liquid": 150, "tissue": 6, "cell": 310, "energy": 64}},
	"alloy":         {Amount: 20, Cooldown: 8, Components: map[string]int{"zynthium_bar": 20, "metal": 100, "energy": 40}},
	"tube":          {Amount: 2, Cooldown: 45, Level: 1, Components: map[string]int{"alloy": 40, "zynthium_bar": 16, "energy": 8}},
	"fixtures":      {Amount: 1, Cooldown: 115, Level: 2, Components: map[string]int{"composite": 20, "alloy": 41, "oxidant": 161, "energy": 8}},
	"frame":         {Amount: 1, Cooldown: 125, Level: 3, Components: map[string]int{"fixtures": 2, "tube": 4, "reductant": 330, "zynthium_bar": 31, "energy": 16}},
	"hydraulics":    {Amount: 1, Cooldown: 800, Level: 4, Components: map[string]int{"liquid": 150, "fixtures": 3, "tube": 15, "purifier": 208, "energy": 32}},
	"machine":       {Amount: 1, Cooldown: 600, Level: 5, Components: map[string]int{"hydraulics": 1, "frame": 2, "fixtures": 3, "tube": 12, "energy": 64}},
	"condensate":    {Amount: 20, Cooldown: 8, Components: map[string]int{"keanium_bar": 20, "mist": 100, "energy": 40}},
	"concentrate":   {Amount: 3, Cooldown: 41, Level: 1, Components: map[string]int{"condensate": 30, "keanium_bar": 15, "reductant": 54, "energy": 12}},
	"extract":       {Amount: 2, Cooldown: 128, Level: 2, Components: map[string]int{"concentrate": 10, "condensate": 30, "oxidant": 60, "energy": 16}},
	"spirit":        {Amount: 1, Cooldown: 200, Level: 3, Components: map[string]int{"extract": 2, "concentrate": 6, "reductant": 90, "purifier": 20, "energy": 16}},
	"emanation":     {Amount: 1, Cooldown: 800, Level: 4, Components: map[string]int{"spirit": 2, "extract": 2, "concentrate": 3, "keanium_bar": 112, "energy": 32}},
	"essence":       {Amount: 1, Cooldown: 600, Level: 5, Components: map[string]int{"emanation": 1, "spirit": 3, "crystal": 110, "ghodium_melt": 150, "energy": 64}},
}
