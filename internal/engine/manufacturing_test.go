package engine

import (
	"maps"
	"testing"
)

func producer(t *testing.T, w *World, user, key string) ProducerStatus {
	t.Helper()
	for _, p := range w.Producers(user, true) {
		if p.Key == key {
			return p
		}
	}
	t.Fatalf("no producer %s among %+v", key, w.Producers(user, false))
	return ProducerStatus{}
}

// A factory is working while it cools down from a run; idle, it says why its last product
// cannot run again, or that its bot did not run it.
func TestFactoryProducerStates(t *testing.T) {
	w, room, owner, f := factoryRoom(t, map[string]int{ResourceUtrium: 1000, ResourceEnergy: 400})
	if p := producer(t, w, owner, f.ID); p.State != ProducerNotRun || p.Making != "" || p.Kind != ProducerFactory {
		t.Errorf("before a run: %+v, want a factory not run", p)
	}
	if code := w.QueueProduce(owner, ProduceRequest{FactoryID: f.ID, ResourceType: ResourceUtriumBar}); code != OK {
		t.Fatal(code)
	}
	w.Step()
	p := producer(t, w, owner, f.ID)
	if p.State != ProducerWorking || p.Making != ResourceUtriumBar || p.Room != room.Name ||
		!maps.Equal(p.Made, map[string]int{ResourceUtriumBar: 100}) || !maps.Equal(p.Used, map[string]int{ResourceUtrium: 500, ResourceEnergy: 200}) {
		t.Errorf("after a run: %+v, want working on 100 utrium_bar from 500 U and 200 energy", p)
	}
	f.CooldownTime = w.GameTime - 1
	cases := []struct {
		name  string
		set   func()
		state ProducerState
	}{
		{"cooled with its inputs", func() {}, ProducerNotRun},
		{"short of utrium", func() { f.Store[ResourceUtrium] = 10 }, ProducerNoInput},
		{"short of energy alone", func() { f.Store[ResourceEnergy] = 10 }, ProducerNoEnergy},
		{"full", func() { f.Store[ResourceOxygen] = f.StoreCapacity - 50 }, ProducerOutputFull},
		{"beyond its controller", func() { room.FindController().Level = 6 }, ProducerInactive},
	}
	for _, c := range cases {
		f.Store[ResourceUtrium], f.Store[ResourceEnergy] = 500, 200
		delete(f.Store, ResourceOxygen)
		room.FindController().Level = 7
		c.set()
		if got := producer(t, w, owner, f.ID).State; got != c.state {
			t.Errorf("%s: %s, want %s", c.name, got, c.state)
		}
	}
}

// A room's labs are one producer: working while a lab that reacts cools down; idle, not run when
// one could react, no input when its reagents are gone, output full when it has no room.
func TestLabsProducerStates(t *testing.T) {
	w, room, owner, labs := labRoom(t, nil, map[string]int{"H": 10}, map[string]int{"O": 12})
	key := "labs:" + room.Name
	if p := producer(t, w, owner, key); p.State != ProducerNotRun || p.Labs != 3 || p.Kind != ProducerLabs {
		t.Errorf("before a reaction: %+v, want 3 labs not run", p)
	}
	if code := w.QueueLabAction(owner, reaction(LabRunReaction, labs, 1, 2)); code != OK {
		t.Fatal(code)
	}
	w.Step()
	p := producer(t, w, owner, key)
	if p.State != ProducerWorking || p.Making != "OH" || !maps.Equal(p.Made, map[string]int{"OH": 5}) || !maps.Equal(p.Used, map[string]int{"H": 5, "O": 5}) {
		t.Errorf("after a reaction: %+v, want working on 5 OH from 5 H and 5 O", p)
	}
	labs[0].CooldownTime = w.GameTime - 1
	if got := producer(t, w, owner, key).State; got != ProducerNotRun {
		t.Errorf("cooled with reagents left: %s, want not run", got)
	}
	labs[1].SubStore("H", 5)
	if got := producer(t, w, owner, key).State; got != ProducerNoInput {
		t.Errorf("out of hydrogen: %s, want no input", got)
	}
	labs[1].AddStore("H", 5)
	labs[0].AddStore("OH", LabMineralCapacity-labMineralAmount(labs[0])-1)
	if got := producer(t, w, owner, key).State; got != ProducerOutputFull {
		t.Errorf("full: %s, want output full", got)
	}
}

// A deposit is a player's producer once its creeps have harvested it, working while one of its
// harvesters is beside it.
func TestDepositProducer(t *testing.T) {
	w, d, c, user := depositRoom(t, 1000, 5)
	if len(w.Producers(user, false)) != 0 {
		t.Fatal("an unharvested deposit is a producer")
	}
	mustQueue(t, w.QueueCreepAction(user, HarvestRequest{ActorID: c.ID, TargetID: d.ID}), "harvest")
	w.Step()
	p := producer(t, w, user, d.ID)
	if p.State != ProducerWorking || p.Kind != ProducerDeposit || p.Making != d.DepositType || !maps.Equal(p.Made, map[string]int{d.DepositType: 5}) || p.Crew != 1 {
		t.Errorf("harvested: %+v, want working, 5 %s, a crew of 1", p, d.DepositType)
	}
	c.X = d.X + 2
	if got := producer(t, w, user, d.ID); got.State != ProducerUnworked || got.Crew != 0 {
		t.Errorf("harvester gone: %s, crew %d; want no harvester", got.State, got.Crew)
	}
}
