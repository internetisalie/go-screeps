// Command lua-coverage reports the Lua line coverage the tests recorded (internal/luacover): it
// joins the files in DIR, writes an LCOV report to FILE and prints a line a file and the total. A
// file no test loaded counts at 0%. Run it from the repository's directory.
package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"go-screeps/internal/luacover"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: lua-coverage DIR FILE")
		os.Exit(2)
	}
	if err := run(".", os.Args[1], os.Args[2], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "lua-coverage:", err)
		os.Exit(1)
	}
}

func run(root, dir, report string, stdout io.Writer) error {
	ran, err := readLines(dir)
	if err != nil {
		return err
	}
	files, err := luacover.Files(root)
	if err != nil {
		return err
	}
	var lcov, table strings.Builder
	hit, total := 0, 0
	for _, path := range files {
		src, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			return err
		}
		lines, err := luacover.Executable(path, src)
		if err != nil {
			return err
		}
		n := 0
		fmt.Fprintf(&lcov, "SF:%s\n", path)
		for _, line := range lines {
			count := 0
			if ran[path+":"+strconv.Itoa(line)] {
				count = 1
			}
			n += count
			fmt.Fprintf(&lcov, "DA:%d,%d\n", line, count)
		}
		fmt.Fprintf(&lcov, "LF:%d\nLH:%d\nend_of_record\n", len(lines), n)
		fmt.Fprintf(&table, "%s %s\n", path, percent(n, len(lines)))
		hit, total = hit+n, total+len(lines)
	}
	fmt.Fprintf(&table, "total Lua %s\n", percent(hit, total))
	if err := os.WriteFile(report, []byte(lcov.String()), 0o644); err != nil {
		return err
	}
	_, err = io.WriteString(stdout, table.String())
	return err
}

func percent(n, of int) string {
	if of == 0 {
		return "no code"
	}
	return fmt.Sprintf("%.1f%%", 100*float64(n)/float64(of))
}

// readLines is the "path:line" lines of every file in dir.
func readLines(dir string) (map[string]bool, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "lines-*.txt"))
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no recorded lines in %s: run make test-unit first", dir)
	}
	ran := map[string]bool{}
	for _, path := range paths {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		in := bufio.NewScanner(f)
		for in.Scan() {
			ran[in.Text()] = true
		}
		err = in.Err()
		_ = f.Close()
		if err != nil {
			return nil, err
		}
	}
	return ran, nil
}
