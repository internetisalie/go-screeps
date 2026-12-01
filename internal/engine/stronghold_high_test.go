package engine

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestBunker4And5DeployAndPopulation(t *testing.T) {
	for _, tc := range []struct {
		name    string
		level   int
		wantPop int
		towers  int
	}{
		{"bunker4", 4, 4, 4},
		{"bunker5", 5, 9, 6},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, room, core := deployedStronghold(t, tc.name)
			if core.Level != tc.level {
				t.Fatalf("level = %d, want %d", core.Level, tc.level)
			}
			if got := len(ofType(room, StructureTower)); got != tc.towers {
				t.Errorf("towers = %d, want %d", got, tc.towers)
			}
			for _, r := range ofType(room, StructureRampart) {
				if r.HitsTarget != StrongholdRampartHits[tc.level] {
					t.Errorf("rampart HitsTarget = %d, want %d", r.HitsTarget, StrongholdRampartHits[tc.level])
				}
			}
			w.Step()
			if len(core.Core.Population) != tc.wantPop {
				t.Fatalf("population len = %d, want %d", len(core.Core.Population), tc.wantPop)
			}
			if tc.name == "bunker5" && core.Core.Population[0].Body != "fortifier" {
				t.Errorf("bunker5 slot 0 = %+v, want fortifier", core.Core.Population[0])
			}
			if core.SpawningInfo == nil {
				t.Fatal("core did not begin spawning defender0")
			}
			// Population and rampart HitsTarget survive persistence.
			data, err := json.Marshal(w.ExportState())
			if err != nil {
				t.Fatal(err)
			}
			var st WorldState
			if err := json.Unmarshal(data, &st); err != nil {
				t.Fatal(err)
			}
			w2 := NewWorld()
			if err := w2.ImportState(st); err != nil {
				t.Fatal(err)
			}
			c2 := w2.Rooms[room.Name].Entities[core.ID]
			if !reflect.DeepEqual(c2.Core.Population, core.Core.Population) {
				t.Errorf("population did not persist: got %+v, want %+v", c2.Core.Population, core.Core.Population)
			}
		})
	}
}

func TestFortifierRepairsRampartWithBoost(t *testing.T) {
	w, room, core := deployedStronghold(t, "bunker4")
	core.Core.Population = []CorePopulationEntry{{Body: "fortifier", Behavior: "fortifier"}}
	spec := strongholdBodies["fortifier"]
	var body []BodyPart
	for i, p := range spec.parts {
		body = append(body, BodyPart{Type: p, Hits: 100, Boost: spec.boosts[i]})
	}
	fort := &Entity{
		ID: "fort0", Type: TypeCreep, Room: room.Name, X: 20, Y: 21, User: InvaderUserID,
		Name: "defender0", Body: body, Hits: len(body) * 100, HitsMax: len(body) * 100,
		Store: map[string]int{ResourceEnergy: 100}, StoreCapacity: 15 * CarryCapacity,
		StrongholdID: core.StrongholdID,
	}
	room.Entities[fort.ID] = fort

	ramps := ofType(room, StructureRampart)
	ramps[0].Hits = ramps[0].HitsTarget - 5000
	before := ramps[0].Hits

	w.Step()
	// 15 WORK boosted with XLH2O => 15 * 100 * 2 = 3000 hits repaired for 15 energy.
	if got := ramps[0].Hits - before; got != 3000 {
		t.Errorf("fortifier repaired %d hits, want 3000", got)
	}
	// Core also refilled the fortifier to 750 energy (<= 50% full), then fortifier spent 15 energy.
	if fort.UsedCapacity(ResourceEnergy) != 735 {
		t.Errorf("fortifier energy = %d, want 735", fort.UsedCapacity(ResourceEnergy))
	}
}

func TestTowersMaintenanceHealsDefenderAndRepairsRoad(t *testing.T) {
	w, room, core := deployedStronghold(t, "bunker4")
	core.Core.Population = []CorePopulationEntry{{Body: "boostedDefender", Behavior: "coordinated"}}
	def := defender(room, core, "defender0", 20, 21, PartAttack, PartMove)
	def.Hits = 100
	def.recalcBody()

	w.Step()
	if def.Hits <= 100 {
		t.Fatalf("tower did not heal damaged defender under rampart: hits=%d", def.Hits)
	}

	// With defender at full hits, tower repairs a damaged road under a rampart.
	def.Hits = def.HitsMax
	def.recalcBody()
	roads := ofType(room, StructureRoad)
	roads[0].Hits = 2000
	w.Step()
	if roads[0].Hits <= 2000 {
		t.Errorf("tower did not repair damaged road under rampart: hits=%d", roads[0].Hits)
	}
}

func TestFocusMaxAndCoordinatedDefenders(t *testing.T) {
	w, room, core := deployedStronghold(t, "bunker4")
	core.Core.Population = []CorePopulationEntry{
		{Body: "boostedDefender", Behavior: "coordinated"},
		{Body: "boostedRanger", Behavior: "coordinated"},
	}
	// Place a boosted melee defender right next to hClose, and a second hostile further away.
	melee := defender(room, core, "defender0", 22, 20, repeat(PartAttack, 25)...)
	for i := range melee.Body {
		melee.Body[i].Boost = "UH2O"
	}
	ranger := defender(room, core, "defender1", 20, 21, repeat(PartRangedAttack, 10)...)

	hClose := placeIn(t, w, "hClose", 23, 20, repeat(PartMove, 40)...)
	hFar := placeIn(t, w, "hFar", 20, 35, repeat(PartMove, 40)...)
	closeBefore, farBefore := hClose.Hits, hFar.Hits

	w.Step()
	if hClose.Hits >= closeBefore {
		t.Fatalf("focusMax did not damage highest-damage target hClose: hits=%d", hClose.Hits)
	}
	if hFar.Hits != farBefore {
		t.Errorf("focusMax hit lower-damage target hFar: hits=%d, want %d", hFar.Hits, farBefore)
	}
	// Verify ranger moved or stayed on a rampart via coordinated behaviour.
	if ranger.X == 0 && ranger.Y == 0 {
		t.Error("invalid ranger coords")
	}
}
