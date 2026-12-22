package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ctrfOf is the report of events, as status, package and test a line, and its summary.
func ctrfOf(t *testing.T, events string) (string, ctrfReport) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "r.ctrf.json")
	if err := run(strings.NewReader(events), &bytes.Buffer{}, filepath.Join(dir, "r.json"), path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var r ctrfReport
	if err := json.Unmarshal(data, &r); err != nil {
		t.Fatal(err)
	}
	var lines strings.Builder
	for _, c := range r.Results.Tests {
		lines.WriteString(c.Status + " " + c.Suite[0] + " " + c.Name + "\n")
	}
	return lines.String(), r
}

// The report counts every test, one cut short as failed; benchmarks have no entry.
func TestCTRF(t *testing.T) {
	got, r := ctrfOf(t, events)
	if want := "passed p TestPass\nfailed p TestFail\nskipped p TestSkip\nfailed q TestHang\n"; got != want {
		t.Errorf("tests:\n%swant:\n%s", got, want)
	}
	s := r.Results.Summary
	s.Start, s.Stop = 0, 0
	if want := (ctrfSummary{Tests: 4, Passed: 1, Failed: 2, Skipped: 1}); s != want {
		t.Errorf("summary %+v, want %+v", s, want)
	}
	if m := r.Results.Tests[1].Message; !strings.Contains(m, "a_test.go:12: it broke") {
		t.Errorf("the failure's message is %q", m)
	}
	if m := r.Results.Tests[3].Message; !strings.Contains(m, "panic: test timed out") || !strings.Contains(m, "did not end") {
		t.Errorf("the cut-short test's message is %q", m)
	}
}

// A package that fails with no failed test is an entry of its own, holding the reason.
func TestCTRFPackageFailure(t *testing.T) {
	got, r := ctrfOf(t, `{"ImportPath":"p [p.test]","Action":"build-output","Output":"p/a_test.go:3:1: syntax error\n"}
{"ImportPath":"p [p.test]","Action":"build-fail"}
{"Time":"2026-12-22T10:00:00Z","Action":"start","Package":"p"}
{"Time":"2026-12-22T10:00:00Z","Action":"output","Package":"p","Output":"FAIL\tp [build failed]\n"}
{"Time":"2026-12-22T10:00:02Z","Action":"fail","Package":"p","Elapsed":0,"FailedBuild":"p [p.test]"}
{"Time":"2026-12-22T10:00:03Z","Action":"run","Package":"q","Test":"TestA"}
{"Time":"2026-12-22T10:00:04Z","Action":"pass","Package":"q","Test":"TestA","Elapsed":1.25}
{"Time":"2026-12-22T10:00:04Z","Action":"pass","Package":"q","Elapsed":1.3}
`)
	if want := "failed p p\npassed q TestA\n"; got != want {
		t.Fatalf("tests:\n%swant:\n%s", got, want)
	}
	if m := r.Results.Tests[0].Message; !strings.Contains(m, "syntax error") || !strings.Contains(m, "[build failed]") {
		t.Errorf("the package's message is %q", m)
	}
	if d := r.Results.Tests[1].Duration; d != 1250 {
		t.Errorf("duration %d ms, want 1250", d)
	}
	if s := r.Results.Summary; s.Stop-s.Start != 4000 {
		t.Errorf("the run took %d ms, want 4000", s.Stop-s.Start)
	}
}
