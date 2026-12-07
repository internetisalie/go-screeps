package lua

import (
	"cmp"
	"errors"
	"slices"
	"unsafe"

	rt "github.com/internetisalie/golua/runtime"
)

// Sandboxed next and pairs visit keys in a fixed order, so a replay of the same
// ticks issues the same intents in the same order. golua's own traversal
// follows its hash table, and string keys of 8 bytes or more hash with Go's
// per-process random seed: the order changed with every process.
//
// The order is: numbers ascending (integers and floats compared by value), then
// strings by byte order, then false, true, then every other key (tables,
// functions, userdata) in the table's own order. Those last still hash by
// address, so their order is not reproducible across processes. JavaScript
// visits integer keys ascending and then strings in insertion order; Lua tables
// do not record insertion order, so sorted is the nearest reproducible choice.
//
// A traversal sorts the keys once and walks that snapshot. pairs(t) sorts
// eagerly; a bare next(t) only scans for the smallest key, so `next(t) == nil`
// stays linear; the first next(t, k) after it sorts. Each key is looked up live
// when visited, so fields cleared during the traversal are skipped, as Lua
// allows. Keys added during a traversal may or may not be visited, which is
// what the Lua manual says for next too. The meter charges for each sort.

const (
	// orderedMaxTables bounds the snapshots kept between calls; when full,
	// all are dropped and traversals in progress rebuild on their next step.
	orderedMaxTables = 256
	// chargeOrderedKey is the CPU units per key scanned, and per key per
	// level of the sort (n·log2 n comparisons).
	chargeOrderedKey = 1
)

// orderedKeys is one table's keys in visiting order.
type orderedKeys struct {
	keys []rt.Value
	pos  int  // index of the key last returned, a hint for the next lookup
	nOrd int  // keys[:nOrd] are orderable (numbers, strings, booleans)
	pend bool // built by pairs and not yet started by next(t, nil)
}

// orderedIter holds the per-runtime snapshots.
type orderedIter struct {
	snaps map[*rt.Table]*orderedKeys
	next  *rt.GoFunction
}

// installOrderedNext replaces next and pairs in r's global environment.
func installOrderedNext(r *rt.Runtime, flags rt.ComplianceFlags) *orderedIter {
	o := &orderedIter{snaps: make(map[*rt.Table]*orderedKeys)}
	o.next = rt.NewGoFunction(o.luaNext, "next", 2, false)
	o.next.SolemnlyDeclareCompliance(flags)
	pairs := rt.NewGoFunction(o.luaPairs, "pairs", 1, false)
	pairs.SolemnlyDeclareCompliance(flags)
	env := r.GlobalEnv()
	env.Set(rt.StringValue("next"), rt.FunctionValue(o.next))
	env.Set(rt.StringValue("pairs"), rt.FunctionValue(pairs))
	return o
}

// reset drops every snapshot, so none outlives a turn.
func (o *orderedIter) reset() {
	clear(o.snaps)
}

func (o *orderedIter) luaPairs(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	if err := c.Check1Arg(); err != nil {
		return nil, err
	}
	coll := c.Arg(0)
	next := c.Next()
	res := rt.NewTerminationWith(c, 0, true)
	if err, ok := rt.Metacall(t, coll, "__pairs", []rt.Value{coll}, res); ok {
		if err != nil {
			return nil, err
		}
		t.Push(next, res.Etc()...)
		return next, nil
	}
	tbl, err := c.TableArg(0)
	if err != nil {
		return nil, err
	}
	s := o.build(t, tbl)
	s.pend = true
	t.Push(next, rt.FunctionValue(o.next), coll, rt.NilValue)
	return next, nil
}

func (o *orderedIter) luaNext(t *rt.Thread, c *rt.GoCont) (rt.Cont, error) {
	if err := c.Check1Arg(); err != nil {
		return nil, err
	}
	tbl, err := c.TableArg(0)
	if err != nil {
		return nil, err
	}
	var k rt.Value
	if c.NArgs() >= 2 {
		k = c.Arg(1)
	}
	nk, nv, err := o.step(t, tbl, k)
	if err != nil {
		return nil, err
	}
	next := c.Next()
	t.Push1(next, nk)
	if !nk.IsNil() {
		t.Push1(next, nv)
	}
	return next, nil
}

// step returns the key after k in tbl, and its value; nil when k is the last.
func (o *orderedIter) step(t *rt.Thread, tbl *rt.Table, k rt.Value) (rt.Value, rt.Value, error) {
	s := o.snaps[tbl]
	if k.IsNil() {
		if s != nil && s.pend {
			s.pend = false
			return s.from(tbl, 0)
		}
		delete(o.snaps, tbl)
		return first(t, tbl)
	}
	if s != nil {
		s.pend = false
		if i, ok := s.find(k); ok {
			return s.from(tbl, i+1)
		}
	}
	// No snapshot, or k is not in it: the table changed or the snapshot was
	// dropped. Sort what is there now and continue after k.
	s = o.build(t, tbl)
	i, ok := s.find(k)
	if !ok {
		if !orderable(k) {
			return rt.NilValue, rt.NilValue, errors.New("invalid key to 'next'")
		}
		// k was removed; continue from where it would sort.
		i, _ = slices.BinarySearchFunc(s.keys[:s.nOrd], k, compareKeys)
		return s.from(tbl, i)
	}
	return s.from(tbl, i+1)
}

// first returns tbl's smallest key and its value with a linear scan.
func first(t *rt.Thread, tbl *rt.Table) (rt.Value, rt.Value, error) {
	best, bestV := rt.NilValue, rt.NilValue
	n := uint64(0)
	for k, v, ok := tbl.Next(rt.NilValue); ok && !k.IsNil(); k, v, ok = tbl.Next(k) {
		n++
		if best.IsNil() || keyLess(k, best) {
			best, bestV = k, v
		}
	}
	t.RequireCPU(n * chargeOrderedKey)
	return best, bestV, nil
}

// keyLess orders keys for first: orderable keys by compareKeys, before the
// rest, which keep the table's own order (the first one seen wins).
func keyLess(a, b rt.Value) bool {
	if !orderable(a) {
		return false
	}
	return !orderable(b) || compareKeys(a, b) < 0
}

// build sorts tbl's keys into a fresh snapshot, charging for it.
func (o *orderedIter) build(t *rt.Thread, tbl *rt.Table) *orderedKeys {
	var ord, rest []rt.Value
	for k, _, ok := tbl.Next(rt.NilValue); ok && !k.IsNil(); k, _, ok = tbl.Next(k) {
		if orderable(k) {
			ord = append(ord, k)
		} else {
			rest = append(rest, k)
		}
	}
	n := len(ord) + len(rest)
	t.RequireArrSize(unsafe.Sizeof(rt.Value{}), n)
	t.RequireCPU(uint64(n*(1+log2(len(ord)))) * chargeOrderedKey)
	slices.SortFunc(ord, compareKeys)
	if len(o.snaps) >= orderedMaxTables {
		clear(o.snaps)
	}
	s := &orderedKeys{keys: append(ord, rest...), nOrd: len(ord), pos: -1}
	o.snaps[tbl] = s
	return s
}

// find locates k in the snapshot.
func (s *orderedKeys) find(k rt.Value) (int, bool) {
	if s.pos >= 0 && s.pos < len(s.keys) && s.keys[s.pos].Equals(k) {
		return s.pos, true
	}
	if orderable(k) {
		return slices.BinarySearchFunc(s.keys[:s.nOrd], k, compareKeys)
	}
	for i := s.nOrd; i < len(s.keys); i++ {
		if s.keys[i].Equals(k) {
			return i, true
		}
	}
	return 0, false
}

// from returns the first key at index i or later that is still set in tbl.
func (s *orderedKeys) from(tbl *rt.Table, i int) (rt.Value, rt.Value, error) {
	for ; i < len(s.keys); i++ {
		if v := tbl.Get(s.keys[i]); !v.IsNil() {
			s.pos = i
			return s.keys[i], v, nil
		}
	}
	s.pos = len(s.keys)
	return rt.NilValue, rt.NilValue, nil
}

// keyRank groups orderable keys: numbers, then strings, then booleans.
func keyRank(v rt.Value) int {
	switch v.Type() {
	case rt.IntType, rt.FloatType:
		return 0
	case rt.StringType:
		return 1
	case rt.BoolType:
		return 2
	}
	return 3
}

func orderable(v rt.Value) bool { return keyRank(v) < 3 }

// compareKeys orders two orderable keys.
func compareKeys(a, b rt.Value) int {
	ra, rb := keyRank(a), keyRank(b)
	if ra != rb {
		return cmp.Compare(ra, rb)
	}
	switch ra {
	case 0:
		ai, aInt := a.TryInt()
		bi, bInt := b.TryInt()
		if aInt && bInt {
			return cmp.Compare(ai, bi)
		}
		af, _ := asFloat(a)
		bf, _ := asFloat(b)
		if c := cmp.Compare(af, bf); c != 0 || aInt == bInt {
			return c
		}
		// An integer and a float equal as float64 (beyond 2^53): the
		// integer goes first, so the order stays total.
		if aInt {
			return -1
		}
		return 1
	case 1:
		as, _ := a.TryString()
		bs, _ := b.TryString()
		return cmp.Compare(as, bs)
	default:
		ab, _ := a.TryBool()
		bb, _ := b.TryBool()
		if ab == bb {
			return 0
		}
		if !ab {
			return -1
		}
		return 1
	}
}

func log2(n int) int {
	l := 0
	for n > 1 {
		n >>= 1
		l++
	}
	return l
}
