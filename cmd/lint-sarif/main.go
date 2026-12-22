// Command lint-sarif runs a linter that has no SARIF output of its own, writes its findings as a
// SARIF 2.1.0 document and prints them, one a line. It fails when there is a finding, or when the
// linter could not run, which the document records as an unsuccessful invocation.
//
//	lint-sarif -tool NAME -format vet|lines|luals -o FILE [-in FILE] -- COMMAND ARGS...
//
// The formats are `go vet -json`; lines of path:line:column: (CODE) message, where the column's end
// and the code may be missing; and LuaLS's JSON check file, which -in names.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

func main() {
	var c config
	flag.StringVar(&c.tool, "tool", "", "the linter's name in the document")
	flag.StringVar(&c.format, "format", "", "what the linter writes: vet, lines or luals")
	flag.StringVar(&c.out, "o", "", "the SARIF file to write")
	flag.StringVar(&c.in, "in", "", "the file the linter writes its findings to, instead of stdout")
	flag.Parse()
	c.command = flag.Args()
	if c.tool == "" || c.out == "" || len(c.command) == 0 || parsers[c.format] == nil {
		flag.Usage()
		os.Exit(2)
	}
	n, err := run(c, os.Stdout, os.Stderr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "lint-sarif:", err)
	}
	if n > 0 || err != nil {
		os.Exit(1)
	}
}

type config struct {
	tool, format, out, in string
	command               []string
}

// finding is one result; the columns are 1-based and 0 when unknown.
type finding struct {
	rule, path, message string
	line, column        int
	warning             bool
}

var parsers = map[string]func(data []byte) ([]finding, error){"vet": parseVet, "lines": parseLines, "luals": parseLuaLS}

// run runs the linter and returns how many findings it has. The document is written whether or not
// the linter ran; the error is why it did not, or why its output could not be read.
func run(c config, stdout, stderr io.Writer) (int, error) {
	if c.in != "" {
		if err := os.Remove(c.in); err != nil && !errors.Is(err, os.ErrNotExist) {
			return 0, err // an old file would pass for this run's
		}
	}
	var out bytes.Buffer
	cmd := exec.Command(c.command[0], c.command[1:]...) //nolint:noctx // it runs until the linter ends, as make would
	cmd.Stdout, cmd.Stderr = &out, stderr
	runErr := cmd.Run()
	data := out.Bytes()
	var err error
	if c.in != "" {
		data, err = os.ReadFile(c.in)
	}
	var found []finding
	if err == nil {
		found, err = parsers[c.format](data)
	}
	// The linters of format lines fail on findings too, so there only a failure without any means
	// that the linter did not run. The others exit 0 with findings.
	if runErr != nil && (len(found) == 0 || c.format != "lines") {
		err = fmt.Errorf("%s: %w", c.tool, runErr)
	}
	if err != nil {
		_, _ = stderr.Write(out.Bytes())
	}
	root, wdErr := os.Getwd()
	if wdErr != nil {
		return 0, wdErr
	}
	for i := range found {
		found[i].path = relative(root, found[i].path)
		f := found[i]
		_, _ = fmt.Fprintf(stdout, "%s:%d:%d: %s (%s)\n", f.path, f.line, f.column, f.message, f.rule)
	}
	doc, jsonErr := json.MarshalIndent(document(c, found, cmd.ProcessState.ExitCode(), err == nil), "", "  ")
	if jsonErr != nil {
		return 0, jsonErr
	}
	if writeErr := os.WriteFile(c.out, append(doc, '\n'), 0o644); writeErr != nil {
		return 0, writeErr
	}
	return len(found), err
}

// relative is path below root with slashes, or path itself when it is elsewhere.
func relative(root, path string) string {
	if !filepath.IsAbs(path) {
		return filepath.ToSlash(filepath.Clean(path))
	}
	rel, err := filepath.Rel(root, path)
	if err != nil || strings.HasPrefix(rel, "..") {
		return filepath.ToSlash(path)
	}
	return filepath.ToSlash(rel)
}

// parseVet reads the objects go vet -json writes, one a package: by package, then by analyzer, a
// list of diagnostics, or an object holding the analyzer's error.
func parseVet(data []byte) ([]finding, error) {
	var found []finding
	for dec := json.NewDecoder(bytes.NewReader(data)); ; {
		var packages map[string]map[string]json.RawMessage
		if err := dec.Decode(&packages); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return found, fmt.Errorf("go vet's output: %w", err)
		}
		for pkg, analyzers := range packages {
			for name, raw := range analyzers {
				var diagnostics []struct{ Posn, Message string }
				if json.Unmarshal(raw, &diagnostics) != nil {
					return found, fmt.Errorf("%s failed on %s: %s", name, pkg, raw)
				}
				for _, d := range diagnostics {
					f, ok := parseLine(d.Posn + ": " + d.Message)
					if !ok {
						return found, fmt.Errorf("no position in %q", d.Posn)
					}
					f.rule = name
					found = append(found, f)
				}
			}
		}
	}
	// A package and its test variant report the same finding.
	slices.SortFunc(found, compare)
	return slices.Compact(found), nil
}

func compare(a, b finding) int {
	if c := strings.Compare(a.path, b.path); c != 0 {
		return c
	}
	if a.line != b.line {
		return a.line - b.line
	}
	if a.column != b.column {
		return a.column - b.column
	}
	return strings.Compare(a.rule+a.message, b.rule+b.message)
}

var linePattern = regexp.MustCompile(`^(.+?):(\d+)(?::(\d+)(?:-\d+)?)?: (?:\(([EW]\d+)\) )?(.+)$`)

func parseLine(s string) (finding, bool) {
	m := linePattern.FindStringSubmatch(s)
	if m == nil {
		return finding{}, false
	}
	line, _ := strconv.Atoi(m[2])
	column, _ := strconv.Atoi(m[3])
	return finding{path: m[1], line: line, column: column, rule: m[4], message: m[5], warning: strings.HasPrefix(m[4], "W")}, true
}

func parseLines(data []byte) ([]finding, error) {
	var found []finding
	for s := range strings.Lines(string(data)) {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		f, ok := parseLine(s)
		if !ok {
			return found, fmt.Errorf("not a finding: %q", s)
		}
		if f.rule == "" {
			f.rule = "finding"
		}
		found = append(found, f)
	}
	return found, nil
}

// parseLuaLS reads LuaLS's check file: by file URI, a list of LSP diagnostics, whose positions
// count from 0. With no findings it holds an empty list.
func parseLuaLS(data []byte) ([]finding, error) {
	if string(bytes.TrimSpace(data)) == "[]" {
		return nil, nil
	}
	var files map[string][]struct {
		Code, Message string
		Severity      int
		Range         struct{ Start struct{ Line, Character int } }
	}
	if err := json.Unmarshal(data, &files); err != nil {
		return nil, fmt.Errorf("LuaLS's check file: %w", err)
	}
	var found []finding
	for uri, diagnostics := range files {
		u, err := url.Parse(uri)
		if err != nil {
			return found, err
		}
		for _, d := range diagnostics {
			found = append(found, finding{
				rule: d.Code, path: filepath.FromSlash(u.Path), message: d.Message,
				line: d.Range.Start.Line + 1, column: d.Range.Start.Character + 1, warning: d.Severity > 1,
			})
		}
	}
	slices.SortFunc(found, compare)
	return found, nil
}

// object is a JSON object of the document.
type object = map[string]any

func document(c config, found []finding, exitCode int, ran bool) object {
	rules, results := []object{}, []object{}
	seen := map[string]bool{}
	for _, f := range found {
		if !seen[f.rule] {
			seen[f.rule] = true
			rules = append(rules, object{"id": f.rule})
		}
		region := object{"startLine": f.line}
		if f.column > 0 {
			region["startColumn"] = f.column
		}
		level := "error"
		if f.warning {
			level = "warning"
		}
		results = append(results, object{
			"ruleId": f.rule, "level": level, "message": object{"text": f.message},
			"locations": []object{{"physicalLocation": object{
				"artifactLocation": object{"uri": (&url.URL{Path: f.path}).String(), "uriBaseId": "%SRCROOT%"},
				"region":           region,
			}}},
		})
	}
	return object{
		"version": "2.1.0", "$schema": "https://json.schemastore.org/sarif-2.1.0.json",
		"runs": []object{{
			"tool":        object{"driver": object{"name": c.tool, "rules": rules}},
			"invocations": []object{{"commandLine": strings.Join(c.command, " "), "exitCode": exitCode, "executionSuccessful": ran}},
			"results":     results,
		}},
	}
}
