// Command scenario runs Lua scenario tests (see internal/lua/scenario.go) against the real
// engine and the stock bots. It prints Lunar's Lunity test events, one JSON object per line,
// so it can stand in as the Lua interpreter of a Lunar "Lua Test" run configuration (Lunity
// framework):
//
//	go build -o bin/scenario ./cmd/scenario
//	bin/scenario bots/scenarios/exits.lua
//	bin/scenario -run test_scout_reaches_two_hop_target bots/scenarios
//
// It exits 1 when any test fails.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"go-screeps/bots"
	"go-screeps/internal/lua"
)

func main() {
	version := flag.Bool("v", false, "print the Lua version and exit, like lua -v")
	run := flag.String("run", "", "comma-separated test names to run (default all)")
	flag.Parse()
	if *version {
		fmt.Println("Lua 5.4  go-screeps scenario runner (golua)")
		return
	}
	if flag.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "usage: scenario [-run test_a,test_b] file.lua|dir ...")
		os.Exit(2)
	}
	var only []string
	if *run != "" {
		only = strings.Split(*run, ",")
	}
	files, err := scenarioFiles(flag.Args())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	enc := json.NewEncoder(os.Stdout)
	emit := func(ev lua.ScenarioEvent) {
		if err := enc.Encode(ev); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	}
	codes := map[string]lua.ScenarioBot{
		"starter":  {FS: bots.StarterFS, Subdir: "starter"},
		"raider":   {FS: bots.RaiderFS, Subdir: "raider"},
		"merchant": {FS: bots.MerchantFS, Subdir: "merchant"},
	}
	failed := 0
	for _, path := range files {
		src, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		failed += lua.RunScenarioFile(path, src, codes, only, emit, os.Stdout)
	}
	if failed > 0 {
		os.Exit(1)
	}
}

// scenarioFiles expands directories to the .lua files under them.
func scenarioFiles(args []string) ([]string, error) {
	var out []string
	for _, a := range args {
		st, err := os.Stat(a)
		if err != nil {
			return nil, err
		}
		if !st.IsDir() {
			out = append(out, a)
			continue
		}
		err = filepath.WalkDir(a, func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(p, ".lua") {
				out = append(out, p)
			}
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}
