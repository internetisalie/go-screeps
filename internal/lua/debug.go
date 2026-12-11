package lua

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/internetisalie/golua/debugger"
	"github.com/internetisalie/golua/debugger/mobdebug"
	rt "github.com/internetisalie/golua/runtime"
)

// DefaultDebugAddr is where an IDE's MobDebug listener usually is.
const DefaultDebugAddr = mobdebug.DefaultAddr

// debugRedial is how often a debugger session dials an IDE that is not listening.
const debugRedial = time.Second

// ErrDebugPaused reports an action that has to wait for the tick, refused
// because a bot is stopped in the debugger and the tick cannot finish until it
// is continued.
var ErrDebugPaused = errors.New("a bot is stopped in the debugger: continue it from the IDE, or disconnect")

// DebugStop is where a bot stopped in the debugger.
type DebugStop struct {
	Bot  string
	File string
	Line int32
}

// DebugStatus is the debugger session's state.
type DebugStatus struct {
	Active    bool     // a session is set up, connected or not
	Addr      string   // the IDE address it dials
	Bots      []string // the bots it debugs
	Connected bool     // the IDE is connected
	Stop      *DebugStop
}

// Debugs reports whether the session debugs bot.
func (s DebugStatus) Debugs(bot string) bool { return slices.Contains(s.Bots, bot) }

// debugSession connects the bots it debugs to an IDE over MobDebug. The bots
// run as targets of one Hub in all-stop mode: when one stops, the others stop
// at their next line, and the IDE shows each as a thread.
type debugSession struct {
	addr   string
	vms    []*BotVM
	hub    *debugger.Hub
	srv    *mobdebug.Server
	ids    []debugger.TargetID
	cancel context.CancelFunc
	ended  chan struct{} // a signal each time the IDE disconnects
	done   chan struct{} // closed when dial stops
}

// ConnectDebugger debugs bots, or every bot when bots is empty, from the IDE
// listening at addr (DefaultDebugAddr when empty), replacing any session. The
// bots reload with debug info, keeping Memory. It dials until the IDE listens,
// and again whenever the IDE disconnects, until DisconnectDebugger.
func (r *LocalRunner) ConnectDebugger(addr string, bots []string) error {
	addr = cmp.Or(strings.TrimSpace(addr), DefaultDebugAddr)
	if _, _, err := net.SplitHostPort(addr); err != nil {
		return fmt.Errorf("IDE address %q: %w", addr, err)
	}
	r.DisconnectDebugger()
	if err := r.lockStep(); err != nil {
		return err
	}
	defer r.stepMu.Unlock()

	var vms []*BotVM
	if len(bots) == 0 {
		vms = slices.Clone(r.bots)
	}
	for _, name := range bots {
		vm := r.botLocked(name)
		if vm == nil {
			return fmt.Errorf("%w: %q", ErrNoSuchBot, name)
		}
		vms = append(vms, vm)
	}
	vms = slices.DeleteFunc(vms, func(vm *BotVM) bool { return vm == nil || vm.R == nil })
	if len(vms) == 0 {
		return errors.New("no bot to debug")
	}

	sess := &debugSession{addr: addr, vms: vms, ended: make(chan struct{}, 1), done: make(chan struct{})}
	sess.hub = debugger.NewHub(debugger.Config{
		PauseMode: debugger.PauseAll,
		// Watches and the IDE's expressions run in a context of their own, not
		// charged to the paused turn.
		EvalLimits: rt.RuntimeResources{Cpu: cpuUnits(consoleCPU), Memory: defaultMaxMemory},
		OnAttach:   func() { r.setDebugState(func() { r.debugConnected = true }) },
		OnDetach: func() {
			r.setDebugState(func() { r.debugConnected, r.debugStop = false, nil })
			select {
			case sess.ended <- struct{}{}:
			default:
			}
		},
		OnPause: func(p debugger.PauseInfo) {
			r.setDebugState(func() { r.debugStop = &DebugStop{Bot: p.TargetName, File: p.File, Line: p.Line} })
		},
		OnResume: func() { r.setDebugState(func() { r.debugStop = nil }) },
	})
	for _, vm := range vms {
		r.reloadForDebugLocked(vm, true)
		sess.ids = append(sess.ids, sess.hub.Attach(vm.Username, vm.R, debugger.WithTargetSourceMapper(vm.debugSource)))
	}
	sess.srv = mobdebug.NewServer(sess.hub)
	ctx, cancel := context.WithCancel(context.Background())
	sess.cancel = cancel
	go sess.dial(ctx)

	r.debugMu.Lock()
	r.debug = sess
	r.debugMu.Unlock()
	r.notifyDebug()
	return nil
}

// dial connects to the IDE, and again after each disconnect, until ctx ends.
func (s *debugSession) dial(ctx context.Context) {
	defer close(s.done)
	for {
		if s.srv.ConnectRetry(ctx, s.addr, debugRedial) != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-s.ended:
		}
	}
}

// DisconnectDebugger ends the debugger session: stopped bots run on, and the
// bots compile without debug info from their next reload.
func (r *LocalRunner) DisconnectDebugger() {
	r.debugMu.Lock()
	sess := r.debug
	r.debug = nil
	r.debugMu.Unlock()
	if sess == nil {
		return
	}
	sess.cancel()
	<-sess.done
	_ = sess.srv.Close() // ends the IDE's session, which resumes any stopped bot
	for _, id := range sess.ids {
		sess.hub.Detach(id)
	}
	r.setDebugState(func() { r.debugConnected, r.debugStop = false, nil })
	r.stepMu.Lock()
	for _, vm := range sess.vms {
		if vm.R != nil {
			vm.R.SetDebugInfo(false)
		}
	}
	r.stepMu.Unlock()
}

// DebugStatus is the debugger session's state, for the viewer.
func (r *LocalRunner) DebugStatus() DebugStatus {
	r.debugMu.Lock()
	defer r.debugMu.Unlock()
	if r.debug == nil {
		return DebugStatus{}
	}
	st := DebugStatus{Active: true, Addr: r.debug.addr, Connected: r.debugConnected}
	for _, vm := range r.debug.vms {
		st.Bots = append(st.Bots, vm.Username)
	}
	if r.debugStop != nil {
		stop := *r.debugStop
		st.Stop = &stop
	}
	return st
}

// setDebugState changes the session's state under debugMu and tells the viewer.
func (r *LocalRunner) setDebugState(change func()) {
	r.debugMu.Lock()
	change()
	r.debugMu.Unlock()
	r.notifyDebug()
}

func (r *LocalRunner) notifyDebug() {
	r.stateMu.RLock()
	notify := r.onUpdate
	r.stateMu.RUnlock()
	if notify != nil {
		notify()
	}
}

// debugStopped reports whether a bot is stopped in the debugger, holding the tick.
func (r *LocalRunner) debugStopped() bool {
	r.debugMu.Lock()
	defer r.debugMu.Unlock()
	return r.debugStop != nil
}

// lockStep takes stepMu, or returns ErrDebugPaused at once while a bot is
// stopped in the debugger: the tick holds stepMu until the bot is continued,
// and the viewer must not wait for that.
func (r *LocalRunner) lockStep() error {
	if r.debugStopped() {
		return ErrDebugPaused
	}
	r.stepMu.Lock()
	return nil
}

// reloadForDebugLocked reloads vm's script, keeping Memory, compiled with debug
// info or without it. The caller holds stepMu.
func (r *LocalRunner) reloadForDebugLocked(vm *BotVM, on bool) {
	vm.R.SetDebugInfo(on)
	r.world.RLock()
	vm.gameTime = r.world.GameTime
	r.world.RUnlock()
	vm.world = r.world
	if err := vm.loadScript(vm.Script()); err != nil {
		msg := "debugger reload error: " + luaErrorText(err)
		vm.logError(msg, msg)
		return
	}
	vm.logSystem("", "Reloaded with debug info for the debugger")
}

// debugSource is the file the IDE knows a chunk by: the file on disk for a
// directory bot; for a built-in script, its path in the go-screeps source
// tree (bots/starter/main.lua), which an IDE opened on the repository finds.
// hive.lua or compose.lua a bot does not have is the shared one in bots/shared.
func (vm *BotVM) debugSource(chunk string) string {
	rel := strings.TrimPrefix(chunk, "@")
	switch {
	case vm.dirPath != "":
		full := filepath.Join(vm.dirPath, filepath.FromSlash(rel))
		if _, err := os.Stat(full); err == nil {
			return full
		}
	case vm.fsys != nil && vm.subdir != "":
		if _, err := fs.Stat(vm.fsys, path.Join(vm.subdir, rel)); err == nil {
			return path.Join("bots", vm.subdir, rel)
		}
	}
	if rel == "hive.lua" || rel == "compose.lua" {
		return "bots/shared/" + rel
	}
	return rel
}
