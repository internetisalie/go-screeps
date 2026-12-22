// Command type-spacing checks spacing between independent Go type declarations.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	write := flag.Bool("w", false, "insert missing blank lines")
	flag.Parse()
	failed := false
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if skipDirectory(path, entry) {
			return filepath.SkipDir
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		set := token.NewFileSet()
		file, err := parser.ParseFile(set, path, src, parser.ParseComments)
		if err != nil {
			return err
		}
		offsets := spacingOffsets(src, set, file, *write)
		if len(offsets) > 0 && !*write {
			failed = true
			for _, off := range offsets {
				fmt.Printf("%s:%d: no blank line before the type declaration\n", path, 1+bytes.Count(src[:off], []byte("\n")))
			}
		}

		if *write && len(offsets) > 0 {
			var out bytes.Buffer
			last := 0
			for _, off := range offsets {
				out.Write(src[last:off])
				out.WriteByte('\n')
				last = off
			}
			out.Write(src[last:])
			return os.WriteFile(path, out.Bytes(), 0o644)
		}
		return nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		failed = true
	}
	if failed {
		os.Exit(1)
	}
}

func spacingOffsets(src []byte, set *token.FileSet, file *ast.File, write bool) []int {
	if ast.IsGenerated(file) {
		return nil
	}
	var offsets []int
	for i := 1; i < len(file.Decls); i++ {
		prev, a := file.Decls[i-1].(*ast.GenDecl)
		next, b := file.Decls[i].(*ast.GenDecl)
		if !a || !b || prev.Tok != token.TYPE || next.Tok != token.TYPE {
			continue
		}
		pos := func(p token.Pos) token.Position { return set.PositionFor(p, false) }
		if pos(prev.Pos()).Line == pos(prev.End()).Line && pos(next.Pos()).Line == pos(next.End()).Line {
			continue
		}
		start := next.Pos()
		if next.Doc != nil {
			start = next.Doc.Pos()
		}
		if pos(start).Line != pos(prev.End()).Line+1 {
			continue
		}
		offsets = append(offsets, bytes.LastIndexByte(src[:pos(start).Offset], '\n')+1)
		if !write {
			fmt.Fprintf(os.Stderr, "%s: separate multiline type declarations with a blank line\n", pos(start))
		}
	}
	return offsets
}

func skipDirectory(path string, entry fs.DirEntry) bool {
	return entry.IsDir() && path != "." && (strings.HasPrefix(entry.Name(), ".") || entry.Name() == "vendor")
}
