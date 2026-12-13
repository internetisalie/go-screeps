package engine

import (
	"encoding/json"
	"maps"
	"os"
	"testing"
)

// COMMODITIES and FACTORY_* match the reference's constants (testdata/commodities.json, dumped
// from @screeps/common/lib/constants.js), and every product and component is a resource.
func TestCommoditiesMatchReference(t *testing.T) {
	raw, err := os.ReadFile("testdata/commodities.json")
	if err != nil {
		t.Fatal(err)
	}
	var ref struct {
		Commodities map[string]struct {
			Amount, Cooldown, Level int
			Components              map[string]int
		} `json:"commodities"`
		Factory map[string]int `json:"factory"`
	}
	if err := json.Unmarshal(raw, &ref); err != nil {
		t.Fatal(err)
	}
	if len(ref.Commodities) != len(Commodities) {
		t.Errorf("%d commodities, want %d", len(Commodities), len(ref.Commodities))
	}
	for product, r := range ref.Commodities {
		c, ok := Commodities[product]
		if !ok || c.Amount != max(r.Amount, 1) || c.Cooldown != r.Cooldown || c.Level != r.Level || !maps.Equal(c.Components, r.Components) {
			t.Errorf("%s: %+v, want %+v", product, c, r)
		}
		if !IsResource(product) {
			t.Errorf("%s is no resource", product)
		}
		for res := range r.Components {
			if !IsResource(res) {
				t.Errorf("%s's component %s is no resource", product, res)
			}
		}
	}
	if f := map[string]int{"CAPACITY": FactoryCapacity, "HITS": FactoryHits}; !maps.Equal(f, ref.Factory) {
		t.Errorf("FACTORY_*: %v, want %v", f, ref.Factory)
	}
}
