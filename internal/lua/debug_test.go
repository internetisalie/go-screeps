package lua

import (
	"bufio"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go-screeps/internal/engine"
)

// ide is the IDE's end of a MobDebug connection: it listens, and the runner dials it.
type ide struct {
	t    *testing.T
	conn net.Conn
	r    *bufio.Reader
	// changed is signalled as the debugger session's state changes.
	changed chan struct{}
}

func (c *ide) send(cmd string) {
	c.t.Helper()
	if _, err := c.conn.Write([]byte(cmd + "\n")); err != nil {
		c.t.Fatalf("send %q: %v", cmd, err)
	}
}

func (c *ide) expect(want string) {
	c.t.Helper()
	line, err := c.r.ReadString('\n')
	if err != nil {
		c.t.Fatalf("waiting for %q: %v", want, err)
	}
	if got := strings.TrimRight(line, "\r\n"); got != want {
		c.t.Fatalf("got %q, want %q", got, want)
	}
}

// waitFor returns once cond holds, checking it at each change of the session's state.
func (c *ide) waitFor(what string, cond func() bool) {
	c.t.Helper()
	hung := time.After(10 * time.Second)
	for !cond() {
		select {
		case <-c.changed:
		case <-hung:
			c.t.Fatalf("timed out waiting for %s", what)
		}
	}
}

// debugSetup is a runner with one directory bot, Alice, debugged from an IDE
// connection the test holds.
func debugSetup(t *testing.T) (r *LocalRunner, dir string, c *ide) {
	t.Helper()
	dir = t.TempDir()
	const src = "local n = 0\nreturn function(Game, Memory)\n  n = n + 1\n  Memory.n = n\nend\n"
	if err := os.WriteFile(filepath.Join(dir, "main.lua"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	w := engine.NewWorld()
	w.GenerateRoom("W1N1", 101)
	r = NewLocalRunner(w, "W1N1")
	t.Cleanup(r.Close)
	if err := r.AddDirBot("Alice", "W1N1", dir); err != nil {
		t.Fatal(err)
	}

	changed := make(chan struct{}, 1)
	r.onUpdate = func() {
		select {
		case changed <- struct{}{}:
		default:
		}
	}

	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	if err := r.ConnectDebugger(ln.Addr().String(), nil); err != nil {
		t.Fatalf("ConnectDebugger: %v", err)
	}
	if !r.Bots()[0].R.DebugInfoEnabled() {
		t.Fatal("the bot should compile with debug info while debugged")
	}
	conn, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	c = &ide{t: t, conn: conn, r: bufio.NewReader(conn), changed: changed}
	c.waitFor("the IDE to be connected", func() bool { return r.DebugStatus().Connected })
	return r, dir, c
}

// waitTick fails unless done closes within a few seconds.
func waitTick(t *testing.T, done <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal(what)
	}
}

// While a bot is stopped, the viewer's reads answer and its actions that need
// the tick are refused instead of waiting.
func checkStoppedRunner(t *testing.T, r *LocalRunner) {
	t.Helper()
	if len(r.Bots()) != 1 || r.BotLogs("Alice") == nil || len(r.NPCScripts()) != 0 {
		t.Fatal("reads while stopped")
	}
	_ = r.EmpireStats()
	if _, err := r.EvalConsole("Alice", "1"); !errors.Is(err, ErrDebugPaused) {
		t.Fatalf("console while stopped: %v", err)
	}
	if err := r.ReloadBot("Alice"); !errors.Is(err, ErrDebugPaused) {
		t.Fatalf("reload while stopped: %v", err)
	}
	r.SetPaused(true)
	r.SetPaused(false)
}

// A bot stops at a breakpoint the IDE sets, the viewer keeps working while it
// holds the tick, and the tick finishes when the IDE continues.
func TestDebuggerBreakpoint(t *testing.T) {
	r, dir, c := debugSetup(t)

	// A new session stops at the first line the bot runs.
	ticked := make(chan struct{})
	go func() { r.StepTick(); close(ticked) }()
	c.waitFor("the initial stop", func() bool { return r.DebugStatus().Stop != nil })
	if stop := r.DebugStatus().Stop; stop.Bot != "Alice" || stop.Line != 3 {
		t.Fatalf("initial stop = %+v, want Alice line 3", stop)
	}
	checkStoppedRunner(t, r)

	c.send("BASEDIR " + filepath.ToSlash(dir) + "/")
	c.expect("200 OK")
	c.send("SETB main.lua 4")
	c.expect("200 OK")
	c.send("RUN")
	c.expect("200 OK")
	c.expect("202 Paused main.lua 4")
	if stop := r.DebugStatus().Stop; stop == nil || stop.File != "main.lua" || stop.Line != 4 {
		t.Fatalf("breakpoint stop = %+v, want main.lua line 4", stop)
	}

	c.send("RUN")
	c.expect("200 OK")
	waitTick(t, ticked, "the tick did not finish after RUN")
	if r.DebugStatus().Stop != nil {
		t.Fatal("still stopped after the tick")
	}

	r.DisconnectDebugger()
	if st := r.DebugStatus(); st.Active || r.Bots()[0].R.DebugInfoEnabled() {
		t.Fatalf("after disconnect: %+v, debug info %v", st, r.Bots()[0].R.DebugInfoEnabled())
	}
	done := make(chan struct{})
	go func() { r.StepTick(); close(done) }()
	waitTick(t, done, "a tick after disconnecting stopped")
}
