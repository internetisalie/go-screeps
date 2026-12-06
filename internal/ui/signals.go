package ui

import (
	"log"
	"os"
	"os/signal"
	"syscall"
)

// quitOnSignal makes Ctrl-C and SIGTERM leave the way closing the window does:
// quit (gowaku.Quit) closes the windows, whose Dispose saves the simulation.
// After the first signal the default handling is back, so a second Ctrl-C
// ends a quit that hangs. The returned stop ends the watch.
func quitOnSignal(quit func()) (stop func()) {
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)
	done := make(chan struct{})
	go func() {
		select {
		case sig := <-sigs:
			signal.Stop(sigs)
			log.Printf("%v: saving and quitting (again to quit at once)", sig)
			quit()
		case <-done:
		}
	}()
	return func() {
		signal.Stop(sigs)
		close(done)
	}
}
