package screeps_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"go-screeps/internal/screeps"
	"go-screeps/internal/screeps/screepstest"
)

// notified is a client's onUpdate and the channel it signals.
func notified() (onUpdate func(), updated <-chan struct{}) {
	ch := make(chan struct{}, 1)
	return func() {
		select {
		case ch <- struct{}{}:
		default:
		}
	}, ch
}

// waitHealth is c's health once ok holds, checked at each update the client reports.
func waitHealth(t *testing.T, c *screeps.Client, updated <-chan struct{}, ok func(screeps.Health) bool) screeps.Health {
	t.Helper()
	hung := time.After(10 * time.Second)
	for {
		if h := c.Health(); ok(h) {
			return h
		}
		select {
		case <-updated:
		case <-hung:
			t.Fatalf("health never settled: %+v", c.Health())
		}
	}
}

// A connected client knows the player it signed in as, the server's protocol and its latency.
func TestHealthConnected(t *testing.T) {
	srv := screepstest.Server(t)
	onUpdate, updated := notified()
	c := screeps.NewClient(srv.URL, "me@example.com", screepstest.Password, onUpdate)
	if h := c.Health(); h.Connected || h.Problem != "" {
		t.Fatalf("before Start: %+v", h)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go c.Start(ctx, "W1N1")
	h := waitHealth(t, c, updated, func(h screeps.Health) bool { return h.Connected })
	if h.Player != screepstest.Player || h.Protocol != 14 || h.Latency <= 0 || h.Problem != "" {
		t.Errorf("health %+v", h)
	}
}

// A failed sign-in is the problem while the client retries.
func TestHealthProblem(t *testing.T) {
	srv := screepstest.Server(t)
	onUpdate, updated := notified()
	c := screeps.NewClient(srv.URL, "me@example.com", "wrong", onUpdate)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go c.Start(ctx, "W1N1")
	h := waitHealth(t, c, updated, func(h screeps.Health) bool { return h.Problem != "" })
	if h.Connected || !strings.Contains(h.Problem, "unauthorized") {
		t.Errorf("health %+v", h)
	}
}
