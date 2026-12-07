package lua

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"go-screeps/bots/shared"

	"github.com/internetisalie/golua/code"
	rt "github.com/internetisalie/golua/runtime"
)

// LoadFS configures the VM to load scripts from an fs.FS (e.g. embed.FS) under subdir
// and executes main.lua.
func (vm *BotVM) LoadFS(fsys fs.FS, subdir string) error {
	vm.fsys = fsys
	vm.subdir = strings.Trim(strings.TrimSpace(subdir), "/")
	vm.dirPath = ""
	vm.modTimes = nil
	vm.clearUserModules()
	return vm.loadMain()
}

// LoadDir configures the VM to load scripts from a local directory with hot-reload tracking
// and executes main.lua.
func (vm *BotVM) LoadDir(dirPath string) error {
	absDir, err := filepath.Abs(dirPath)
	if err != nil {
		return fmt.Errorf("resolve bot dir %q: %w", dirPath, err)
	}
	info, err := os.Stat(absDir)
	if err != nil {
		return fmt.Errorf("stat bot dir %q: %w", absDir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("bot path %q is not a directory", absDir)
	}
	if realDir, err := filepath.EvalSymlinks(absDir); err == nil {
		absDir = realDir
	}

	mtimes, err := scanDirModTimes(absDir)
	if err != nil {
		return fmt.Errorf("scan bot dir %q: %w", absDir, err)
	}

	vm.fsys = nil
	vm.subdir = ""
	vm.dirPath = absDir
	vm.modTimes = mtimes
	vm.clearUserModules()
	return vm.loadMain()
}

// ReloadStatus is a directory bot's last script reload.
type ReloadStatus struct {
	Tick   int64  // the game tick it ran in
	Files  int    // .lua files found in the directory
	Err    string // why main.lua did not load; empty when it did
	Forced bool   // asked for with Reload rather than seen as a file change
	// Script is the script a ReplaceBotScript put in, by its Label; empty for a reload.
	Script string
}

// CheckReload checks if any .lua file in dirPath has been modified, added, or removed.
// If so, it clears the user module cache and reloads main.lua while preserving Memory.
func (vm *BotVM) CheckReload() (bool, error) { return vm.reload(false) }

// reload reloads main.lua and clears the module cache when a .lua file changed, or always when
// forced, keeping Memory.
func (vm *BotVM) reload(force bool) (bool, error) {
	if vm.dirPath == "" {
		return false, nil
	}
	st := ReloadStatus{Tick: vm.gameTime, Forced: force}
	current, err := scanDirModTimes(vm.dirPath)
	if err != nil {
		st.Err = err.Error()
		vm.noteReload(st)
		return false, err
	}
	if !force && !modTimesChanged(vm.modTimes, current) {
		return false, nil
	}

	vm.modTimes = current
	vm.clearUserModules()
	st.Files = len(current)
	if err := vm.loadMain(); err != nil {
		st.Err = luaErrorText(err)
		vm.noteReload(st)
		return true, err
	}
	vm.noteReload(st)

	vm.logSystem(LogInfo, "", fmt.Sprintf("Reloaded scripts (%d files) from %s", len(current), vm.dirPath))
	return true, nil
}

func (vm *BotVM) noteReload(st ReloadStatus) {
	vm.statsMu.Lock()
	vm.reloaded = &st
	vm.statsMu.Unlock()
}

// Reloads reports whether the bot was loaded from a directory, and so reloads, and its last
// reload, nil before the first.
func (vm *BotVM) Reloads() (bool, *ReloadStatus) {
	vm.statsMu.RLock()
	defer vm.statsMu.RUnlock()
	if vm.reloaded == nil {
		return vm.dirPath != "", nil
	}
	st := *vm.reloaded
	return vm.dirPath != "", &st
}

func (vm *BotVM) loadMain() error {
	vm.requireCount = 0
	vm.precompile()
	clos, _, err := vm.loadChunk("main.lua")
	if err != nil {
		if errors.As(err, new(readError)) {
			return fmt.Errorf("load main.lua: %w", err)
		}
		return fmt.Errorf("compile main.lua: %w", err)
	}

	var retVal rt.Value
	ctx, err := vm.R.MainThread().CallContext(vm.contextDef(vm.loadContextLimits()), func() (perr error) {
		defer recoverGoPanic(vm.Username, &perr, vm.releaseWorld)
		var callErr error
		retVal, callErr = callRoot(vm.R.MainThread(), rt.FunctionValue(clos))
		return callErr
	})
	if err != nil {
		var termErr rt.ContextTerminationError
		if (ctx != nil && ctx.Status() == rt.StatusKilled) || errors.As(err, &termErr) {
			err = fmt.Errorf("%w: %w", context.DeadlineExceeded, err)
		}
		return fmt.Errorf("execute main.lua: %w", err)
	}
	vm.loopFn = extractLoopFn(retVal)
	return nil
}

func extractLoopFn(res rt.Value) rt.Callable {
	if fn, ok := res.TryCallable(); ok {
		return fn
	}
	if tbl, ok := res.TryTable(); ok {
		if fn, ok := tblGet(tbl, "loop").TryCallable(); ok {
			return fn
		}
	}
	return nil
}

func (vm *BotVM) clearUserModules() {
	if vm.R == nil {
		return
	}
	if pkg, ok := vm.R.GlobalEnv().Get(rt.StringValue("package")).TryTable(); ok {
		if loaded, ok := pkg.Get(rt.StringValue("loaded")).TryTable(); ok {
			for modName := range vm.loadedModules {
				if modName == "screeps" {
					continue
				}
				loaded.Set(rt.StringValue(modName), rt.NilValue)
			}
		}
	}
	vm.loadedModules = make(map[string]bool)
}

func (vm *BotVM) luaRequire(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	if err := c.Check1Arg(); err != nil {
		return nil, err
	}
	modName, err := c.StringArg(0)
	if err != nil {
		return nil, err
	}

	// Built-in screeps module is always available and never cleared on hot-reload.
	if modName == "htn" {
		return c.PushingNext1(t.Runtime, rt.TableValue(vm.htnModule())), nil
	}
	if modName == "screeps" && vm.screepsMod != nil {
		return c.PushingNext1(t.Runtime, rt.TableValue(vm.screepsMod)), nil
	}

	loaded := loadedModuleTable(vm)

	// Return cached module if already loaded.
	if loaded != nil {
		existing := loaded.Get(rt.StringValue(modName))
		if rt.Truth(existing) {
			return c.PushingNext1(t.Runtime, existing), nil
		}
	}

	relPath, err := sanitizeModulePath(modName)
	if err != nil {
		return nil, fmt.Errorf("require(%q): %s", modName, err.Error())
	}

	if vm.requireCount >= maxRequiresPerTick {
		return nil, fmt.Errorf("require(%q): too many module loads in one tick", modName)
	}
	vm.requireCount++
	t.RequireCPU(5000)

	clos, size, err := vm.loadChunk(relPath)
	if err != nil {
		return nil, fmt.Errorf("require(%q): %s", modName, err.Error())
	}
	t.RequireSize(uintptr(size))

	res, err := rt.Call1(t, rt.FunctionValue(clos))
	if err != nil {
		return nil, err
	}
	if res.IsNil() {
		res = rt.BoolValue(true)
	}

	if loaded != nil {
		loaded.Set(rt.StringValue(modName), res)
	}
	vm.loadedModules[modName] = true
	return c.PushingNext1(t.Runtime, res), nil
}

// compiled is one bot file compiled ahead of loading, or why it did not compile.
type compiled struct {
	unit *code.Unit
	size int // source bytes
	err  error
}

// readError is a bot file that could not be read, as opposed to one that did
// not compile.
type readError struct{ error }

func (e readError) Unwrap() error { return e.error }

// precompile compiles every .lua file of the bot before main.lua runs, so the
// load limit (loadTimeLimit) measures the bot's own code and not the compiler;
// require then only loads the compiled unit. A file that does not compile
// keeps its error until something requires it.
func (vm *BotVM) precompile() {
	vm.units = make(map[string]compiled)
	var files []string
	switch {
	case vm.dirPath != "":
		for f := range vm.modTimes {
			files = append(files, f)
		}
	case vm.fsys != nil:
		root := vm.subdir
		if root == "" {
			root = "."
		}
		_ = fs.WalkDir(vm.fsys, root, func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(strings.ToLower(d.Name()), ".lua") {
				if vm.subdir != "" {
					p = strings.TrimPrefix(p, vm.subdir+"/")
				}
				files = append(files, p)
			}
			return nil
		})
	}
	if !slices.Contains(files, "hive.lua") {
		files = append(files, "hive.lua") // readBotFile falls back to the shared kernel
	}
	for _, f := range files {
		if c, ok := vm.compile(f); ok {
			vm.units[f] = c
		}
	}
}

// compile reads and compiles one bot file; ok is false when it cannot be read.
func (vm *BotVM) compile(relPath string) (c compiled, ok bool) {
	data, err := vm.readBotFile(relPath)
	if err != nil {
		return compiled{err: readError{err}}, false
	}
	unit, sz, err := vm.R.CompileLuaChunk(relPath, data)
	vm.R.ReleaseMem(sz)
	return compiled{unit: unit, size: len(data), err: err}, true
}

// loadChunk returns the closure that runs relPath and its source size,
// compiled by precompile, or now when precompile did not see the file.
func (vm *BotVM) loadChunk(relPath string) (*rt.Closure, int, error) {
	c, ok := vm.units[relPath]
	if !ok {
		c, _ = vm.compile(relPath)
	}
	if c.err != nil {
		return nil, 0, c.err
	}
	return vm.R.LoadLuaUnit(c.unit, rt.TableValue(vm.R.GlobalEnv())), c.size, nil
}

func loadedModuleTable(vm *BotVM) *rt.Table {
	var loaded *rt.Table
	if pkg, ok := vm.R.GlobalEnv().Get(rt.StringValue("package")).TryTable(); ok {
		loaded, _ = pkg.Get(rt.StringValue("loaded")).TryTable()
	}
	return loaded
}

// sanitizeModulePath converts a Lua module name (e.g. "roles" or "lib.utils") into a safe
// relative .lua file path, rejecting directory traversal or absolute paths.
func sanitizeModulePath(modName string) (string, error) {
	name := strings.TrimSpace(modName)
	if name == "" {
		return "", fmt.Errorf("empty module name")
	}
	if strings.Contains(name, "\\") || strings.HasPrefix(name, "/") || strings.Contains(name, "..") {
		return "", fmt.Errorf("invalid module path %q", modName)
	}

	// Support optional ".lua" suffix; otherwise convert dots to slashes and append ".lua".
	name = strings.TrimSuffix(name, ".lua")
	name = strings.ReplaceAll(name, ".", "/")
	cleaned := path.Clean(name + ".lua")
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return "", fmt.Errorf("invalid module path %q", modName)
	}
	return cleaned, nil
}

func (vm *BotVM) readBotFile(relPath string) ([]byte, error) {
	data, err := vm.readLocalFile(relPath)
	if relPath == "hive.lua" && errors.Is(err, fs.ErrNotExist) {
		return shared.Kernel, nil
	}
	return data, err
}

func (vm *BotVM) readLocalFile(relPath string) ([]byte, error) {
	if vm.fsys != nil {
		full := relPath
		if vm.subdir != "" {
			full = path.Join(vm.subdir, relPath)
		}
		return fs.ReadFile(vm.fsys, full)
	}
	if vm.dirPath != "" {
		full := filepath.Join(vm.dirPath, filepath.FromSlash(relPath))
		// Verify lexical path stays within vm.dirPath.
		rel, err := filepath.Rel(vm.dirPath, full)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
			return nil, fmt.Errorf("access denied outside bot directory")
		}
		// Resolve symlinks on both base directory and target file to block symlink traversal.
		realDir, err := filepath.EvalSymlinks(vm.dirPath)
		if err != nil {
			return nil, fmt.Errorf("resolve bot directory: %w", err)
		}
		realFull, err := filepath.EvalSymlinks(full)
		if err != nil {
			return nil, err
		}
		realRel, err := filepath.Rel(realDir, realFull)
		if err != nil || realRel == ".." || strings.HasPrefix(realRel, ".."+string(filepath.Separator)) || filepath.IsAbs(realRel) {
			return nil, fmt.Errorf("access denied outside bot directory")
		}
		return os.ReadFile(realFull)
	}
	return nil, fmt.Errorf("no bot source configured")
}

func scanDirModTimes(dirPath string) (map[string]time.Time, error) {
	mtimes := make(map[string]time.Time)
	err := filepath.WalkDir(dirPath, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(d.Name()), ".lua") {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dirPath, p)
		if err != nil {
			return err
		}
		mtimes[filepath.ToSlash(rel)] = info.ModTime()
		return nil
	})
	if err != nil {
		return nil, err
	}
	return mtimes, nil
}

func modTimesChanged(prev, curr map[string]time.Time) bool {
	if len(prev) != len(curr) {
		return true
	}
	for k, t := range curr {
		pt, ok := prev[k]
		if !ok || !pt.Equal(t) {
			return true
		}
	}
	return false
}
