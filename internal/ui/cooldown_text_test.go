package ui

import "testing"

// Every card counts a cooldown down: the ticks left, or Ready, and a dial of the share left.
func TestCooldownsCountDown(t *testing.T) {
	for left, want := range map[int]string{0: "Ready", -3: "Ready", 1: "1 tick", 5: "5 ticks"} {
		if got := cooldownText(left); got != want {
			t.Errorf("cooldownText(%d) = %q, want %q", left, got, want)
		}
	}
	for _, c := range []struct {
		left, full int
		want       float32
	}{{6, 8, 0.75}, {0, 8, 0}, {9, 8, 1}, {3, 0, 0}} {
		if got := cooldownLeft(c.left, c.full); got != c.want {
			t.Errorf("cooldownLeft(%d, %d) = %v, want %v", c.left, c.full, got, c.want)
		}
	}
	p := factoryPipeline{factory: true, product: "wire", cooldown: 5, cycle: 8}
	if got := factorySummary(p); got != "wire · 5 ticks" {
		t.Errorf("summary %q, want wire · 5 ticks", got)
	}
	p.cooldown = 0
	if got := factorySummary(p); got != "wire · ready" {
		t.Errorf("summary %q, want wire · ready", got)
	}
}
