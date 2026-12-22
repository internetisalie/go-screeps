// Command test-output reads `go test -json` on stdin, keeps every event in the file it is given,
// and prints what `go test` without -v would have: each package's result line, benchmark results,
// and a test's output only when it fails. A CI log stays short while the JSON goes to UniTrack.
// Given a second file, it writes the results there as a CTRF report.
// The make targets pipe the tests into it under pipefail, so the tests' exit status is the
// recipe's.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

func main() {
	if len(os.Args) != 2 && len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: go test -json ... | test-output FILE [CTRF-FILE]")
		os.Exit(2)
	}
	var ctrfPath string
	if len(os.Args) == 3 {
		ctrfPath = os.Args[2]
	}
	if err := run(os.Stdin, os.Stdout, os.Args[1], ctrfPath); err != nil {
		fmt.Fprintln(os.Stderr, "test-output:", err)
		os.Exit(1)
	}
}

// event is the part of a test2json event test-output reads.
type event struct {
	Action, Package, Test, Output, OutputType string
	ImportPath, FailedBuild                   string // of a build's output, and of the build that failed a package
	Time                                      time.Time
	Elapsed                                   float64 // seconds
}

// run keeps the events in path and, unless ctrfPath is empty, their results in ctrfPath.
func run(stdin io.Reader, stdout io.Writer, path, ctrfPath string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	p := printer{out: bufio.NewWriter(stdout), held: map[string][]string{}}
	record := newRecorder()
	in := bufio.NewScanner(stdin)
	in.Buffer(make([]byte, 0, 1<<20), 64<<20)
	for in.Scan() {
		line := in.Bytes()
		if _, err := f.Write(append(line, '\n')); err != nil {
			return err
		}
		var ev event
		if json.Unmarshal(line, &ev) != nil {
			p.print(string(line) + "\n") // not an event: printed before the tests ran
		} else {
			p.event(ev)
			record.event(ev)
		}
		if err := p.out.Flush(); err != nil {
			return err
		}
	}
	if err := in.Err(); err != nil {
		return err
	}
	p.flushHeld() // tests cut short by a panic or a timeout
	if err := p.out.Flush(); err != nil {
		return err
	}
	if err := f.Close(); err != nil || ctrfPath == "" {
		return err
	}
	return record.write(ctrfPath)
}

// printer holds each running test's output until the test ends.
type printer struct {
	out  *bufio.Writer
	held map[string][]string // by package and test
	keys []string            // held's keys in the order the tests started
}

// print writes s; a write error comes back from the next Flush.
func (p *printer) print(s string) { _, _ = p.out.WriteString(s) }

func (p *printer) event(ev event) {
	switch {
	case ev.Action == "build-output":
		p.print(ev.Output)
	case ev.Test == "":
		if ev.Action == "output" && ev.Output != "PASS\n" { // go test without -v prints only the ok line
			p.print(ev.Output)
		}
	case strings.HasPrefix(ev.Test, "Benchmark"):
		// A benchmark has no end event; its result lines print as they come, without the frame
		// lines and the bare name go test prints before each.
		if ev.Action == "output" && ev.OutputType != "frame" && ev.Output != ev.Test+"\n" {
			p.print(ev.Output)
		}
	default:
		p.testEvent(ev)
	}
}

// testEvent holds a test's output until it ends, and prints it if the test failed.
func (p *printer) testEvent(ev event) {
	key := ev.Package + " " + ev.Test
	switch ev.Action {
	case "output":
		if _, ok := p.held[key]; !ok {
			p.keys = append(p.keys, key)
		}
		p.held[key] = append(p.held[key], ev.Output)
	case "fail":
		for _, s := range p.held[key] {
			p.print(s)
		}
		delete(p.held, key)
	case "pass", "skip":
		delete(p.held, key)
	}
}

func (p *printer) flushHeld() {
	for _, key := range p.keys {
		for _, s := range p.held[key] {
			p.print(s)
		}
		delete(p.held, key)
	}
}
