package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The report joins the packages' files, and a file no test loaded counts at 0%.
func TestRunJoinsThePackages(t *testing.T) {
	root, dir := t.TempDir(), t.TempDir()
	write := func(path, src string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(root, "bots/a.lua"), "local x = 1\nx = 2\nx = 3\nreturn x\n")
	write(filepath.Join(root, "bots/b.lua"), "return 1\n")
	report := filepath.Join(dir, "report")
	var out strings.Builder
	if err := run(root, dir, report, &out); err == nil {
		t.Error("no recorded lines, and no error")
	}
	write(filepath.Join(dir, "lines-x.txt"), "bots/a.lua:1\nbots/a.lua:2\n")
	write(filepath.Join(dir, "lines-y.txt"), "bots/a.lua:2\nbots/a.lua:4\n")
	out.Reset()
	if err := run(root, dir, report, &out); err != nil {
		t.Fatal(err)
	}
	if want := "bots/a.lua 75.0%\nbots/b.lua 0.0%\ntotal Lua 60.0%\n"; out.String() != want {
		t.Errorf("printed %q, want %q", out.String(), want)
	}
	got, err := os.ReadFile(report)
	if err != nil {
		t.Fatal(err)
	}
	want := "SF:bots/a.lua\nDA:1,1\nDA:2,1\nDA:3,0\nDA:4,1\nLF:4\nLH:3\nend_of_record\n" +
		"SF:bots/b.lua\nDA:1,0\nLF:1\nLH:0\nend_of_record\n"
	if string(got) != want {
		t.Errorf("report %q, want %q", got, want)
	}
}
