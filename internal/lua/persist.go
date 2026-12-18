package lua

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"go-screeps/internal/engine"

	rt "github.com/internetisalie/golua/runtime"
)

const (
	maxPersistDepth = 64
	maxPersistNodes = 50000
)

// ViewerState captures the interactive viewer's camera and execution settings
// so restarts resume at the exact same room, angle, zoom, speed, and pause state.
type ViewerState struct {
	Bookmarks   []string `json:"bookmarks,omitempty"`
	Room        string   `json:"room,omitempty"`
	PanX        float32  `json:"panX"`
	PanY        float32  `json:"panY"`
	Zoom        float32  `json:"zoom"`
	Yaw         float32  `json:"yaw"`
	SpeedIdx    int      `json:"speedIdx"`
	Paused      bool     `json:"paused"`
	ShowVisuals bool     `json:"showVisuals"`
	// ShowTraffic and ShowPings are the Traffic and Event Pings layers; TrafficTicks is
	// the window Traffic counts over (0 is the default).
	ShowTraffic  bool `json:"showTraffic,omitempty"`
	TrafficTicks int  `json:"trafficTicks,omitempty"`
	ShowPings    bool `json:"showPings,omitempty"`
	// ShowEnergy is the Energy layer; EnergyTicks is the window its ledger
	// and arrows sum over (0 is the default).
	ShowEnergy  bool `json:"showEnergy,omitempty"`
	EnergyTicks int  `json:"energyTicks,omitempty"`
	// EnergyResource is the resource the layer shows, "" for energy.
	EnergyResource string `json:"energyResource,omitempty"`
	// ShowLabs is the Labs layer.
	ShowLabs bool `json:"showLabs,omitempty"`
	// ShowFactory is the Factory layer.
	ShowFactory bool `json:"showFactory,omitempty"`
	// ShowReach is the Reach layer.
	ShowReach bool `json:"showReach,omitempty"`
	// ShowShipments is the Shipments layer: terminal transfers on the minimap.
	ShowShipments bool `json:"showShipments,omitempty"`
	// OpenCard is the layer card open in the World page's right column.
	OpenCard string `json:"openCard,omitempty"`
	// Document is where the world was opened from or last saved to, so a restart keeps its title.
	Document *WorldDocument `json:"document,omitempty"`
}

// WorldDocument is where a world was opened from or last saved to: a snapshot slot, or a file
// that Load file… opened, or neither for a world never saved.
type WorldDocument struct {
	Slot string `json:"slot,omitempty"`
	File string `json:"file,omitempty"`
	// Name is the world's title: the snapshot's name, or the file's base name.
	Name string `json:"name,omitempty"`
	// SavedTick is the tick the world was opened or last saved at.
	SavedTick int64 `json:"savedTick"`
	// Suggested is the name Save As offers a world never saved: how it started.
	Suggested string `json:"suggested,omitempty"`
	// Untitled names the checkpoints of a world never saved (HistoryID).
	Untitled string `json:"untitled,omitempty"`
	// WentBack is whether the world went back to a checkpoint since it was saved, so it differs
	// from its save whatever its tick.
	WentBack bool `json:"wentBack,omitempty"`
}

// SaveFile is the complete persisted snapshot of the simulation World, bot Lua Memory tables,
// and optional viewer execution/camera state.
type SaveFile struct {
	Snapshot *SnapshotInfo             `json:"snapshot,omitempty"`
	World    engine.WorldState         `json:"world"`
	Memories map[string]map[string]any `json:"memories"`
	// Buckets holds each bot's Game.cpu.bucket. A bot missing here starts full.
	Buckets map[string]float64 `json:"cpuBuckets,omitempty"`
	Viewer  *ViewerState       `json:"viewer,omitempty"`
	// Bots are the bots and their scripts, empty for a world without bots and nil in a save made
	// before bots could change.
	Bots []SavedBot `json:"bots"`
	// Lineage are the checkpoints the world came from, the latest first (LocalRunner.Lineage).
	Lineage []string `json:"lineage,omitempty"`
}

// luaValueToGo converts a Lua value to a JSON-safe Go value.
// Unsupported types (functions, userdata, threads, NaN/Inf) return (nil, false).
func luaValueToGo(v rt.Value, visited map[*rt.Table]bool, depth int, nodes *int) (any, bool) {
	if v.IsNil() || depth > maxPersistDepth || *nodes >= maxPersistNodes {
		return nil, false
	}
	*nodes++
	switch v.Type() {
	case rt.NilType:
		return nil, false
	case rt.BoolType:
		return v.AsBool(), true
	case rt.IntType:
		return v.AsInt(), true
	case rt.FloatType:
		f := v.AsFloat()
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, false
		}
		return f, true
	case rt.StringType:
		return v.AsString(), true
	case rt.TableType:
		tbl := v.AsTable()
		if visited[tbl] {
			return nil, false
		}
		return luaTableToGo(tbl, visited, depth+1, nodes), true
	default:
		// Functions, userdata, threads are skipped cleanly.
		return nil, false
	}
}

// luaTableToGo converts a Lua table to either []any (if it is a contiguous 1..N array)
// or map[string]any (for associative tables or empty tables).
func luaTableToGo(tbl *rt.Table, visited map[*rt.Table]bool, depth int, nodes *int) any {
	if tbl == nil || depth > maxPersistDepth || *nodes >= maxPersistNodes {
		return map[string]any{}
	}
	visited[tbl] = true
	defer delete(visited, tbl)

	entries, allIntKeys, maxIdx := readPersistEntries(tbl, visited, depth, nodes)

	if len(entries) > 0 && allIntKeys && maxIdx == len(entries) {
		arr := make([]any, len(entries))
		valid := true
		seen := make([]bool, len(entries))
		for _, e := range entries {
			var idx int
			if e.key.Type() == rt.IntType {
				idx = int(e.key.AsInt()) - 1
			} else {
				idx = int(e.key.AsFloat()) - 1
			}
			if idx < 0 || idx >= len(arr) || seen[idx] {
				valid = false
				break
			}
			seen[idx] = true
			arr[idx] = e.val
		}
		if valid {
			return arr
		}
	}

	m := make(map[string]any, len(entries))
	for _, e := range entries {
		keyStr, ok := luaKeyToString(e.key)
		if !ok {
			continue
		}
		m[keyStr] = e.val
	}
	return m
}

func luaKeyToString(k rt.Value) (string, bool) {
	switch k.Type() {
	case rt.StringType:
		return k.AsString(), true
	case rt.IntType:
		return strconv.FormatInt(k.AsInt(), 10), true
	case rt.FloatType:
		f := k.AsFloat()
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return "", false
		}
		return strconv.FormatFloat(f, 'f', -1, 64), true
	case rt.BoolType:
		if k.AsBool() {
			return "true", true
		}
		return "false", true
	default:
		return "", false
	}
}

// luaTableToMap converts a top-level Lua table (such as Memory) to map[string]any.
func luaTableToMap(tbl *rt.Table) map[string]any {
	out := make(map[string]any)
	if tbl == nil {
		return out
	}
	visited := map[*rt.Table]bool{tbl: true}
	nodes := 0
	for k, v, ok := tbl.Next(rt.NilValue); ok && !k.IsNil(); k, v, ok = tbl.Next(k) {
		if nodes >= maxPersistNodes {
			break
		}
		keyStr, okKey := luaKeyToString(k)
		if !okKey {
			continue
		}
		gv, okVal := luaValueToGo(v, visited, 1, &nodes)
		if !okVal {
			continue
		}
		out[keyStr] = gv
	}
	return out
}

// floatToLuaValue preserves integer-valued JSON numbers as Lua 5.4 integers.
func floatToLuaValue(f float64) rt.Value {
	if !math.IsNaN(f) && !math.IsInf(f, 0) && f == math.Trunc(f) && f >= -9007199254740992 && f <= 9007199254740992 {
		return rt.IntValue(int64(f))
	}
	return rt.FloatValue(f)
}

// goValueToLua converts a JSON-decoded Go value into a Lua value.
func goValueToLua(v any) rt.Value {
	if v == nil {
		return rt.NilValue
	}
	switch val := v.(type) {
	case bool:
		return rt.BoolValue(val)
	case string:
		return rt.StringValue(val)
	case float64:
		return floatToLuaValue(val)
	case float32:
		return floatToLuaValue(float64(val))
	case int:
		return rt.IntValue(int64(val))
	case int64:
		return rt.IntValue(val)
	case int32:
		return rt.IntValue(int64(val))
	case uint:
		return rt.IntValue(int64(val))
	case uint64:
		return rt.IntValue(int64(val))
	case json.Number:
		return jsonNumberToLua(val)

	case []any:
		tbl := rt.NewTable()
		for i, item := range val {
			tbl.Set(rt.IntValue(int64(i+1)), goValueToLua(item))
		}
		return rt.TableValue(tbl)
	case map[string]any:
		return rt.TableValue(goMapToLuaTable(val))
	default:
		return rt.NilValue
	}
}

// goMapToLuaTable converts a Go map[string]any into a Lua table.
func goMapToLuaTable(m map[string]any) *rt.Table {
	tbl := rt.NewTable()
	for k, v := range m {
		lv := goValueToLua(v)
		if !lv.IsNil() {
			tbl.Set(rt.StringValue(k), lv)
		}
	}
	return tbl
}

// ExportMemory converts the bot VM's screeps.Memory table into a JSON-serializable map.
func (vm *BotVM) ExportMemory() map[string]any {
	if vm == nil || vm.R == nil || vm.screepsMod == nil {
		return map[string]any{}
	}
	memVal := tblGet(vm.screepsMod, "Memory")
	tbl, ok := memVal.TryTable()
	if !ok {
		return map[string]any{}
	}
	return luaTableToMap(tbl)
}

// MemorySize is the size of the bot's Memory as a save file holds it: compact JSON, in bytes.
func (vm *BotVM) MemorySize() int {
	data, err := json.Marshal(vm.ExportMemory())
	if err != nil {
		return 0
	}
	return len(data)
}

// ImportMemory populates the bot VM's existing screeps.Memory table in-place with data from mem,
// keeping any Lua references captured from require("screeps").Memory synchronized.
func (vm *BotVM) ImportMemory(mem map[string]any) {
	if vm == nil || vm.R == nil || vm.screepsMod == nil {
		return
	}
	tbl, ok := tblGet(vm.screepsMod, "Memory").TryTable()
	if !ok {
		tbl = rt.NewTable()
		tblSet(vm.screepsMod, "Memory", rt.TableValue(tbl))
	} else {
		var keys []rt.Value
		for k, _, nextOk := tbl.Next(rt.NilValue); nextOk && !k.IsNil(); k, _, nextOk = tbl.Next(k) {
			keys = append(keys, k)
		}
		for _, k := range keys {
			tbl.Set(k, rt.NilValue)
		}
	}
	for k, v := range mem {
		lv := goValueToLua(v)
		if !lv.IsNil() {
			tbl.Set(rt.StringValue(k), lv)
		}
	}
	if tbl.Get(rt.StringValue("creeps")).IsNil() {
		tbl.Set(rt.StringValue("creeps"), rt.TableValue(rt.NewTable()))
	}
	if tbl.Get(rt.StringValue("rooms")).IsNil() {
		tbl.Set(rt.StringValue("rooms"), rt.TableValue(rt.NewTable()))
	}
}

// SetStatePath configures the file path for automatic periodic saves and shutdown save.
// If saveEvery > 0, StepTick automatically saves whenever world.GameTime % saveEvery == 0.
func (r *LocalRunner) SetStatePath(path string, saveEvery int) {
	r.stateMu.Lock()
	r.savePath = path
	r.saveEvery = saveEvery
	r.stateMu.Unlock()
}

// SetViewerState stores the latest viewer camera & execution settings to include in saves.
func (r *LocalRunner) SetViewerState(vs ViewerState) {
	cp := vs
	cp.Bookmarks = slices.Clone(vs.Bookmarks)
	r.stateMu.Lock()
	r.viewerState = &cp
	r.stateMu.Unlock()
}

// SaveState atomically writes the World state and all bot Lua Memory tables to path.
func (r *LocalRunner) SaveState(path string) error {
	if err := r.lockStep(); err != nil {
		return err
	}
	defer r.stepMu.Unlock()
	return r.saveStateLocked(path)
}

// saveStateLocked writes the World state and bot memories; caller must hold r.stepMu.
func (r *LocalRunner) saveStateLocked(path string) error {
	if path == "" {
		return fmt.Errorf("save state: empty path")
	}
	return writeSaveFile(path, r.captureStateLocked())
}

func (r *LocalRunner) captureStateLocked() SaveFile {
	memories := make(map[string]map[string]any, len(r.bots))
	buckets := make(map[string]float64, len(r.bots))
	for _, vm := range r.bots {
		if vm != nil && vm.R != nil {
			memories[vm.Username] = vm.ExportMemory()
			buckets[vm.Username] = vm.Bucket
		}
	}

	r.stateMu.RLock()
	var vs *ViewerState
	if r.viewerState != nil {
		cp := *r.viewerState
		vs = &cp
	}
	r.stateMu.RUnlock()

	sf := SaveFile{
		World:    r.world.ExportState(),
		Memories: memories,
		Buckets:  buckets,
		Viewer:   vs,
		Bots:     r.savedBotsLocked(),
		Lineage:  r.Lineage(),
	}
	r.addHeldLocked(&sf)
	return sf
}

func writeSaveFile(path string, sf SaveFile) error {
	data, err := json.Marshal(sf)
	if err != nil {
		return fmt.Errorf("marshal save state: %w", err)
	}

	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create save directory %q: %w", dir, err)
		}
	}

	tmpFile, err := os.CreateTemp(dir, ".world_state-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp save file in %q: %w", dir, err)
	}
	tmpPath := tmpFile.Name()
	cleanupTmp := func() {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
	}
	if _, err := tmpFile.Write(data); err != nil {
		cleanupTmp()
		return fmt.Errorf("write temp save file %q: %w", tmpPath, err)
	}
	if err := tmpFile.Sync(); err != nil {
		cleanupTmp()
		return fmt.Errorf("sync temp save file %q: %w", tmpPath, err)
	}
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close temp save file %q: %w", tmpPath, err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("rename temp save file to %q: %w", path, err)
	}
	return nil
}

// LoadSaveFile reads and unmarshals a persisted SaveFile from path.
func LoadSaveFile(path string) (*SaveFile, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read save file %q: %w", path, err)
	}
	var sf SaveFile
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&sf); err != nil {
		return nil, fmt.Errorf("unmarshal save file %q: %w", path, err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("unexpected trailing data in %q", path)
	}
	return &sf, nil
}

// ApplySavedBots restores each registered bot's Memory and CPU bucket from sf, and holds what sf
// keeps for the bots it names that are not running (their scripts did not load), writing it into
// every later save until a bot of that name is registered (HeldBots).
func (r *LocalRunner) ApplySavedBots(sf *SaveFile) {
	r.stepMu.Lock()
	defer r.stepMu.Unlock()
	defer r.holdSavedLocked(sf)
	r.SetLineage(sf.Lineage)
	for _, vm := range r.bots {
		if vm == nil {
			continue
		}
		if mem, ok := sf.Memories[vm.Username]; ok {
			vm.ImportMemory(mem)
		}
		if b, ok := sf.Buckets[vm.Username]; ok {
			vm.Bucket = b
		}
	}
}

// ApplyBotMemory imports mem into the registered BotVM matching username.
func (r *LocalRunner) ApplyBotMemory(username string, mem map[string]any) {
	r.stepMu.Lock()
	defer r.stepMu.Unlock()
	for _, vm := range r.bots {
		if vm != nil && vm.Username == username {
			vm.ImportMemory(mem)
			return
		}
	}
}

func readPersistEntries(tbl *rt.Table, visited map[*rt.Table]bool, depth int, nodes *int) ([]persistEntry, bool, int) {
	var entries []persistEntry
	allIntKeys := true
	maxIdx := 0

	for k, v, ok := tbl.Next(rt.NilValue); ok && !k.IsNil(); k, v, ok = tbl.Next(k) {
		if *nodes >= maxPersistNodes {
			break
		}
		gv, valid := luaValueToGo(v, visited, depth, nodes)
		if !valid {
			continue
		}
		if i, ok := persistArrayIndex(k); ok {
			maxIdx = max(maxIdx, i)
		} else {
			allIntKeys = false
		}

		entries = append(entries, persistEntry{key: k, val: gv})
	}
	return entries, allIntKeys, maxIdx
}

func jsonNumberToLua(val json.Number) rt.Value {
	if i, err := val.Int64(); err == nil {
		return rt.IntValue(i)
	}
	if f, err := val.Float64(); err == nil {
		return floatToLuaValue(f)
	}
	return rt.StringValue(val.String())
}

type persistEntry struct {
	key rt.Value
	val any
}

func persistArrayIndex(k rt.Value) (int, bool) {
	switch k.Type() {
	case rt.IntType:
		n := k.AsInt()
		return int(n), n >= 1 && n <= math.MaxInt32
	case rt.FloatType:
		f := k.AsFloat()
		return int(f), f >= 1 && f == math.Trunc(f) && f <= math.MaxInt32
	}
	return 0, false
}
