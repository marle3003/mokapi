package cli

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

// recorder notes every value that the binder and the config file reader write to the config.
// It only watches: nothing it does changes what is bound. A nil recorder records nothing.
type recorder struct {
	// from is where the values come from that are written now. It is nil if they are not recorded.
	from *origin
	// batch numbers the assignments of a flag that was lost, newest last
	batch int
	ops   []op
}

type origin struct {
	source Source
	name   string
}

type opKind int

const (
	// opLeaf is a value that is written at a key
	opLeaf opKind = iota
	// opList is a list or an entry of a map that is written at a key
	opList
)

type op struct {
	kind opKind
	key  []string
	// value is the raw value of a leaf
	value string
	from  origin
	batch int
	// replaces is the value of a leaf that the same flag held before, but lost
	replaces []ReplacedValue
	// clears tells that a list or entry replaces what was there, in contrast to a list that is added to
	clears bool
}

func (r *recorder) leaf(key []string, value any) {
	if r == nil || r.from == nil {
		return
	}
	r.ops = append(r.ops, op{kind: opLeaf, key: key, value: fmt.Sprint(value), from: *r.from, batch: r.batch})
}

// list notes that the items at key are written: either all of them, or one more.
func (r *recorder) list(key []string, clears bool) {
	if r == nil || r.from == nil {
		return
	}
	r.ops = append(r.ops, op{kind: opList, key: key, from: *r.from, clears: clears})
}

// mark and rollback undo the values of an attempt to bind that fails and falls back to another one.
func (r *recorder) mark() int {
	if r == nil {
		return 0
	}
	return len(r.ops)
}

func (r *recorder) rollback(mark int) {
	if r != nil {
		r.ops = r.ops[:mark]
	}
}

// attachLost puts the values that a flag lost to the values that it holds now, as replaced values.
// A list, even one that is added to, takes them at its first item, anything else at the same key.
func attachLost(held, lost []op) {
	var leaves []op
	for _, l := range lost {
		if l.kind == opLeaf {
			leaves = append(leaves, l)
		}
	}
	// the newest assignment first, the items of a list in their order
	sort.SliceStable(leaves, func(i, j int) bool { return leaves[i].batch > leaves[j].batch })
	for _, l := range leaves {
		target := firstLeafOfList(held, l.key)
		if target == nil {
			target = lastLeafAt(held, l.key)
		}
		if target != nil {
			target.replaces = append(target.replaces, ReplacedValue{Source: l.from.source, Name: l.from.name, Value: l.value})
		}
	}
}

func firstLeafOfList(ops []op, key []string) *op {
	for i, o := range ops {
		if o.kind != opList || !isBelow(key, o.key) {
			continue
		}
		for j := i + 1; j < len(ops); j++ {
			if ops[j].kind == opLeaf && isBelow(ops[j].key, o.key) {
				return &ops[j]
			}
		}
		return nil
	}
	return nil
}

func lastLeafAt(ops []op, key []string) *op {
	for i := len(ops) - 1; i >= 0; i-- {
		if ops[i].kind == opLeaf && slices.Equal(ops[i].key, key) {
			return &ops[i]
		}
	}
	return nil
}

// isBelow tells that key is inside prefix, but not the prefix itself.
func isBelow(key, prefix []string) bool {
	return len(key) > len(prefix) && slices.Equal(key[:len(prefix)], prefix)
}

// replay applies the recorded writes in their order and returns what is left of them.
type state struct {
	values  map[string]*StartupValue
	cleared [][]string
	// pending are the values a list took away. The next value inside that list gets them as replaced values.
	pending *pendingValues
}

type pendingValues struct {
	prefix []string
	values []ReplacedValue
}

func replay(ops []op) *state {
	s := &state{values: map[string]*StartupValue{}}
	for _, o := range ops {
		switch o.kind {
		case opLeaf:
			s.write(o)
		case opList:
			if o.clears {
				s.clear(o.key)
			}
		}
	}
	return s
}

func (s *state) write(o op) {
	v := &StartupValue{Key: o.key, Value: o.value, Source: o.from.source, Name: o.from.name}
	v.Replaces = append(v.Replaces, o.replaces...)
	if old, ok := s.values[pathKey(o.key)]; ok {
		v.Replaces = append(v.Replaces, old.asReplaced()...)
	}
	if s.pending != nil && isBelow(o.key, s.pending.prefix) {
		v.Replaces = append(v.Replaces, s.pending.values...)
		s.pending = nil
	}
	s.values[pathKey(o.key)] = v
}

func (s *state) clear(prefix []string) {
	var taken []*StartupValue
	for k, v := range s.values {
		if isBelow(v.Key, prefix) {
			taken = append(taken, v)
			delete(s.values, k)
		}
	}
	sortValues(taken)
	p := &pendingValues{prefix: prefix}
	for _, v := range taken {
		p.values = append(p.values, v.asReplaced()...)
	}
	s.pending = p
	s.cleared = append(s.cleared, prefix)
}

// wasReplaced tells that a default at key is gone: a value sits at the key, or a list or entry around it was replaced.
func (s *state) wasReplaced(key []string) bool {
	if _, ok := s.values[pathKey(key)]; ok {
		return true
	}
	for _, c := range s.cleared {
		if isBelow(key, c) {
			return true
		}
	}
	return false
}

func (v *StartupValue) asReplaced() []ReplacedValue {
	return append([]ReplacedValue{{Source: v.Source, Name: v.Name, Value: v.Value}}, v.Replaces...)
}

func pathKey(key []string) string {
	return strings.Join(key, "\x00")
}

func sortValues(values []*StartupValue) {
	sort.SliceStable(values, func(i, j int) bool { return compareKeys(values[i].Key, values[j].Key) < 0 })
}

// compareKeys orders keys by segment, list items by their number.
func compareKeys(a, b []string) int {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] == b[i] {
			continue
		}
		ai, aok := listIndex(a[i])
		bi, bok := listIndex(b[i])
		if aok && bok {
			return ai - bi
		}
		return strings.Compare(a[i], b[i])
	}
	return len(a) - len(b)
}
