package lua

import (
	"regexp"
	"strconv"
	"strings"
)

// explanation is a plain-English reading of one kind of error message.
type explanation struct {
	re   *regexp.Regexp
	hint func(m []string) string
}

func fixed(s string) func([]string) string { return func([]string) string { return s } }

// explanations are tried in order; the first match explains the message.
// golua's runtime errors name no variable ("attempt to index a nil value",
// without PUC Lua's "(field 'pos')"), so each hint says what usually causes
// the error and the log shows the line it came from (LogEntry.Source).
var explanations = []explanation{
	{regexp.MustCompile(`attempt to index a nil value`), fixed(
		"Something on this line is nil where a table or game object was expected. Usually it is a creep or " +
			"structure that died or went out of sight since last tick, a Memory field that was never set, or a " +
			"misspelled name. Check it before use: if obj then ... end.")},
	{regexp.MustCompile(`attempt to index a (number|string|boolean|function) value`), func(m []string) string {
		s := "Something on this line is a " + m[1] + ", but it is used like a table: value.field or value[key]."
		if m[1] == "string" {
			s += " An ID is a string: look the object up with Game.getObjectById(id) first."
		}
		return s
	}},
	{regexp.MustCompile(`attempt to call a nil value`), fixed(
		"Something on this line is called as a function but is nil: a misspelled function or method name, " +
			"a function the module does not export, or a method called on an ID string instead of the object. " +
			"Methods are called with a colon: creep:moveTo(target).")},
	{regexp.MustCompile(`attempt to call a (number|string|boolean|table) value`), func(m []string) string {
		return "Something on this line is a " + m[1] + ", but it is called like a function. " +
			"Check for a field and a function with the same name, or a missing operator before a parenthesis."
	}},
	{regexp.MustCompile(`attempt to perform arithmetic on a nil value`), fixed(
		"A number on this line is nil, often a Memory counter that was never set. " +
			"Give it a default: (memory.count or 0) + 1.")},
	{regexp.MustCompile(`attempt to perform arithmetic on a (string|table|boolean) value`), func(m []string) string {
		return "Arithmetic on this line got a " + m[1] + " where it needs a number." +
			map[string]string{
				"string":  " Convert it with tonumber(); join strings with .., not +.",
				"table":   " Use the field that holds the number, such as store.energy.",
				"boolean": "",
			}[m[1]]
	}},
	{regexp.MustCompile(`attempt to concatenate a (nil|table|boolean) value`), func(m []string) string {
		return "A value joined with .. on this line is a " + m[1] + "; only strings and numbers join. " +
			"Wrap it in tostring(...)."
	}},
	{regexp.MustCompile(`attempt to compare`), fixed(
		"<, >, <= and >= compare two numbers or two strings. One side here is something else, " +
			"often nil from a missing field. Check both sides, or give a default with (x or 0).")},
	{regexp.MustCompile(`attempt to get length of a (\w+) value`), func(m []string) string {
		return "# needs a table or a string, but got a " + m[1] + "." +
			map[bool]string{true: " Use (list or {}) when the table may be missing.", false: ""}[m[1] == "nil"]
	}},
	{regexp.MustCompile(`^CPU limit exceeded`), fixed(
		"The turn used its whole CPU allowance and was stopped part way, and this turn's Memory changes " +
			"were thrown away. Common causes: a loop that never ends, a recursive function that never stops, " +
			"or finding paths for every creep every tick. Spread costly work over several ticks, or cache it in Memory.")},
	{regexp.MustCompile(`Go panic in host API`), fixed(
		"This is a bug in go-screeps, not in your bot: a game function crashed. " +
			"Copy the error and report it; the bot runs again next tick.")},
	{regexp.MustCompile(`^table: 0x[0-9a-f]+$`), fixed(
		"error() was called with a table, which has no message to show. " +
			"Pass a string: error(\"what went wrong\").")},
	{regexp.MustCompile(`require\("([^"]+)"\): .*(?:does not exist|no such file)`), func(m []string) string {
		return "No module " + m[1] + " in the bot's directory. require(\"" + m[1] + "\") reads " +
			strings.ReplaceAll(m[1], ".", "/") + ".lua: dots in a module name are folders."
	}},
	{regexp.MustCompile(`expected 'end' near <eof>`), fixed(
		"A function, if, for, while or do block has no end. Lua notices only at the end of the file; " +
			"the missing end is earlier, after the last block that should close.")},
	{regexp.MustCompile(`illegal character near '!'`), fixed(
		"Lua writes \"not equal\" as ~= and \"not\" as not, not != or !.")},
	{regexp.MustCompile(`expected '=' near '[-+*/]'`), fixed(
		"Lua has no +=, -=, *=, /= or ++. Write x = x + 1.")},
	{regexp.MustCompile(`unexpected symbol near|expected .* near`), fixed(
		"Lua could not read this line: a typo, an unclosed bracket or string, or a missing then, do or end.")},
}

// ExplainError says in plain English what an error message usually means and
// what to do about it, or returns "" when it is not one it knows.
func ExplainError(msg string) string {
	for _, e := range explanations {
		if m := e.re.FindStringSubmatch(msg); m != nil {
			return e.hint(m)
		}
	}
	return ""
}

// sourceRefRE finds the first file:line in an error message or trace frame.
var sourceRefRE = regexp.MustCompile(`([\w./-]+\.lua):(\d+)`)

// sourceLine is the trimmed text of the line an error names, with its
// file:line, as "main.lua:12: local x = c.pos", or "" when the error names no
// line of the bot's own files. It tries the message, then the innermost frame
// in a Lua file: error() and other builtins add a "[Go]" frame above it.
func (vm *BotVM) sourceLine(msg string, trace []string) string {
	refs := []string{msg}
	for _, frame := range trace {
		if sourceRefRE.MatchString(frame) {
			refs = append(refs, frame)
			break
		}
	}
	for _, ref := range refs {
		m := sourceRefRE.FindStringSubmatch(ref)
		if m == nil {
			continue
		}
		data, err := vm.readLocalFile(m[1])
		if err != nil {
			continue
		}
		n, _ := strconv.Atoi(m[2])
		lines := strings.Split(string(data), "\n")
		if n < 1 || n > len(lines) {
			continue
		}
		if text := strings.TrimSpace(lines[n-1]); text != "" {
			return m[1] + ":" + m[2] + ": " + text
		}
	}
	return ""
}
