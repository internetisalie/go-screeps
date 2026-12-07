package iso

import (
	"testing"
	"time"

	"go-screeps/internal/screeps"
)

// hpSnap is tick t of W1N1: an extension, a rampart, a wall and a road with
// the hits given, and a creep whose actionLog is al.
func hpSnap(t int64, ext, rampart, wall, road int, al map[string]any) *screeps.RoomSnapshot {
	return &screeps.RoomSnapshot{Room: "W1N1", GameTime: t, Objects: []screeps.RoomObject{
		{ID: "ext", Type: "extension", X: 10, Y: 10, Hits: ext, HitsMax: 1000},
		{ID: "ram", Type: "rampart", X: 20, Y: 20, Hits: rampart, HitsMax: 3_000_000},
		{ID: "wall", Type: "constructedWall", X: 30, Y: 30, Hits: wall, HitsMax: 300_000_000},
		{ID: "road", Type: "road", X: 22, Y: 21, Hits: road, HitsMax: 5000},
		{ID: "c", Type: "creep", X: 19, Y: 20, Hits: 100, HitsMax: 100, Raw: map[string]any{"actionLog": al}},
	}}
}

func target(x, y int) map[string]any { return map[string]any{"x": float64(x), "y": float64(y)} }

// A rise in hits is a repair; a fall where something attacked is a hit, with
// its damage; a fall nothing caused is decay and shows nothing.
func TestHPWatch(t *testing.T) {
	var w hpWatch
	now := time.Unix(1000, 0)
	w.observe(hpSnap(1, 500, 4_000_000, 1_000_000, 5000, nil), now)
	if len(w.marks) != 0 {
		t.Fatalf("the first tick marked %v", w.marks)
	}
	w.observe(hpSnap(2, 600, 3_999_910, 999_700, 4900, map[string]any{"attack": target(20, 20)}), now)
	if m, ok := w.marks["ext"]; !ok || m.hit {
		t.Errorf("repaired extension: %+v, %v", m, ok)
	}
	if m, ok := w.marks["ram"]; !ok || !m.hit {
		t.Errorf("attacked rampart: %+v, %v", m, ok)
	}
	if _, ok := w.marks["wall"]; ok {
		t.Error("the decaying wall shows")
	}
	if _, ok := w.marks["road"]; ok {
		t.Error("the decaying road shows")
	}
	if len(w.numbers) != 1 || w.numbers[0].amount != 90 || w.numbers[0].x != 20 {
		t.Errorf("numbers %+v", w.numbers)
	}

	if !w.live(now.Add(HPLinger)) || w.live(now.Add(HPLinger+hpFade)) {
		t.Error("linger")
	}
	w.observe(&screeps.RoomSnapshot{Room: "W2N1", GameTime: 4}, now)
	if len(w.marks) != 0 || len(w.numbers) != 0 {
		t.Error("a new room kept the old marks")
	}
}

// The same tick seen again changes nothing; a mass attack reaches 3 tiles.
func TestHPWatchMassAttack(t *testing.T) {
	var w hpWatch
	now := time.Unix(1000, 0)
	w.observe(hpSnap(1, 500, 4_000_000, 1_000_000, 5000, nil), now)
	w.observe(hpSnap(1, 600, 3_000_000, 1_000_000, 4000, map[string]any{"attack": target(20, 20)}), now)
	if len(w.marks) != 0 {
		t.Fatalf("the same tick marked %v", w.marks)
	}
	w.observe(hpSnap(2, 500, 4_000_000, 1_000_000, 4800, map[string]any{"rangedMassAttack": target(19, 20)}), now)
	if m := w.marks["road"]; !m.hit || len(w.numbers) != 1 || w.numbers[0].amount != 200 {
		t.Errorf("mass attack: road %+v, numbers %+v", m, w.numbers)
	}
}

// At most maxHitNumbers damage numbers show at once, the newest kept.
func TestHitNumbersCapped(t *testing.T) {
	var w hpWatch
	now := time.Unix(1000, 0)
	for i := range 3 * maxHitNumbers {
		w.addNumber(hitNumber{amount: i, born: now})
	}
	if len(w.numbers) != maxHitNumbers || w.numbers[maxHitNumbers-1].amount != 3*maxHitNumbers-1 {
		t.Errorf("%d numbers, last %+v", len(w.numbers), w.numbers[len(w.numbers)-1])
	}
	w.addNumber(hitNumber{amount: -1, born: now.Add(hitLife)})
	if len(w.numbers) != 1 {
		t.Errorf("expired numbers kept: %d", len(w.numbers))
	}
}

func TestHitsFigure(t *testing.T) {
	for hits, want := range map[int]string{950: "950", 9999: "9999", 38_400: "38K", 4_200_000: "4.2M"} {
		if got := hitsFigure(hits); got != want {
			t.Errorf("%d: %q, want %q", hits, got, want)
		}
	}
}
