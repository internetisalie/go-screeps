package ui

import (
	"errors"
	"fmt"
	"testing"
)

func TestConsoleTranscript(t *testing.T) {
	var log []consoleEntry
	if _, ok := consoleBegin(log, "Bot", "  "); ok {
		t.Fatal("a blank command must not run")
	}
	log, ok := consoleBegin(log, "Bot", " Game.time ")
	if !ok || len(log) != 1 || log[0].cmd != "Game.time" || !log[0].running {
		t.Fatalf("begin = %+v, %v", log, ok)
	}
	if again, ok := consoleBegin(log, "Bot", "1"); ok || len(again) != 1 {
		t.Fatal("a second command must wait for the running one")
	}
	log = consoleFinish(log, "42", nil)
	if e := log[0]; e.running || e.failed || e.out != "42" {
		t.Fatalf("finish = %+v", e)
	}
	if again := consoleFinish(log, "late", nil); again[0].out != "42" {
		t.Fatal("finish must only settle a running command")
	}

	log, _ = consoleBegin(log, "Bot", "print(1) error('x')")
	log = consoleFinish(log, "1", errors.New("boom"))
	if e := log[1]; !e.failed || e.out != "1\nboom" {
		t.Fatalf("failed command = %+v; want its output, then the error", e)
	}

	for i := range consoleKeep + 5 {
		log, _ = consoleBegin(log, "Bot", fmt.Sprint(i))
		log = consoleFinish(log, "", nil)
	}
	if len(log) != consoleKeep || log[0].cmd != "5" || log[len(log)-1].cmd != fmt.Sprint(consoleKeep+4) {
		t.Fatalf("transcript keeps %d entries from %q to %q", len(log), log[0].cmd, log[len(log)-1].cmd)
	}
}
