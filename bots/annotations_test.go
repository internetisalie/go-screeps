package bots

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The strategy contract is the annotations at the top of bots/shared/compose.lua. docs/strategy.md
// quotes them; each ```lua block there must be a verbatim excerpt, so the two cannot drift apart.
func TestStrategyDocQuotesCompose(t *testing.T) {
	src := readFile(t, filepath.Join("shared", "compose.lua"))
	doc := readFile(t, filepath.Join("..", "docs", "strategy.md"))
	blocks := regexp.MustCompile("(?s)```lua\n(.*?)```").FindAllStringSubmatch(doc, -1)
	if len(blocks) == 0 {
		t.Fatal("docs/strategy.md quotes no annotations")
	}
	for _, b := range blocks {
		if !strings.Contains(src, b[1]) {
			first, _, _ := strings.Cut(b[1], "\n")
			t.Errorf("the block in docs/strategy.md starting %q is not an excerpt of compose.lua", first)
		}
	}
}

// Every fact a module reads or writes (c.facts.name) is a field of RoomFacts, and every field is
// one some module uses: a fact one module publishes and another reads is part of the contract.
func TestRoomFactsAnnotated(t *testing.T) {
	src := readFile(t, filepath.Join("shared", "compose.lua"))
	class := regexp.MustCompile(`(?s)---@class RoomFacts\n(.*?)\n\n`).FindStringSubmatch(src)
	if class == nil {
		t.Fatal("compose.lua has no RoomFacts class")
	}
	annotated := map[string]bool{}
	for _, m := range regexp.MustCompile(`---@field (\w+)\??`).FindAllStringSubmatch(class[1], -1) {
		annotated[m[1]] = true
	}
	used := map[string]string{}
	use := regexp.MustCompile(`\bfacts\.(\w+)`)
	err := filepath.WalkDir(".", func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".lua" || strings.HasPrefix(path, "types") {
			return err
		}
		for _, m := range use.FindAllStringSubmatch(readFile(t, path), -1) {
			used[m[1]] = path
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range slices.Sorted(maps.Keys(used)) {
		if !annotated[name] {
			t.Errorf("%s uses facts.%s, which RoomFacts in compose.lua does not annotate", used[name], name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(annotated)) {
		if used[name] == "" {
			t.Errorf("RoomFacts annotates %s, which no bot uses", name)
		}
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
