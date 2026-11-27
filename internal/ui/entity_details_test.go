package ui

import (
	"testing"

	"go-screeps/internal/screeps"
)

func TestDetailsKeepEmptyCreepComponents(t *testing.T) {
	obj := screeps.RoomObject{Type: "creep", Raw: map[string]any{"body": []any{map[string]any{"type": "carry"}}, "ageTime": float64(110)}}
	d := describeEntity(obj, 100)
	if d.creep == nil || d.creep.fatigue != 0 || d.creep.ttl != 10 || d.store == nil || d.store.capacity != 50 || d.store.contents != "Empty" {
		t.Fatalf("empty carrier: %+v", d)
	}
	d = describeEntity(screeps.RoomObject{Type: "road"}, 100)
	if d.creep != nil || d.store != nil {
		t.Fatalf("road gained creep or store component: %+v", d)
	}
}
