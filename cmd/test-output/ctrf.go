package main

import (
	"encoding/json"
	"math"
	"os"
	"slices"
	"strings"
	"time"
)

// ctrfReport is a CTRF document (https://ctrf.io), the parts test-output fills.
type ctrfReport struct {
	ReportFormat string      `json:"reportFormat"`
	SpecVersion  string      `json:"specVersion"`
	Results      ctrfResults `json:"results"`
}

type ctrfResults struct {
	Tool    ctrfTool    `json:"tool"`
	Summary ctrfSummary `json:"summary"`
	Tests   []ctrfTest  `json:"tests"`
}

type ctrfTool struct {
	Name string `json:"name"`
}

type ctrfSummary struct {
	Tests   int   `json:"tests"`
	Passed  int   `json:"passed"`
	Failed  int   `json:"failed"`
	Pending int   `json:"pending"`
	Skipped int   `json:"skipped"`
	Other   int   `json:"other"`
	Start   int64 `json:"start"` // Unix milliseconds, as Stop
	Stop    int64 `json:"stop"`
}

type ctrfTest struct {
	Name     string   `json:"name"`
	Status   string   `json:"status"`
	Duration int64    `json:"duration"` // milliseconds
	Suite    []string `json:"suite"`    // the package
	Message  string   `json:"message,omitempty"`
}

// recorder turns test events into a CTRF report. A test that never ended is failed, and so is a
// package that failed with no failed test, as one that does not compile: it gets an entry under its
// own name, so that a red run never reads as green. Benchmarks are not tests and have no entry.
type recorder struct {
	report  ctrfReport
	running []ctrfTest          // started, in order
	output  map[string][]string // by package and test, or by package, or by the import path of a build
	failed  map[string]bool     // packages with a failed test
}

func newRecorder() *recorder {
	return &recorder{
		report: ctrfReport{ReportFormat: "CTRF", SpecVersion: "0.0.0", Results: ctrfResults{Tool: ctrfTool{Name: "go test"}, Tests: []ctrfTest{}}},
		output: map[string][]string{}, failed: map[string]bool{},
	}
}

func (r *recorder) event(ev event) {
	if ms := ev.Time.UnixMilli(); !ev.Time.IsZero() {
		s := &r.report.Results.Summary
		if s.Start == 0 {
			s.Start = ms
		}
		s.Stop = max(s.Stop, ms)
	}
	switch {
	case ev.Action == "build-output":
		r.output[ev.ImportPath] = append(r.output[ev.ImportPath], ev.Output)
	case strings.HasPrefix(ev.Test, "Benchmark"):
	case ev.Action == "output":
		key := outputKey(ev.Package, ev.Test)
		r.output[key] = append(r.output[key], ev.Output)
	case ev.Test == "":
		r.packageEvent(ev)
	case ev.Action == "run":
		r.running = append(r.running, ctrfTest{Name: ev.Test, Suite: []string{ev.Package}})
	case ev.Action == "pass" || ev.Action == "fail" || ev.Action == "skip":
		r.running = slices.DeleteFunc(r.running, func(t ctrfTest) bool { return t.Name == ev.Test && t.Suite[0] == ev.Package })
		r.end(ev, ev.Test)
	}
}

func (r *recorder) packageEvent(ev event) {
	if ev.Action != "fail" {
		if ev.Action == "pass" {
			delete(r.output, ev.Package)
		}
		return
	}
	r.failRunning(func(t ctrfTest) bool { return t.Suite[0] == ev.Package })
	if !r.failed[ev.Package] {
		r.output[ev.Package] = append(r.output[ev.FailedBuild], r.output[ev.Package]...)
		r.end(ev, "")
	}
}

// failRunning ends the running tests that match, as failed.
func (r *recorder) failRunning(match func(ctrfTest) bool) {
	for _, t := range r.running {
		if match(t) {
			key := outputKey(t.Suite[0], t.Name)
			r.output[key] = append(r.output[key], "the test did not end\n")
			r.end(event{Action: "fail", Package: t.Suite[0]}, t.Name)
		}
	}
	r.running = slices.DeleteFunc(r.running, match)
}

// end records a result: a test's, or with no name its package's.
func (r *recorder) end(ev event, test string) {
	key := outputKey(ev.Package, test)
	t := ctrfTest{Name: test, Suite: []string{ev.Package}, Duration: int64(math.Round(ev.Elapsed * 1000))}
	if test == "" {
		t.Name = ev.Package
	}
	s := &r.report.Results.Summary
	s.Tests++
	switch ev.Action {
	case "pass":
		t.Status = "passed"
		s.Passed++
	case "skip":
		t.Status = "skipped"
		s.Skipped++
	default:
		t.Status, t.Message = "failed", strings.Join(r.output[key], "")
		s.Failed++
		r.failed[ev.Package] = true
	}
	delete(r.output, key)
	r.report.Results.Tests = append(r.report.Results.Tests, t)
}

func outputKey(pkg, test string) string {
	if test == "" {
		return pkg
	}
	return pkg + " " + test
}

// write ends the tests still running, as the events were cut short, and writes the report.
func (r *recorder) write(path string) error {
	r.failRunning(func(ctrfTest) bool { return true })
	if s := &r.report.Results.Summary; s.Start == 0 { // no events
		s.Start = time.Now().UnixMilli()
		s.Stop = s.Start
	}
	data, err := json.MarshalIndent(r.report, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}
