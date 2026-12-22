// Package luacover records which lines of the bots' Lua (bots/**/*.lua) run under test, and reports
// them as LCOV. A test package turns it on in its TestMain (Main); make test-unit names the
// directory the lines go to, and cmd/lua-coverage makes the report. No program attaches it.
package luacover

import (
	"bufio"
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"weak"

	rt "github.com/internetisalie/golua/runtime"
)

// DirEnv names the environment variable holding the directory each test process writes its lines
// to. Without it nothing is recorded.
const DirEnv = "LUA_COVERAGE_DIR"

// file is one of the bots' Lua files: hits[n] is 1 once line n has run.
type file struct {
	path string
	hits []atomic.Uint32
}

// Recorder marks the lines that run in the runtimes whose chunks it is told of.
type Recorder struct {
	files map[[sha256.Size]byte]*file // by content: a test may load a file under any name

	mu       sync.Mutex
	runtimes map[weak.Pointer[rt.Runtime]]*lines
}

// NewRecorder is a recorder of the bots' files under root, the repository's directory.
func NewRecorder(root string) (*Recorder, error) {
	paths, err := Files(root)
	if err != nil {
		return nil, err
	}
	rec := &Recorder{files: map[[sha256.Size]byte]*file{}, runtimes: map[weak.Pointer[rt.Runtime]]*lines{}}
	for _, path := range paths {
		src, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			return nil, err
		}
		rec.files[sha256.Sum256(src)] = &file{path: path, hits: make([]atomic.Uint32, strings.Count(string(src), "\n")+2)}
	}
	return rec, nil
}

// Chunk says that r is about to load src as the chunk called name. The lines of a chunk that is
// not one of the bots' files, such as a script a test wrote, are not recorded.
func (rec *Recorder) Chunk(r *rt.Runtime, name string, src []byte) {
	f := rec.files[sha256.Sum256(src)]
	rec.mu.Lock()
	defer rec.mu.Unlock()
	key := weak.Make(r)
	l := rec.runtimes[key]
	if l == nil {
		if f == nil {
			return
		}
		l = &lines{chunks: map[string]*file{}, codes: map[*rt.Code]*file{}}
		rec.runtimes[key] = l
		r.AddDebugger(l, rt.HookFlagLine)
		runtime.AddCleanup(r, rec.forget, key)
	}
	l.chunks[name] = f
}

func (rec *Recorder) forget(key weak.Pointer[rt.Runtime]) {
	rec.mu.Lock()
	defer rec.mu.Unlock()
	delete(rec.runtimes, key)
}

// Write writes a line "path:line" for each line that ran.
func (rec *Recorder) Write(w io.Writer) error {
	out := bufio.NewWriter(w)
	for _, f := range rec.files {
		for n := range f.hits {
			if f.hits[n].Load() != 0 {
				_, _ = fmt.Fprintf(out, "%s:%d\n", f.path, n)
			}
		}
	}
	return out.Flush()
}

// lines is the debugger of one runtime, which golua calls on the one thread that runs it.
type lines struct {
	chunks map[string]*file   // the file loaded under each chunk name; nil for one that is not the bots'
	codes  map[*rt.Code]*file // the file of each function seen
	code   *rt.Code           // the last function, and its file
	file   *file
}

// OnEvent implements rt.Debugger.
func (l *lines) OnEvent(_ *rt.Thread, c rt.Cont, _ rt.DebugEvent, line int32) error {
	lc, ok := c.(*rt.LuaCont)
	if !ok {
		return nil
	}
	if lc.Code != l.code {
		f, seen := l.codes[lc.Code]
		if !seen {
			f = l.chunks[lc.DebugInfo().Source]
			l.codes[lc.Code] = f
		}
		l.code, l.file = lc.Code, f
	}
	if l.file != nil && int(line) < len(l.file.hits) && l.file.hits[line].Load() == 0 {
		l.file.hits[line].Store(1)
	}
	return nil
}

// Main runs a package's tests for its TestMain and returns the exit code. When DirEnv is set, attach
// is given the recorder's Chunk to call for each chunk the tests load, and the lines that ran are
// written to that directory, in a file named after the package that replaces its last run's.
func Main(m *testing.M, attach func(chunk func(r *rt.Runtime, name string, src []byte))) int {
	dir := os.Getenv(DirEnv)
	if dir == "" {
		return m.Run()
	}
	root, pkg, err := moduleRoot()
	if err != nil {
		return failed(err)
	}
	rec, err := NewRecorder(root)
	if err != nil {
		return failed(err)
	}
	attach(rec.Chunk)
	code := m.Run()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return failed(err)
	}
	out, err := os.Create(filepath.Join(dir, "lines-"+strings.ReplaceAll(pkg, "/", "-")+".txt"))
	if err != nil {
		return failed(err)
	}
	if err := rec.Write(out); err != nil {
		return failed(err)
	}
	if err := out.Close(); err != nil {
		return failed(err)
	}
	return code
}

func failed(err error) int {
	fmt.Fprintln(os.Stderr, "luacover:", err)
	return 1
}

// moduleRoot is the directory above the working directory that holds go.mod, and the working
// directory, a test's package, relative to it.
func moduleRoot() (root, pkg string, err error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", "", err
	}
	for dir := wd; ; {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			pkg, err := filepath.Rel(dir, wd)
			return dir, filepath.ToSlash(pkg), err
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", "", fmt.Errorf("no go.mod above the working directory")
		}
		dir = parent
	}
}

// Files lists the bots' Lua files under root, relative to it: all of bots but the scenarios, which
// are tests, and the type definitions, which never run.
func Files(root string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(filepath.Join(root, "bots"), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "scenarios" || d.Name() == "types" {
				return filepath.SkipDir
			}
			return nil
		}
		if filepath.Ext(path) != ".lua" {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		out = append(out, filepath.ToSlash(rel))
		return err
	})
	slices.Sort(out)
	return out, err
}

// Executable lists the lines of a Lua source that have code, as golua compiles it.
func Executable(name string, src []byte) ([]int, error) {
	unit, _, err := rt.New(io.Discard).CompileLuaChunk(name, src)
	if err != nil {
		return nil, err
	}
	var out []int
	for _, n := range unit.Lines {
		if n > 0 {
			out = append(out, int(n))
		}
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}
