package lua

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"go-screeps/bots/shared"

	rt "github.com/internetisalie/golua/runtime"
)

// LoadFS configures the VM to load scripts from an fs.FS (e.g. embed.FS) under subdir
// and executes main.lua.
func (vm *BotVM) LoadFS(fsys fs.FS, subdir string) error {
	vm.setSource(fsys, strings.Trim(strings.TrimSpace(subdir), "/"), "")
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

	vm.setSource(nil, "", absDir)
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
	// CPU and Wall are what running main.lua took, its requires included; zero when it failed.
	// Wall is a metric only: nothing is stopped by wall-clock time.
	CPU  float64
	Wall time.Duration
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
	st.CPU, st.Wall = vm.lastLoad.CPU, vm.lastLoad.Wall
	vm.noteReload(st)

	vm.logSystem("", fmt.Sprintf("Reloaded scripts (%d files) from %s in %.1f CPU, %s wall",
		len(current), vm.dirPath, st.CPU, st.Wall.Round(time.Millisecond)))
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

// OnBotChunk, when a test sets it, is told of each file of a bot or an NPC script a runtime is
// about to load, for the Lua coverage (internal/luacover). It is nil outside tests.
var OnBotChunk func(r *rt.Runtime, name string, src []byte)

// loadBotChunk compiles a bot's file and loads it into the runtime's global environment.
func loadBotChunk(r *rt.Runtime, name string, src []byte) (*rt.Closure, error) {
	if OnBotChunk != nil {
		OnBotChunk(r, name, src)
	}
	return r.CompileAndLoadLuaChunk(name, src, rt.TableValue(r.GlobalEnv()))
}

func (vm *BotVM) loadMain() error {
	vm.requireCount = 0
	vm.lastLoad = ReloadStatus{}
	data, err := vm.readBotFile("main.lua")
	if err != nil {
		return fmt.Errorf("load main.lua: %w", err)
	}

	clos, err := loadBotChunk(vm.R, "main.lua", data)
	if err != nil {
		return fmt.Errorf("compile main.lua: %w", err)
	}

	var retVal rt.Value
	start := time.Now()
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
	vm.lastLoad.Wall = time.Since(start)
	if ctx != nil {
		vm.lastLoad.CPU = unitsCPU(ctx.UsedResources().Cpu)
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

	data, err := vm.readBotFile(relPath)
	if err != nil {
		return nil, fmt.Errorf("require(%q): %s", modName, err.Error())
	}
	t.RequireSize(uintptr(len(data)))

	clos, err := loadBotChunk(vm.R, relPath, data)
	if err != nil {
		return nil, fmt.Errorf("require(%q): %s", modName, err.Error())
	}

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
	if errors.Is(err, fs.ErrNotExist) && shared.Has(relPath) {
		return fs.ReadFile(shared.Lib, relPath)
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
