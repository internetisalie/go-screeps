package lua

import (
	"errors"
	"fmt"
	"log"
	"runtime/debug"

	rt "github.com/internetisalie/golua/runtime"
)

// ErrGoPanic marks a turn that a Go panic in the host API ended: a bug in
// go-screeps, reached through a script's call, not an error of the script's.
var ErrGoPanic = errors.New("internal error")

// recoverGoPanic turns a Go panic inside a CallContext body into an error, so
// a bug in a binding fails one script's call instead of the whole process.
// Deferred inside the body, it runs before CallContext's own recover, which
// must still see golua's ContextTerminationError (a CPU or time kill), so that
// one is passed on. release, if not nil, undoes locks the body may still hold.
func recoverGoPanic(name string, err *error, release func()) {
	r := recover()
	if r == nil {
		return
	}
	if _, ok := r.(rt.ContextTerminationError); ok {
		panic(r)
	}
	if release != nil {
		release()
	}
	log.Printf("%s: Go panic in host API: %v\n%s", name, r, debug.Stack())
	*err = fmt.Errorf("%w: Go panic in host API: %v (stack on stderr)", ErrGoPanic, r)
}

// rlockWorld and runlockWorld take and drop the world's read lock for a
// binding, counting how many it holds so that releaseWorld can drop the ones a
// panic skipped. A bot's calls run on one goroutine at a time, so the count
// needs no lock of its own.
func (vm *BotVM) rlockWorld() {
	vm.world.RLock()
	vm.worldReads++
}

func (vm *BotVM) runlockWorld() {
	vm.worldReads--
	vm.world.RUnlock()
}

func (vm *BotVM) releaseWorld() {
	for ; vm.worldReads > 0; vm.worldReads-- {
		vm.world.RUnlock()
	}
}
