package ui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Keep direct color construction at the theme boundary. Icon files carry no
// colour either (package icons rejects it); their colours are Icon roles.
// Walk subpackages too, so moving a widget doesn't exempt it from the rule.
func TestViewerColorBoundary(t *testing.T) {
	allowed := map[string]bool{"viewer_style.go": true, "body_palette.go": true, "badge_palette.go": true}
	fset := token.NewFileSet()
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || allowed[filepath.ToSlash(path)] {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		pkg := ""
		for _, imp := range f.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			if p == "github.com/bankai-tensei/gowaku/geom" {
				pkg = "geom"
				if imp.Name != nil {
					pkg = imp.Name.Name
				}
				break
			}
		}
		if pkg == "" {
			return nil
		}
		if pkg == "." {
			t.Errorf("%s: use named geom import", path)
			return nil
		}
		checkWidgetColors(t, f, fset, pkg)

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func checkWidgetColors(t *testing.T, f *ast.File, fset *token.FileSet, pkg string) {
	ast.Inspect(f, func(n ast.Node) bool {
		var sel *ast.SelectorExpr
		switch x := n.(type) {
		case *ast.CallExpr:
			sel, _ = x.Fun.(*ast.SelectorExpr)
			if sel != nil && sel.Sel.Name != "Hex" && sel.Sel.Name != "RGBA" {
				return true
			}
		case *ast.CompositeLit:
			if len(x.Elts) == 0 {
				return true
			}
			sel, _ = x.Type.(*ast.SelectorExpr)
			if sel != nil && sel.Sel.Name != "Color" {
				return true
			}
		default:
			return true
		}
		if sel != nil {
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == pkg {
				t.Errorf("%s: choose a semantic theme role instead of constructing a color", fset.Position(sel.Pos()))
			}
		}
		return true
	})
}
