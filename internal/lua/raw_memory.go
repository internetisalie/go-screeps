package lua

import (
	"encoding/json"
	"errors"
	"fmt"
	"unicode/utf16"

	rt "github.com/internetisalie/golua/runtime"
)

// RawMemory.get and set (driver runtime.js). The reference keeps Memory as a JSON string,
// parsed on first use in a turn and written back at its end; here Memory is one Lua table
// that lives across turns (engine-parity.md D16). So get encodes the table as it stands,
// changes made earlier in the turn included, where the reference returns the string the turn
// began with; and set must be given a JSON object, which replaces Memory's contents at once,
// as the reference's next parse of the new string would.

// maxRawMemoryLength is the reference's 2 MB limit, counted in UTF-16 units as JS counts
// string length.
const maxRawMemoryLength = 2 * 1024 * 1024

var errRawMemoryNotString = errors.New("raw memory value is not a string")

// rawMemoryGet is RawMemory.get(): Memory as a JSON string.
func (vm *BotVM) rawMemoryGet(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	tbl, _ := tblGet(vm.screepsMod, "Memory").TryTable()
	m := luaTableToMap(tbl)
	b, err := json.Marshal(m)
	if err != nil {
		return nil, fmt.Errorf("RawMemory.get: %w", err)
	}
	t.RequireCPU(uint64(len(b)/8) * chargeMemValue)
	return c.PushingNext1(t.Runtime, rt.StringValue(string(b))), nil
}

// rawMemorySet is RawMemory.set(value).
func (vm *BotVM) rawMemorySet(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	s, ok := argAt(c, 0).TryString()
	if !ok {
		return nil, errRawMemoryNotString
	}
	if jsLength(s) > maxRawMemoryLength {
		return nil, errors.New("raw memory length exceeded 2 MB limit")
	}
	t.RequireCPU(uint64(len(s)/8) * chargeMemValue)
	m := map[string]any{}
	if s != "" { // game.js parses get() || "{}"
		if err := json.Unmarshal([]byte(s), &m); err != nil {
			return nil, fmt.Errorf("RawMemory.set: Memory is a table here, so the value must be a JSON object: %w", err)
		}
	}
	vm.ImportMemory(m)
	return c.Next(), nil
}

// jsLength is a string's length in UTF-16 code units, as JS measures it.
func jsLength(s string) int {
	n := 0
	for _, r := range s {
		n += max(utf16.RuneLen(r), 1)
	}
	return n
}
