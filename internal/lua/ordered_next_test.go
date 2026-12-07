package lua

import (
	"testing"

	rt "github.com/internetisalie/golua/runtime"
)

// orderedPrelude defines helpers for the ordered next/pairs tests.
const orderedPrelude = `
local function keystr(k)
    if type(k) == "string" then return k end
    return tostring(k)
end
function viaPairs(t)
    local out = {}
    for k in pairs(t) do out[#out + 1] = keystr(k) end
    return table.concat(out, ",")
end
function viaNext(t)
    local out = {}
    local k = next(t)
    while k ~= nil do
        out[#out + 1] = keystr(k)
        k = next(t, k)
    end
    return table.concat(out, ",")
end
function check(got, want)
    assert(got == want, "got " .. got .. ", want " .. want)
end
`

func runOrdered(t *testing.T, src string) {
	t.Helper()
	vm := NewBotVM("Ordered", "u1")
	defer vm.Close()
	if err := vm.DoString(orderedPrelude + src); err != nil {
		t.Fatal(err)
	}
}

func TestOrderedNextOrder(t *testing.T) {
	runOrdered(t, `
local t = {
    ["a_key_longer_than_8_bytes"] = 1, zeta = 1, alpha = 1, b = 1, [""] = 1,
    [10] = 1, [2] = 1, [-1] = 1, [2.5] = 1, [1e300] = 1,
    [true] = 1, [false] = 1,
}
local want = "-1,2,2.5,10,1e+300,,a_key_longer_than_8_bytes,alpha,b,zeta,false,true"
check(viaPairs(t), want)
check(viaNext(t), want)
check(viaPairs({}), "")
assert(next({}) == nil)
assert(next({x = 5, [3] = 4}) == 3)
local k, v = next({x = 5})
assert(k == "x" and v == 5)
`)
}

// Many long string keys: before ordering, their order changed with each
// process because golua hashes them with Go's per-process seed.
func TestOrderedNextLongStrings(t *testing.T) {
	runOrdered(t, `
local t, keys = {}, {}
for i = 200, 1, -1 do
    local k = string.format("creep_harvester_%03d", i)
    t[k] = i
end
for i = 1, 200 do keys[i] = string.format("creep_harvester_%03d", i) end
check(viaPairs(t), table.concat(keys, ","))
check(viaNext(t), table.concat(keys, ","))
`)
}

func TestOrderedNextMutation(t *testing.T) {
	runOrdered(t, `
-- Clearing fields during a traversal is allowed and skips them.
local t = {a = 1, b = 2, c = 3, d = 4, e = 5}
local seen = {}
for k in pairs(t) do
    seen[#seen + 1] = k
    if k == "a" then t.c = nil end
    t[k] = nil
end
check(table.concat(seen, ","), "a,b,d,e")
assert(next(t) == nil)

-- Values are read live, not from the snapshot.
local u = {x = 1, y = 2}
for k in pairs(u) do
    if k == "x" then u.y = 20 end
end
local _, vy = next(u, "x")
assert(vy == 20)

-- Nested traversals of the same table.
local n = {p = 1, q = 2, r = 3}
local pairsSeen = {}
for a in pairs(n) do
    for b in pairs(n) do pairsSeen[#pairsSeen + 1] = a .. b end
end
check(table.concat(pairsSeen, ","), "pp,pq,pr,qp,qq,qr,rp,rq,rr")

-- next from a key removed outside any traversal continues where it sorted.
local m = {a = 1, b = 2, c = 3}
m.b = nil
assert(next(m, "a") == "c")

-- A key that was never in the table is an error, as in Lua.
assert(not pcall(next, {a = 1}, {}))
`)
}

func TestOrderedNextTableKeys(t *testing.T) {
	runOrdered(t, `
local k1, k2 = {}, {}
local t = {[k1] = 1, [k2] = 2, z = 3, [1] = 4}
local count, last = 0, nil
for k, v in pairs(t) do
    count = count + 1
    if count == 1 then assert(k == 1) end
    if count == 2 then assert(k == "z") end
    if count > 2 then assert(type(k) == "table") end
    last = k
end
assert(count == 4)
assert(next(t, last) == nil)
local first = next(t)
assert(first == 1)
`)
}

func TestOrderedPairsMetamethod(t *testing.T) {
	runOrdered(t, `
local proxy = setmetatable({}, {__pairs = function(self)
    local done = false
    return function()
        if done then return nil end
        done = true
        return "only", 1
    end, self, nil
end})
check(viaPairs(proxy), "only")
`)
}

func TestOrderedNextChargesCPU(t *testing.T) {
	vm := NewBotVM("Ordered", "u1")
	defer vm.Close()
	if err := vm.DoString(`big = {} for i = 1, 5000 do big["key_" .. i] = i end`); err != nil {
		t.Fatal(err)
	}
	th := vm.R.MainThread()
	measure := func(src string) uint64 {
		t.Helper()
		clos, err := vm.R.CompileAndLoadLuaChunk("<measure>", []byte(src), rt.TableValue(vm.R.GlobalEnv()))
		if err != nil {
			t.Fatal(err)
		}
		ctx, err := th.CallContext(vm.contextDef(1<<40, 60_000), func() error {
			_, callErr := callRoot(th, rt.FunctionValue(clos))
			return callErr
		})
		if err != nil {
			t.Fatal(err)
		}
		return ctx.UsedResources().Cpu
	}
	base := measure(`local n = 0 for i = 1, 5000 do n = n + 1 end`)
	sorted := measure(`local n = 0 for k in pairs(big) do n = n + 1 end`)
	// 5000 keys, ~12 levels of sort: about 65k units beyond the loop.
	if sorted < base+50_000 {
		t.Fatalf("pairs over 5000 keys charged %d units, loop alone %d: sort not charged", sorted, base)
	}
}
