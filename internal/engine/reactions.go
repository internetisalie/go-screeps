package engine

// Labs, as @screeps/common/lib/constants.js (LAB_*, REACTIONS, REACTION_TIME). The tables are
// checked against the reference in testdata/lab_constants.json (reactions_test.go).
const (
	LabHits            = 500
	LabMineralCapacity = 3000
	LabEnergyCapacity  = 2000
	LabBoostEnergy     = 20
	LabBoostMineral    = 30
	LabCooldown        = 10 // unused by the reference too
	LabReactionAmount  = 5
	LabUnboostEnergy   = 0
	LabUnboostMineral  = 15
)

// Reactions maps two reagents, in either order, to their product.
var Reactions = map[string]map[string]string{
	"H":    {"O": "OH", "L": "LH", "K": "KH", "U": "UH", "Z": "ZH", "G": "GH"},
	"O":    {"H": "OH", "L": "LO", "K": "KO", "U": "UO", "Z": "ZO", "G": "GO"},
	"Z":    {"K": "ZK", "H": "ZH", "O": "ZO"},
	"L":    {"U": "UL", "H": "LH", "O": "LO"},
	"K":    {"Z": "ZK", "H": "KH", "O": "KO"},
	"G":    {"H": "GH", "O": "GO"},
	"U":    {"L": "UL", "H": "UH", "O": "UO"},
	"OH":   {"UH": "UH2O", "UO": "UHO2", "ZH": "ZH2O", "ZO": "ZHO2", "KH": "KH2O", "KO": "KHO2", "LH": "LH2O", "LO": "LHO2", "GH": "GH2O", "GO": "GHO2"},
	"X":    {"UH2O": "XUH2O", "UHO2": "XUHO2", "LH2O": "XLH2O", "LHO2": "XLHO2", "KH2O": "XKH2O", "KHO2": "XKHO2", "ZH2O": "XZH2O", "ZHO2": "XZHO2", "GH2O": "XGH2O", "GHO2": "XGHO2"},
	"ZK":   {"UL": "G"},
	"UL":   {"ZK": "G"},
	"LH":   {"OH": "LH2O"},
	"ZH":   {"OH": "ZH2O"},
	"GH":   {"OH": "GH2O"},
	"KH":   {"OH": "KH2O"},
	"UH":   {"OH": "UH2O"},
	"LO":   {"OH": "LHO2"},
	"ZO":   {"OH": "ZHO2"},
	"KO":   {"OH": "KHO2"},
	"UO":   {"OH": "UHO2"},
	"GO":   {"OH": "GHO2"},
	"LH2O": {"X": "XLH2O"},
	"KH2O": {"X": "XKH2O"},
	"ZH2O": {"X": "XZH2O"},
	"UH2O": {"X": "XUH2O"},
	"GH2O": {"X": "XGH2O"},
	"LHO2": {"X": "XLHO2"},
	"UHO2": {"X": "XUHO2"},
	"KHO2": {"X": "XKHO2"},
	"ZHO2": {"X": "XZHO2"},
	"GHO2": {"X": "XGHO2"},
}

// ReactionTime is the cooldown, in ticks, a reaction making a compound leaves on its lab.
var ReactionTime = map[string]int{
	"OH":    20,
	"ZK":    5,
	"UL":    5,
	"G":     5,
	"UH":    10,
	"UH2O":  5,
	"XUH2O": 60,
	"UO":    10,
	"UHO2":  5,
	"XUHO2": 60,
	"KH":    10,
	"KH2O":  5,
	"XKH2O": 60,
	"KO":    10,
	"KHO2":  5,
	"XKHO2": 60,
	"LH":    15,
	"LH2O":  10,
	"XLH2O": 65,
	"LO":    10,
	"LHO2":  5,
	"XLHO2": 60,
	"ZH":    20,
	"ZH2O":  40,
	"XZH2O": 160,
	"ZO":    10,
	"ZHO2":  5,
	"XZHO2": 60,
	"GH":    10,
	"GH2O":  15,
	"XGH2O": 80,
	"GO":    10,
	"GHO2":  30,
	"XGHO2": 150,
}

// ReactionReagents is the two reagents a compound is made from, as REACTIONS has them, or false
// for a resource no reaction makes.
func ReactionReagents(product string) (a, b string, ok bool) {
	for x, row := range Reactions {
		for y, p := range row {
			if p == product {
				return min(x, y), max(x, y), true
			}
		}
	}
	return "", "", false
}
