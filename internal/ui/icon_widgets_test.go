package ui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go-screeps/internal/engine"
	"go-screeps/internal/ui/icons"
)

// Every event and entity icon has a colour role, and every role has an icon.
func TestIconColorRoles(t *testing.T) {
	sty := defaultViewerStyle.Icon
	for _, c := range []struct {
		set   string
		icons []string
		roles []string
	}{
		{"Event", icons.EventKinds(), slices.Sorted(maps.Keys(sty.Event))},
		{"Entity", icons.EntityKeys(), slices.Sorted(maps.Keys(sty.Entity))},
	} {
		if !slices.Equal(c.icons, c.roles) {
			t.Errorf("Icon.%s roles %v do not match icon files %v", c.set, c.roles, c.icons)
		}
	}
	for _, role := range creepIconNames {
		if _, ok := icons.Entity(role.icon); !ok {
			t.Errorf("creep role icon %q has no entities/%s.svg", role.icon, role.icon)
		}
	}
}

// Every icons.Glyph call in the package names a glyph file, so a typo fails
// here instead of panicking when the widget is first built.
func TestGlyphNamesExist(t *testing.T) {
	known := map[string]bool{}
	for _, n := range icons.GlyphNames() {
		known[n] = true
	}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	calls := 0
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Glyph" {
				return true
			}
			if id, ok := sel.X.(*ast.Ident); !ok || id.Name != "icons" {
				return true
			}
			calls++
			lit, ok := call.Args[0].(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				t.Errorf("%s: icons.Glyph takes a string literal, so this test can check it", fset.Position(call.Pos()))
				return true
			}
			name, _ := strconv.Unquote(lit.Value)
			if !known[name] {
				t.Errorf("%s: no glyph %q in internal/ui/icons/glyphs", fset.Position(call.Pos()), name)
			}
			return true
		})
	}
	if calls == 0 {
		t.Fatal("found no icons.Glyph calls")
	}
}

// Every structure type has an icon and its colour.
func TestStructureKindsHaveIcons(t *testing.T) {
	th := viewerTheme().Dark
	for typ := range engine.StructureKinds {
		if spec, ok := entityIcon(th, typ); !ok || spec.color.A == 0 {
			t.Errorf("%s: icon %v, colour %v", typ, ok, spec.color)
		}
	}
}
