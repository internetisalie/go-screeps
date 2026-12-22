package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Events as go test -json writes them for a package with a passing test, a failing one, a
// skipped one and a benchmark.
const events = `{"Action":"start","Package":"p"}
{"Action":"run","Package":"p","Test":"TestPass"}
{"Action":"output","Package":"p","Test":"TestPass","Output":"=== RUN   TestPass\n"}
{"Action":"output","Package":"p","Test":"TestPass","Output":"    a_test.go:9: passing log\n"}
{"Action":"output","Package":"p","Test":"TestPass","Output":"--- PASS: TestPass (0.00s)\n"}
{"Action":"pass","Package":"p","Test":"TestPass"}
{"Action":"run","Package":"p","Test":"TestFail"}
{"Action":"output","Package":"p","Test":"TestFail","Output":"=== RUN   TestFail\n"}
{"Action":"output","Package":"p","Test":"TestFail","Output":"    a_test.go:12: it broke\n"}
{"Action":"output","Package":"p","Test":"TestFail","Output":"--- FAIL: TestFail (0.00s)\n"}
{"Action":"fail","Package":"p","Test":"TestFail"}
{"Action":"run","Package":"p","Test":"TestSkip"}
{"Action":"output","Package":"p","Test":"TestSkip","Output":"--- SKIP: TestSkip (0.00s)\n"}
{"Action":"skip","Package":"p","Test":"TestSkip"}
{"Action":"run","Package":"p","Test":"BenchmarkX"}
{"Action":"output","Package":"p","Test":"BenchmarkX","Output":"=== RUN   BenchmarkX\n","OutputType":"frame"}
{"Action":"output","Package":"p","Test":"BenchmarkX","Output":"BenchmarkX\n"}
{"Action":"output","Package":"p","Test":"BenchmarkX","Output":"BenchmarkX-20 \t       1\t       100 ns/op\n"}
{"Action":"output","Package":"p","Output":"FAIL\n"}
{"Action":"output","Package":"p","Output":"FAIL\tp\t0.01s\n"}
{"Action":"fail","Package":"p"}
{"Action":"run","Package":"q","Test":"TestHang"}
{"Action":"output","Package":"q","Test":"TestHang","Output":"panic: test timed out\n"}
`

// test-output keeps every event and prints what go test without -v would: the failing test's
// output, benchmark results and package lines, and a test cut short.
func TestRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "results.json")
	ctrfPath := filepath.Join(t.TempDir(), "results.ctrf.json")
	var out bytes.Buffer
	if err := run(strings.NewReader(events), &out, path, ctrfPath); err != nil {
		t.Fatal(err)
	}
	want := "=== RUN   TestFail\n    a_test.go:12: it broke\n--- FAIL: TestFail (0.00s)\n" +
		"BenchmarkX-20 \t       1\t       100 ns/op\n" +
		"FAIL\nFAIL\tp\t0.01s\n" +
		"panic: test timed out\n"
	if out.String() != want {
		t.Errorf("printed:\n%s\nwant:\n%s", out.String(), want)
	}
	kept, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(kept) != events {
		t.Errorf("file holds:\n%s", kept)
	}
}
