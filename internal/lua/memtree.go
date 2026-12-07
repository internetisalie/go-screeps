package lua

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	rt "github.com/internetisalie/golua/runtime"
)

// The Memory tree reads a bot's Memory one table at a time, so a large
// Memory costs only the tables the viewer has open.

const (
	// maxMemoryChildren bounds one table's listing; the rest are counted.
	maxMemoryChildren = 1000
	// memoryPreviewRunes bounds a string value's preview.
	memoryPreviewRunes = 80
)

// MemoryKey is one step of a path into Memory: a string key, or an integer
// key (an array index) when Indexed.
type MemoryKey struct {
	Name    string
	Index   int64
	Indexed bool
}

// MemoryPath leads from Memory to a value. The empty path is Memory itself.
type MemoryPath []MemoryKey

// ID is a string that tells paths apart, for keying them.
func (p MemoryPath) ID() string {
	var b strings.Builder
	for i, k := range p {
		if i > 0 {
			b.WriteByte(0)
		}
		if k.Indexed {
			b.WriteByte(1)
			b.WriteString(strconv.FormatInt(k.Index, 10))
		} else {
			b.WriteByte(2)
			b.WriteString(k.Name)
		}
	}
	return b.String()
}

// String is the path as Lua after "Memory": rooms.W9N7, creeps["a b"], list[2].
func (p MemoryPath) String() string {
	var b strings.Builder
	for _, k := range p {
		switch {
		case k.Indexed:
			fmt.Fprintf(&b, "[%d]", k.Index)
		case luaName(k.Name):
			if b.Len() > 0 {
				b.WriteByte('.')
			}
			b.WriteString(k.Name)
		default:
			fmt.Fprintf(&b, "[%q]", k.Name)
		}
	}
	return b.String()
}

// Lua is the expression for the value: Memory.rooms.W9N7.
func (p MemoryPath) Lua() string {
	s := p.String()
	if s == "" || s[0] == '[' {
		return "Memory" + s
	}
	return "Memory." + s
}

func luaName(s string) bool {
	if s == "" || luaKeywords[s] {
		return false
	}
	for i, r := range s {
		if r != '_' && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (i == 0 || r < '0' || r > '9') {
			return false
		}
	}
	return true
}

var luaKeywords = map[string]bool{
	"and": true, "break": true, "do": true, "else": true, "elseif": true, "end": true, "false": true,
	"for": true, "function": true, "goto": true, "if": true, "in": true, "local": true, "nil": true,
	"not": true, "or": true, "repeat": true, "return": true, "then": true, "true": true, "until": true, "while": true,
}

// ParseMemoryPath reads a path as typed: rooms.W9N7, Memory.rooms.W9N7,
// creeps["a b"], list[2] or list.2. A leading "Memory" is optional. It
// reports false for text it cannot read, such as an unclosed bracket.
func ParseMemoryPath(s string) (MemoryPath, bool) {
	s = strings.TrimSpace(s)
	if rest, ok := strings.CutPrefix(s, "Memory"); ok && (rest == "" || rest[0] == '.' || rest[0] == '[') {
		s = rest
	}
	var p MemoryPath
	for s != "" {
		switch s[0] {
		case '.':
			s = s[1:]
		case '[':
			end := strings.IndexByte(s, ']')
			if end < 0 {
				return nil, false
			}
			k, ok := parseBracketKey(strings.TrimSpace(s[1:end]))
			if !ok {
				return nil, false
			}
			p = append(p, k)
			s = s[end+1:]
			continue
		}
		end := strings.IndexAny(s, ".[")
		if end < 0 {
			end = len(s)
		}
		if name := s[:end]; name != "" {
			p = append(p, MemoryKey{Name: name})
		}
		s = s[end:]
	}
	return p, true
}

// parseBracketKey reads what is between the brackets of a path step: an
// integer index, a Go-quoted string, or a single-quoted string taken
// literally. It reports false for anything else.
func parseBracketKey(inner string) (MemoryKey, bool) {
	if n, err := strconv.ParseInt(inner, 10, 64); err == nil {
		return MemoryKey{Index: n, Indexed: true}, true
	}
	if name, err := strconv.Unquote(inner); err == nil {
		return MemoryKey{Name: name}, true
	}
	if len(inner) >= 2 && inner[0] == '\'' && inner[len(inner)-1] == '\'' {
		return MemoryKey{Name: inner[1 : len(inner)-1]}, true
	}
	return MemoryKey{}, false
}

// MemoryKind is the type of a Memory value.
type MemoryKind uint8

const (
	MemoryTable MemoryKind = iota
	MemoryString
	MemoryNumber
	MemoryBool
	// MemoryOther is a value Memory cannot persist: a function, say.
	MemoryOther
)

// MemoryNode is one entry of a Memory table.
type MemoryNode struct {
	Key  MemoryKey
	Kind MemoryKind
	// Value previews a scalar: strings quoted, numbers as Lua prints them.
	// For MemoryOther it is the Lua type name.
	Value string
	// Count is a table's number of entries, and Array says its keys are
	// 1..Count.
	Count int
	Array bool
}

// MemoryListing is the entries of one Memory table, sorted: integer keys in
// order, then string keys alphabetically. More counts the entries past
// maxMemoryChildren. Found is false when the path does not lead to a table.
type MemoryListing struct {
	Nodes []MemoryNode
	More  int
	Found bool
}

// MemoryView is what the Memory tree shows of a bot: the listing of each
// path asked for, in order, and the number of values in Memory when the bot
// last started a turn (0 before its first).
type MemoryView struct {
	Listings []MemoryListing
	Values   int
}

// ReadMemory lists the tables at paths in username's Memory. Like the
// console it runs between ticks under the step lock.
func (r *LocalRunner) ReadMemory(username string, paths []MemoryPath) (MemoryView, error) {
	if r.lockStep() != nil {
		return MemoryView{}, ErrDebugPaused
	}
	defer r.stepMu.Unlock()
	vm := r.botLocked(username)
	if vm == nil {
		return MemoryView{}, fmt.Errorf("%w: %q", ErrNoSuchBot, username)
	}
	view := MemoryView{Listings: make([]MemoryListing, len(paths)), Values: vm.mem.values}
	root := vm.memoryRoot()
	for i, p := range paths {
		if tbl, ok := memoryLookup(root, p).TryTable(); ok {
			view.Listings[i] = listMemoryTable(tbl)
		}
	}
	return view, nil
}

// MemoryJSON is the value at path in username's Memory as indented JSON, as
// a snapshot would save it.
func (r *LocalRunner) MemoryJSON(username string, path MemoryPath) (string, error) {
	if r.lockStep() != nil {
		return "", ErrDebugPaused
	}
	defer r.stepMu.Unlock()
	vm := r.botLocked(username)
	if vm == nil {
		return "", fmt.Errorf("%w: %q", ErrNoSuchBot, username)
	}
	v := memoryLookup(vm.memoryRoot(), path)
	if v.IsNil() {
		return "", fmt.Errorf("%s is nil", path.Lua())
	}
	nodes := 0
	g, ok := luaValueToGo(v, map[*rt.Table]bool{}, 1, &nodes)
	if !ok {
		return "", fmt.Errorf("%s is a %s, which Memory does not save", path.Lua(), v.TypeName())
	}
	out, err := json.MarshalIndent(g, "", "  ")
	return string(out), err
}

// botLocked finds a bot by name. Callers hold stepMu.
func (r *LocalRunner) botLocked(username string) *BotVM {
	for _, vm := range r.bots {
		if vm != nil && vm.Username == username {
			return vm
		}
	}
	return nil
}

func (vm *BotVM) memoryRoot() rt.Value {
	if vm.R == nil || vm.screepsMod == nil {
		return rt.NilValue
	}
	return tblGet(vm.screepsMod, "Memory")
}

// memoryLookup follows p from v with raw gets. A name that is all digits
// also finds an integer key, so list.2 works as list[2] does.
func memoryLookup(v rt.Value, p MemoryPath) rt.Value {
	for _, k := range p {
		tbl, ok := v.TryTable()
		if !ok {
			return rt.NilValue
		}
		if k.Indexed {
			v = tbl.Get(rt.IntValue(k.Index))
			continue
		}
		v = tbl.Get(rt.StringValue(k.Name))
		if n, err := strconv.ParseInt(k.Name, 10, 64); v.IsNil() && err == nil {
			v = tbl.Get(rt.IntValue(n))
		}
	}
	return v
}

func listMemoryTable(tbl *rt.Table) MemoryListing {
	l := MemoryListing{Found: true}
	for k, v, ok := tbl.Next(rt.NilValue); ok && !k.IsNil(); k, v, ok = tbl.Next(k) {
		key, ok := memoryKeyOf(k)
		if !ok {
			continue
		}
		n := memoryNodeOf(v)
		n.Key = key
		l.Nodes = append(l.Nodes, n)
	}
	sort.Slice(l.Nodes, func(i, j int) bool { return memoryKeyLess(l.Nodes[i].Key, l.Nodes[j].Key) })
	if len(l.Nodes) > maxMemoryChildren {
		l.More = len(l.Nodes) - maxMemoryChildren
		l.Nodes = l.Nodes[:maxMemoryChildren]
	}
	return l
}

func memoryKeyOf(k rt.Value) (MemoryKey, bool) {
	switch k.Type() {
	case rt.StringType:
		return MemoryKey{Name: k.AsString()}, true
	case rt.IntType:
		return MemoryKey{Index: k.AsInt(), Indexed: true}, true
	case rt.FloatType:
		if f := k.AsFloat(); f == math.Trunc(f) && math.Abs(f) < 1<<53 {
			return MemoryKey{Index: int64(f), Indexed: true}, true
		}
	}
	// Other keys (booleans, tables, non-integral numbers) cannot be paths.
	return MemoryKey{}, false
}

func memoryKeyLess(a, b MemoryKey) bool {
	if a.Indexed != b.Indexed {
		return a.Indexed
	}
	if a.Indexed {
		return a.Index < b.Index
	}
	if la, lb := strings.ToLower(a.Name), strings.ToLower(b.Name); la != lb {
		return la < lb
	}
	return a.Name < b.Name
}

func memoryNodeOf(v rt.Value) MemoryNode {
	switch v.Type() {
	case rt.TableType:
		tbl := v.AsTable()
		n := MemoryNode{Kind: MemoryTable, Array: true}
		for k, _, ok := tbl.Next(rt.NilValue); ok && !k.IsNil(); k, _, ok = tbl.Next(k) {
			n.Count++
			if n.Array && (k.Type() != rt.IntType || k.AsInt() < 1) {
				n.Array = false
			}
		}
		n.Array = n.Array && n.Count > 0 && int(tbl.Len()) == n.Count
		return n
	case rt.StringType:
		s := v.AsString()
		if utf8.RuneCountInString(s) > memoryPreviewRunes {
			s = string([]rune(s)[:memoryPreviewRunes]) + "…"
		}
		return MemoryNode{Kind: MemoryString, Value: strconv.Quote(s)}
	case rt.IntType:
		return MemoryNode{Kind: MemoryNumber, Value: strconv.FormatInt(v.AsInt(), 10)}
	case rt.FloatType:
		return MemoryNode{Kind: MemoryNumber, Value: luaFloat(v.AsFloat())}
	case rt.BoolType:
		return MemoryNode{Kind: MemoryBool, Value: strconv.FormatBool(v.AsBool())}
	}
	return MemoryNode{Kind: MemoryOther, Value: v.TypeName()}
}

// luaFloat formats f as Lua's tostring does: %.14g, with ".0" on a whole number.
func luaFloat(f float64) string {
	s := strconv.FormatFloat(f, 'g', 14, 64)
	if !strings.ContainsAny(s, ".eEnN") {
		s += ".0"
	}
	return s
}
