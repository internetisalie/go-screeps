package engine

import "testing"

// The ledger counts energy harvested from sources and energy spent on spawning, building,
// repairing, upgrading and towers, each against the player who did it.
func TestEnergyLedger(t *testing.T) {
	w := NewWorld()
	w.GenerateRoom("W1N1", 1)
	room := w.Rooms["W1N1"]
	user := "u1"
	w.Users[user] = "Alpha"
	var src, ctrl *Entity
	for _, e := range room.Entities {
		switch e.Type {
		case TypeSource:
			if src == nil {
				src = e
			}
		case StructureController:
			ctrl = e
		}
	}
	ctrl.User, ctrl.Level = user, 2
	harvester := &Entity{
		ID: "h1", Type: TypeCreep, User: user, Room: "W1N1", X: src.X, Y: src.Y, Hits: 100, HitsMax: 100,
		Body: []BodyPart{{Type: PartWork, Hits: 100}, {Type: PartCarry, Hits: 100}},
	}
	room.Entities[harvester.ID] = harvester
	harvest(w, room, harvester, src)
	if got := w.EnergyLedger(user); got.Harvested != 2 || got.Spent != 0 {
		t.Fatalf("after one harvest: %+v", got)
	}
	upgrader := &Entity{
		ID: "u1c", Type: TypeCreep, User: user, Room: "W1N1", X: ctrl.X, Y: ctrl.Y + 1, Hits: 100, HitsMax: 100,
		Body: []BodyPart{{Type: PartWork, Hits: 100}, {Type: PartCarry, Hits: 100}},
	}
	upgrader.Store = map[string]int{ResourceEnergy: 50}
	room.Entities[upgrader.ID] = upgrader
	UpgradeControllerRequest{ActorID: upgrader.ID, TargetID: ctrl.ID}.apply(creepContext{w: w, room: room, actor: upgrader})
	if got := w.EnergyLedger(user); got.Spent != 1 {
		t.Fatalf("after one upgrade: %+v", got)
	}
	if other := w.EnergyLedger("nobody"); other != (EnergyLedger{}) {
		t.Fatalf("a player with no activity: %+v", other)
	}
}
