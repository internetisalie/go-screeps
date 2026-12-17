package engine

import (
	"encoding/json"
	"maps"
	"math"
	"os"
	"testing"
)

// labConstants is testdata/lab_constants.json: the reference's resource names that take part in
// reactions, REACTIONS, REACTION_TIME and LAB_*, dumped from @screeps/common/lib/constants.js.
type labConstants struct {
	Resources    map[string]string            `json:"resources"`
	Reactions    map[string]map[string]string `json:"reactions"`
	ReactionTime map[string]int               `json:"reactionTime"`
	Lab          map[string]int               `json:"lab"`
}

// The lab tables and the compounds' names match the reference's constants.
func TestLabTablesMatchReference(t *testing.T) {
	raw, err := os.ReadFile("testdata/lab_constants.json")
	if err != nil {
		t.Fatal(err)
	}
	var ref labConstants
	if err := json.Unmarshal(raw, &ref); err != nil {
		t.Fatal(err)
	}
	if !maps.EqualFunc(Reactions, ref.Reactions, maps.Equal) {
		t.Error("REACTIONS differs from the reference")
	}
	if !maps.Equal(ReactionTime, ref.ReactionTime) {
		t.Error("REACTION_TIME differs from the reference")
	}
	lab := map[string]int{
		"HITS": LabHits, "MINERAL_CAPACITY": LabMineralCapacity, "ENERGY_CAPACITY": LabEnergyCapacity,
		"BOOST_ENERGY": LabBoostEnergy, "BOOST_MINERAL": LabBoostMineral, "COOLDOWN": LabCooldown,
		"REACTION_AMOUNT": LabReactionAmount, "UNBOOST_ENERGY": LabUnboostEnergy, "UNBOOST_MINERAL": LabUnboostMineral,
	}
	if !maps.Equal(lab, ref.Lab) {
		t.Errorf("LAB_*: %v, want %v", lab, ref.Lab)
	}
	for name, res := range ref.Resources {
		if ResourceConstants[name] != res || !IsResource(res) {
			t.Errorf("RESOURCE_%s is %q, want %q", name, ResourceConstants[name], res)
		}
	}
	for product := range ReactionTime {
		if a, b, ok := ReactionReagents(product); !ok || Reactions[a][b] != product || Reactions[b][a] != product {
			t.Errorf("%s: reagents %s, %s (%v)", product, a, b, ok)
		}
	}
	for res := range Boosts[PartCarry] {
		if _, ok := ReactionTime[res]; !ok {
			t.Errorf("boost %s is made by no reaction", res)
		}
	}
}

// NPCs buy every compound, at its reagents' price times compoundMarkup, and sell none.
func TestNPCsBuyCompounds(t *testing.T) {
	w, _, _ := marketWorld(t)
	w.Step()
	want := map[string]float64{"OH": 2.4, "ZK": 3.6, "G": 8.64, "GH": 11.568, "XGH2O": ((11.568+2.4)*1.2 + 3) * 1.2}
	for res, p := range want {
		if got := npcBasePrice[res]; math.Abs(got-p) > 1e-9 {
			t.Errorf("%s base price %v, want %v", res, got, p)
		}
	}
	for product := range ReactionTime {
		npcOrder(t, w, OrderBuy, product)
		for _, o := range npcOrders(w) {
			if o.ResourceType == product && o.Type == OrderSell {
				t.Errorf("NPCs sell %s", product)
			}
		}
	}
}

// NPCs buy the bars and the commodities at their components' worth (energy counting for nothing)
// times compoundMarkup, or levelMarkup for a levelled one, components first; the battery keeps its
// price.
func TestNPCCommodityPrices(t *testing.T) {
	bar := 500 * 1.5 / 100 * 1.2
	want := map[string]float64{
		ResourceUtriumBar: bar, ResourceOxidant: 500 * 1.0 / 100 * 1.2, ResourcePurifier: 500 * 3.0 / 100 * 1.2,
		ResourceGhodiumMelt: 500 * 8.64 / 100 * 1.2, ResourceWire: (20*bar + 100*5) / 20 * 1.2,
		ResourceCondensate: (20*bar + 100*5) / 20 * 1.2, ResourceBattery: 8, ResourceUtrium: 1.5,
		ResourceComposite: (20*bar + 20*bar) / 20 * 1.5,
		ResourceSwitch:    (40*(20*bar+100*5)/20*1.2 + 95*500*1.0/100*1.2 + 35*bar) / 5 * 1.5,
	}
	for res, p := range want {
		if got := npcBasePrice[res]; math.Abs(got-p) > 1e-9 {
			t.Errorf("%s base price %v, want %v", res, got, p)
		}
	}
	for product := range Commodities {
		if product != ResourceEnergy && npcBasePrice[product] <= 0 {
			t.Errorf("%s unpriced", product)
		}
	}
	if p, ok := npcBasePrice[ResourceEnergy]; ok {
		t.Errorf("energy priced at %v", p)
	}
}
