package screeps_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"go-screeps/internal/screeps"
	"go-screeps/internal/screeps/screepstest"
)

func waitHealth(t *testing.T, c *screeps.Client, ok func(screeps.Health) bool) screeps.Health {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if h := c.Health(); ok(h) {
			return h
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("health never settled: %+v", c.Health())
	return screeps.Health{}
}

// A connected client knows the player it signed in as, the server's protocol and its latency.
func TestHealthConnected(t *testing.T) {
	srv := screepstest.Server(t)
	c := screeps.NewClient(srv.URL, "me@example.com", screepstest.Password, nil)
	if h := c.Health(); h.Connected || h.Problem != "" {
		t.Fatalf("before Start: %+v", h)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go c.Start(ctx, "W1N1")
	h := waitHealth(t, c, func(h screeps.Health) bool { return h.Connected })
	if h.Player != screepstest.Player || h.Protocol != 14 || h.Latency <= 0 || h.Problem != "" {
		t.Errorf("health %+v", h)
	}
}

// A failed sign-in is the problem while the client retries.
func TestHealthProblem(t *testing.T) {
	srv := screepstest.Server(t)
	c := screeps.NewClient(srv.URL, "me@example.com", "wrong", nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go c.Start(ctx, "W1N1")
	h := waitHealth(t, c, func(h screeps.Health) bool { return h.Problem != "" })
	if h.Connected || !strings.Contains(h.Problem, "unauthorized") {
		t.Errorf("health %+v", h)
	}
}
