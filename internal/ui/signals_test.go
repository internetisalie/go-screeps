//go:build unix

package ui

import (
	"syscall"
	"testing"
	"time"
)

// SIGINT quits through the given quit, the path that saves, instead of
// killing the process.
func TestQuitOnSignal(t *testing.T) {
	quit := make(chan struct{})
	stop := quitOnSignal(func() { close(quit) })
	defer stop()
	if err := syscall.Kill(syscall.Getpid(), syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	select {
	case <-quit:
	case <-time.After(5 * time.Second):
		t.Fatal("SIGINT did not call quit")
	}
}
