package luacover

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	rt "github.com/internetisalie/golua/runtime"
)

const source = `local function sign(n)
    if n < 0 then
        return "minus"
    end

    -- A comment is not code.
    return "plus"
end
return sign(1)
`

// tree is a repository's directory with one bot file and one of each kind that is not counted.
func tree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for path, src := range map[string]string{
		"bots/shared/sign.lua": source, "bots/scenarios/a.lua": "return 1", "bots/types/library/a.lua": "return 2",
	} {
		full := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestFilesLeavesOutScenariosAndTypes(t *testing.T) {
	got, err := Files(tree(t))
	if err != nil || !slices.Equal(got, []string{"bots/shared/sign.lua"}) {
		t.Errorf("Files = %v, %v", got, err)
	}
}

func TestExecutableSkipsBlankAndCommentLines(t *testing.T) {
	got, err := Executable("sign.lua", []byte(source))
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{2, 3, 7, 9} {
		if !slices.Contains(got, n) {
			t.Errorf("line %d is not executable in %v", n, got)
		}
	}
	for _, n := range []int{5, 6} {
		if slices.Contains(got, n) {
			t.Errorf("line %d is executable in %v", n, got)
		}
	}
}

// The lines that ran are recorded under the file's path, whatever name it was loaded by; a script
// that is not one of the bots' files is not, even under a name one had.
func TestRecorderRecordsTheLinesThatRan(t *testing.T) {
	rec, err := NewRecorder(tree(t))
	if err != nil {
		t.Fatal(err)
	}
	run := func(r *rt.Runtime, name, src string) uint64 {
		t.Helper()
		ctx, err := r.MainThread().CallContext(rt.RuntimeContextDef{HardLimits: rt.RuntimeResources{Cpu: 1e6}}, func() error {
			clos, err := r.CompileAndLoadLuaChunk(name, []byte(src), rt.TableValue(r.GlobalEnv()))
			if err != nil {
				return err
			}
			_, err = rt.Call1(r.MainThread(), rt.FunctionValue(clos))
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return ctx.UsedResources().Cpu
	}
	r := rt.New(io.Discard)
	rec.Chunk(r, "any name", []byte(source))
	recorded := run(r, "any name", source)

	other := strings.Repeat("\n", 2) + "local x = 1"
	rec.Chunk(r, "any name", []byte(other))
	run(r, "any name", other)

	var out strings.Builder
	if err := rec.Write(&out); err != nil {
		t.Fatal(err)
	}
	got := strings.Fields(out.String())
	for _, want := range []string{"2", "7", "9"} {
		if !slices.Contains(got, "bots/shared/sign.lua:"+want) {
			t.Errorf("line %s ran and is not in %v", want, got)
		}
	}
	if slices.Contains(got, "bots/shared/sign.lua:3") {
		t.Errorf("line 3 did not run and is in %v", got)
	}
	if plain := run(rt.New(io.Discard), "any name", source); plain != recorded {
		t.Errorf("recording changes the CPU charged: %d, %d without", recorded, plain)
	}
}
