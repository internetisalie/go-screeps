package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestParsers(t *testing.T) {
	tests := []struct {
		name, format, data string
		want               []finding
		fails              bool
	}{
		{name: "vet clean", format: "vet", data: "{}\n{}\n"},
		{
			name: "vet, a package and its test variant", format: "vet",
			data: `{"p":{"printf":[{"posn":"/r/a.go:3:2","message":"bad verb"}]}}
{"p [p.test]":{"printf":[{"posn":"/r/a.go:3:2","message":"bad verb"}],"copylocks":[{"posn":"/r/a_test.go:9:1","message":"copies: a lock"}]}}`,
			want: []finding{
				{rule: "printf", path: "/r/a.go", line: 3, column: 2, message: "bad verb"},
				{rule: "copylocks", path: "/r/a_test.go", line: 9, column: 1, message: "copies: a lock"},
			},
		},
		{name: "vet analyzer error", format: "vet", data: `{"p":{"printf":{"error":"boom"}}}`, fails: true},
		{
			name: "luacheck", format: "lines", data: "bots/a.lua:7:1-5: (E011) expected <eof>\nbots/b.lua:2:3-4: (W211) unused variable 'x'\n",
			want: []finding{
				{rule: "E011", path: "bots/a.lua", line: 7, column: 1, message: "expected <eof>"},
				{rule: "W211", path: "bots/b.lua", line: 2, column: 3, message: "unused variable 'x'", warning: true},
			},
		},
		{name: "no code or column", format: "lines", data: "a.go:4: text\n", want: []finding{{rule: "finding", path: "a.go", line: 4, message: "text"}}},
		{name: "not a finding", format: "lines", data: "cannot start\n", fails: true},
		{name: "LuaLS clean", format: "luals", data: "[]"},
		{
			name: "LuaLS", format: "luals",
			data: `{"file:///r/a%20b.lua":[{"code":"undefined-global","message":"m","severity":2,"range":{"start":{"line":71,"character":6}}}]}`,
			want: []finding{{rule: "undefined-global", path: "/r/a b.lua", line: 72, column: 7, message: "m", warning: true}},
		},
		{name: "LuaLS cut short", format: "luals", data: `{"file:`, fails: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parsers[tt.format]([]byte(tt.data))
			if (err != nil) != tt.fails {
				t.Fatalf("error %v, want one: %v", err, tt.fails)
			}
			if !tt.fails && !slices.Equal(got, tt.want) {
				t.Errorf("findings %+v\nwant %+v", got, tt.want)
			}
		})
	}
}

// The document says whether the linter ran, so a crash never reads as a clean run.
func TestRun(t *testing.T) {
	tests := []struct {
		name, script string
		findings     int
		ran          bool
	}{
		{name: "clean", script: "true", ran: true},
		{name: "findings", script: "echo 'a.go:4:2: text'; exit 1", findings: 1, ran: true},
		{name: "crash", script: "echo 'cannot start' >&2; exit 1"},
		{name: "silent failure", script: "exit 3"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "out.json")
			var stdout, stderr bytes.Buffer
			n, err := run(config{tool: "t", format: "lines", out: path, command: []string{"sh", "-c", tt.script}}, &stdout, &stderr)
			if n != tt.findings || (err == nil) != tt.ran {
				t.Fatalf("%d findings, error %v; want %d, ran %v", n, err, tt.findings, tt.ran)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var doc struct {
				Runs []struct {
					Invocations []struct{ ExecutionSuccessful bool }
					Results     []struct{ RuleID string }
				}
			}
			if err := json.Unmarshal(data, &doc); err != nil {
				t.Fatal(err)
			}
			if r := doc.Runs[0]; r.Invocations[0].ExecutionSuccessful != tt.ran || len(r.Results) != tt.findings {
				t.Errorf("document %s", data)
			}
		})
	}
}
