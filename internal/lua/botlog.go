package lua

import (
	"fmt"
	"regexp"
	"strings"
	"sync"

	rt "github.com/internetisalie/golua/runtime"

	"go-screeps/internal/engine"
)

// LogLevel ranks a bot log entry.
type LogLevel uint8

const (
	LogInfo LogLevel = iota
	LogWarn
	LogError
)

func (l LogLevel) String() string {
	switch l {
	case LogWarn:
		return "WARN"
	case LogError:
		return "ERROR"
	}
	return "INFO"
}

// LogEntry is one line of a bot's log: its print() output, its errors, and
// what the engine reports about it.
type LogEntry struct {
	// Seq numbers a bot's entries from 1, in order, across the ring buffer.
	Seq   uint64
	Tick  int64
	Level LogLevel
	Bot   string
	// Room is the room the line is about: the first room name in the message,
	// or the event's room for an engine line. Empty when it names none.
	Room string
	// System marks lines the engine wrote rather than the bot.
	System  bool
	Message string
	// Trace is the Lua stack of an error, innermost call first.
	Trace []string
	// Source is an error's line of bot code, as "main.lua:12: local x = c.pos",
	// when the error names one. Hint says in plain English what the error
	// usually means (ExplainError). Both are empty for other entries.
	Source string
	Hint   string
}

// String is the plain-text form: "[bot] message", errors as "[bot] error: message".
func (e LogEntry) String() string {
	msg := e.Message
	if e.Level == LogError {
		msg = "error: " + msg
	}
	if e.Bot == "" {
		return msg
	}
	return "[" + e.Bot + "] " + msg
}

const maxTraceFrames = 12

// luaErrorText is an error's message without golua's "error: " prefix, which
// LogEntry.String adds back for plain-text logs.
func luaErrorText(err error) string {
	if rtErr, ok := rt.AsError(err); ok {
		if s, ok := rtErr.Value().ToString(); ok {
			return s
		}
	}
	return strings.TrimPrefix(err.Error(), "error: ")
}

var (
	roomNameRE = regexp.MustCompile(`\b[WE]\d{1,3}[NS]\d{1,3}\b`)
	// A print() that starts with a level tag ("WARN:", "[ERROR]", "warning ")
	// gets that level. Screeps has only console.log; the tag is the convention.
	levelTagRE = regexp.MustCompile(`(?i)^\s*\[?(warn|warning|error)\]?:?\s+`)
)

// printEntry turns a print() message into a log entry.
func (vm *BotVM) printEntry(msg string) LogEntry { return printEntry(vm.Username, vm.gameTime, msg) }

// printEntry is bot's print() message at tick as a log entry.
func printEntry(bot string, tick int64, msg string) LogEntry {
	e := LogEntry{Tick: tick, Bot: bot, Message: msg}
	if m := levelTagRE.FindStringSubmatchIndex(msg); m != nil {
		if strings.EqualFold(msg[m[2]:m[3]], "error") {
			e.Level = LogError
		} else {
			e.Level = LogWarn
		}
		e.Message = msg[m[1]:]
	}
	e.Room = roomNameRE.FindString(e.Message)
	return e
}

// TurnFailure is a bot's latest run of failed turns: one failure, or the same
// failure on consecutive turns. A turn that succeeds ends the run.
type TurnFailure struct {
	// ID is the Seq of the run's first log entry. It is zero when the bot has
	// never failed, and changes only when a new run starts.
	ID uint64
	// Entry is the run's latest error, with its Lua stack.
	Entry LogEntry
	// FirstTick is the tick of the run's first failure; Count is how many
	// turns the run has failed.
	FirstTick int64
	Count     int
	// Ongoing is true while the bot's latest turn is part of this run.
	Ongoing bool
}

// logError records a failed turn with the Lua stack captured when the error
// was raised, if any. kind names the failure for TurnFailure: consecutive
// failures of the same kind are one run. It is the message itself, except for
// a CPU interrupt, whose message carries a limit that moves with the bucket.
func (vm *BotVM) logError(kind, msg string) {
	e := vm.appendEntry(LogEntry{
		Tick: vm.gameTime, Level: LogError, Bot: vm.Username, Room: roomNameRE.FindString(msg), Message: msg, Trace: vm.trace,
		Source: vm.sourceLine(msg, vm.trace), Hint: ExplainError(msg),
	})
	vm.trace = nil
	vm.statsMu.Lock()
	defer vm.statsMu.Unlock()
	f := &vm.failure
	if !f.Ongoing || vm.failureKind != kind {
		*f = TurnFailure{ID: e.Seq, FirstTick: e.Tick}
		vm.failureKind = kind
	}
	f.Entry, f.Count, f.Ongoing = e, f.Count+1, true
}

// turnSucceeded ends the current run of failures, if there is one.
func (vm *BotVM) turnSucceeded() {
	vm.statsMu.Lock()
	vm.failure.Ongoing = false
	vm.statsMu.Unlock()
}

// Failure returns the bot's latest run of failed turns; its ID is zero when
// the bot has never failed.
func (vm *BotVM) Failure() TurnFailure {
	vm.statsMu.RLock()
	defer vm.statsMu.RUnlock()
	return vm.failure
}

// logSystem records an engine line, at info level, about this bot.
func (vm *BotVM) logSystem(room, msg string) {
	vm.AppendEntry(LogEntry{Tick: vm.gameTime, Level: LogInfo, Bot: vm.Username, Room: room, System: true, Message: msg})
}

// captureTrace is the message handler of the bot's contexts: it records the
// Lua stack where an error was raised, then passes the error on unchanged.
// pcall and xpcall install their own handlers, so errors a bot catches never
// reach it.
func (vm *BotVM) captureTrace(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	vm.trace = luaTrace(c.Next())
	return c.PushingNext1(t.Runtime, c.Arg(0)), nil
}

// abortTrace is a golua debugger that keeps the Lua stack of the first run
// loop a Go panic unwinds (rt.HookFlagAbort): the frame a CPU limit kill or a
// panicking binding stopped. Later events of the same unwinding are the outer
// loops, so only the first is kept until trace is cleared.
type abortTrace struct {
	trace []string
}

func (a *abortTrace) OnEvent(_ *rt.Thread, c rt.Cont, ev rt.DebugEvent, _ int32) error {
	if ev == rt.DebugEventAbort && a.trace == nil {
		a.trace = luaTrace(c)
	}
	return nil
}

// luaTrace lists the frames from c outward as "file:line: in function 'name'".
func luaTrace(c rt.Cont) []string {
	var out []string
	for ; c != nil && len(out) < maxTraceFrames; c = c.Parent() {
		info := c.DebugInfo()
		if info == nil {
			continue
		}
		where := info.Source
		if info.CurrentLine > 0 {
			where = fmt.Sprintf("%s:%d", where, info.CurrentLine)
		}
		switch name := info.Name; name {
		case "", "?":
			out = append(out, where+": in main chunk")
		case "<lua function>":
			out = append(out, where+": in function <anonymous>")
		default:
			out = append(out, where+": in function '"+name+"'")
		}
	}
	return out
}

// eventLevel ranks an engine event for the log of the bot it concerns.
func eventLevel(kind string) LogLevel {
	switch kind {
	case "danger", "combat":
		return LogWarn
	}
	return LogInfo
}

// logWorldEventsLocked copies the engine events since the last step into the
// logs of the bots they concern. Callers hold stepMu.
func (r *LocalRunner) logWorldEventsLocked() {
	events := r.world.RecentEvents(0) // newest first
	last := r.lastEventID
	if len(events) > 0 && events[0].ID < last {
		last = 0 // a loaded snapshot restarted the event sequence
	}
	for i := len(events) - 1; i >= 0; i-- {
		ev := events[i]
		if ev.ID <= last {
			continue
		}
		r.lastEventID = ev.ID
		for _, vm := range r.bots {
			if vm != nil && vm.Username == ev.Actor {
				vm.AppendEntry(worldEventEntry(vm.Username, ev))
			}
		}
	}
}

// worldEventEntry is ev in its bot's log. Event messages name the actor for
// the shared feed ("LuaBot scout_1 entered W9N9"); the log is the actor's own,
// so the name is dropped.
func worldEventEntry(bot string, ev engine.WorldEvent) LogEntry {
	msg := strings.TrimPrefix(ev.Message, ev.Actor+" ")
	return LogEntry{Tick: ev.Tick, Level: eventLevel(ev.Kind), Bot: bot, Room: ev.Room, System: true, Message: msg}
}

// logBook is a bot's log: the newest max entries (defaultMaxLogs when zero), numbered from 1.
type logBook struct {
	mu   sync.Mutex
	logs []LogEntry
	max  int
	seq  uint64
}

// add appends e and returns it as stored, numbered.
func (b *logBook) add(e LogEntry) LogEntry {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.max <= 0 {
		b.max = defaultMaxLogs
	}
	b.seq++
	e.Seq = b.seq
	if len(b.logs) >= b.max {
		copy(b.logs, b.logs[1:])
		b.logs[len(b.logs)-1] = e
	} else {
		b.logs = append(b.logs, e)
	}
	return e
}

// entries copies the log, oldest first.
func (b *logBook) entries() []LogEntry {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]LogEntry(nil), b.logs...)
}
