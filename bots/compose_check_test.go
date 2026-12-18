package bots

import (
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go-screeps/bots/shared"
	"go-screeps/internal/engine"
	botlua "go-screeps/internal/lua"
)

// attach loads the composition spec names into a new world, as the viewer and sim-bench do.
func attach(t *testing.T, spec string) error {
	t.Helper()
	w := engine.NewWorld()
	w.GenerateRoom("W1N1", 42)
	runner := botlua.NewLocalRunner(w, "W1N1")
	defer runner.Close()
	fsys, sub, err := Composition(spec)
	if err != nil {
		t.Fatal(err)
	}
	return runner.AttachEmbeddedBot("Mix", "W1N1", fsys, sub)
}

// The stock compositions, modules that stand alone, and every module but raid together load (raid
// and assault are both the offence, providing facts.raiding); a mix missing a module another needs
// a fact or role from, or with two providers of a fact, fails when it loads, naming it.
func TestCompositionsCheckedAtLoad(t *testing.T) {
	all := slices.DeleteFunc(slices.Clone(ModuleOrder), func(m string) bool { return m == "raid" })
	valid := []string{
		"starter", "raider", "merchant", strings.Join(all, "+"),
		"economy+raid+scouting", "defense", "scouting", "market+industry+defense", "defense+scouting+remotes",
	}
	for _, spec := range valid {
		if err := attach(t, spec); err != nil {
			t.Errorf("%s: %v", spec, err)
		}
	}
	invalid := map[string]string{
		"scouting+remotes":                      "module remotes needs threatLevel, which no module in the mix provides",
		"defense+remotes":                       "module remotes needs scout",
		"economy+scouting+assault":              "module assault needs threatLevel",
		"defense+raid+scouting":                 "module raid needs income",
		"economy+raid":                          "module raid needs scout",
		"defense+economy+raid+scouting+assault": "fact raiding is provided by raid and assault",
	}
	for _, spec := range slices.Sorted(maps.Keys(invalid)) {
		err := attach(t, spec)
		if err == nil || !strings.Contains(err.Error(), invalid[spec]) {
			t.Errorf("%s: got %v, want an error with %q", spec, err, invalid[spec])
		}
	}
}

// A custom composition with a broken contract fails in Compose.bot with every problem named.
func TestComposeCheck(t *testing.T) {
	cases := []struct{ name, spec, want string }{
		{"a valid composition", ``, ""},
		{"an unknown arbiter", `spec.arbiter = "auction"`, "arbiter auction is not fixed or scoring"},
		{"a misspelt option", `spec.arbitor = "scoring"`, "the composition has an unknown field arbitor"},
		{"a role without run", `econ.roles.a.run = nil`, "module econ role a has no run"},
		{"a role without priority under the fixed order", `econ.roles.a.priority = nil`, "module econ role a has no priority, which the fixed arbiter needs"},
		{"a role without priority under scoring", `econ.roles.a.priority = nil; spec.arbiter = "scoring"`, ""},
		{"a misspelt role field", `econ.roles.a.prespwan = 50`, "module econ role a has an unknown field prespwan"},
		{"a hook of the wrong type", `econ.wants = 3`, "module econ: wants is a number, want a function"},
		{"a default role nobody owns", `spec.defaultRole = "harvester"`, "default role harvester is owned by no module"},
		{"no default role", `spec.defaultRole = nil`, ""},
		{"a fact nobody provides", `econ.needs = { "threatLevel" }`, "module econ needs threatLevel, which no module in the mix provides"},
		{"a role another module owns", `econ.needs = { "b" }`, ""},
		{"a fact two modules provide", `econ.provides = { "income" }; grow.provides = { "income" }`, "fact income is provided by econ and grow"},
		{"a fact provided", `econ.needs = { "threatLevel" }; grow.provides = { "threatLevel" }`, ""},
		{"a module twice", `spec.modules = { econ, econ }`, "module econ is listed twice"},
		{"a role claimed twice", `grow.roles.a = econ.roles.a`, "role a is claimed by econ and grow"},
		{"no modules", `spec.modules = {}`, "the composition has no modules"},
		{"no newRoom", `spec.newRoom = nil`, "the composition has no newRoom"},
		{"two problems at once", `spec.newRoom = nil; spec.arbiter = "x"`, "arbiter x is not fixed or scoring; the composition has no newRoom"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newTestLuaRuntime(t)
			seedMockScreepsModule(t, r)
			preloadTable(t, r)
			err := doLuaString(r, "compose_check", `
				local Compose = require("compose")
				local function role(p) return { priority = p, body = function() end, run = function() end } end
				local econ = { name = "econ", roles = { a = role(1) }, wants = function() end, helper = 1 }
				local grow = { name = "grow", roles = { b = role(2) } }
				local spec = { modules = { econ, grow }, defaultRole = "a", newRoom = function() end,
					primarySpawn = function() end }
				`+tc.spec+`
				Compose.bot(spec)`)
			switch {
			case tc.want == "" && err != nil:
				t.Fatalf("want no error, got %v", err)
			case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
				t.Fatalf("got %v, want an error with %q", err, tc.want)
			}
		})
	}
}

// Each module's provides are the facts it sets, and its needs are facts it reads or roles a module
// owns.
func TestModuleFactsDeclared(t *testing.T) {
	sets := regexp.MustCompile(`\bfacts\.(\w+) = `)
	reads := regexp.MustCompile(`\bfacts\.(\w+)`)
	listed := regexp.MustCompile(`(?m)^    (provides|needs) = \{([^}]*)\}`)
	quoted := regexp.MustCompile(`"(\w+)"`)
	owned := regexp.MustCompile(`(?m)^        (\w+) = \{`)
	roles := map[string]bool{}
	for _, mod := range Modules() {
		src, err := fs.ReadFile(shared.Lib, "mod/"+mod+".lua")
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range owned.FindAllStringSubmatch(string(src), -1) {
			roles[m[1]] = true
		}
	}
	for _, mod := range Modules() {
		src, err := fs.ReadFile(shared.Lib, "mod/"+mod+".lua")
		if err != nil {
			t.Fatal(err)
		}
		declared := map[string][]string{}
		for _, m := range listed.FindAllStringSubmatch(string(src), -1) {
			for _, q := range quoted.FindAllStringSubmatch(m[2], -1) {
				declared[m[1]] = append(declared[m[1]], q[1])
			}
		}
		var set []string
		for _, m := range sets.FindAllStringSubmatch(string(src), -1) {
			set = append(set, m[1])
		}
		slices.Sort(set)
		set = slices.Compact(set)
		if provides := slices.Sorted(slices.Values(declared["provides"])); !slices.Equal(provides, set) {
			t.Errorf("%s provides %v, but sets %v", mod, provides, set)
		}
		read := map[string]bool{}
		for _, m := range reads.FindAllStringSubmatch(string(src), -1) {
			read[m[1]] = true
		}
		for _, f := range declared["needs"] {
			if !read[f] && !roles[f] {
				t.Errorf("%s needs %s, which is neither a fact it reads nor a role", mod, f)
			}
		}
	}
}
