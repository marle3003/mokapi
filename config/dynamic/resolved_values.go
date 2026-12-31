package dynamic

import (
	"reflect"
	"strings"
	"sync"
)

// resolvedValues belongs to one published version of a file. Published data is never written, a
// reference from another load completes the value it leads to in a copy of the file instead. The
// version remembers which values are completed: the value is complete and only read from then on,
// also if it is part of a value that is completed later. A reload publishes a new version with a new
// list and a new copy.
type resolvedValues struct {
	// raw is the content the version was parsed from
	raw []byte
	// usesDynamicRef tells that the parse of the file has resolved a $dynamicRef, also in a file it
	// refers to. What an anchor or the root of the file stands for depends on the place of the reference,
	// so they are parsed on a copy for each use.
	usesDynamicRef bool
	m              sync.Mutex
	// values are the completed values by their key
	values map[valueKey]*resolvedValue
	// shared is the copy of the file that values are completed in, made when it is needed first
	shared     *Config
	sharedMade bool
}

// resolvedValue is a completed value: the node of the file that the pointer leads to and the error
// of completing it. The node is part of the published data, the shared copy or a copy of its own.
type resolvedValue struct {
	node any
	err  error
	// private tells that the result belongs to the load that has completed it, so nobody else reads it:
	// the result of a $dynamicRef depends on the place of the reference, and a file of the load that
	// refers back isn't complete yet, and may fail. Every other use completes the value on a copy.
	private bool
}

// valueKey tells a value of a version. A value of the data is found by its JSON pointer. A value that is decoded
// from the content of the file also has the type it is decoded into: it is an object of its own, and has nothing
// in common with the values of the data or with other types, also if one lies in the other.
type valueKey struct {
	pointer string
	// decoded is nil for a value of the data
	decoded reflect.Type
}

func newResolvedValues(raw []byte, usesDynamicRef bool, values map[valueKey]*resolvedValue) *resolvedValues {
	if values == nil {
		values = map[valueKey]*resolvedValue{}
	}
	return &resolvedValues{raw: raw, usesDynamicRef: usesDynamicRef, values: values}
}

// covering returns the completed value that pointer leads to, or the one it lies in, together with the
// rest of the pointer below that value.
func (r *resolvedValues) covering(pointer string) (value *resolvedValue, rest string, ok bool) {
	r.m.Lock()
	defer r.m.Unlock()

	for p := pointer; p != ""; p = p[:strings.LastIndex(p, "/")] {
		if value, ok = r.values[valueKey{pointer: p}]; ok {
			return value, pointer[len(p):], true
		}
	}
	return nil, "", false
}

// hasCompletedBelow reports whether a value that lies in the value at pointer is completed, so the value
// has parts that are in use. Completing it in the copy would write into them.
func (r *resolvedValues) hasCompletedBelow(pointer string) bool {
	r.m.Lock()
	defer r.m.Unlock()

	for p := range r.values {
		if p.decoded == nil && strings.HasPrefix(p.pointer, pointer+"/") {
			return true
		}
	}
	return false
}

// completed returns the completed value of key itself.
func (r *resolvedValues) completed(key valueKey) (*resolvedValue, bool) {
	r.m.Lock()
	defer r.m.Unlock()

	value, ok := r.values[key]
	return value, ok
}

func (r *resolvedValues) record(key valueKey, node any, err error, private bool) {
	r.m.Lock()
	defer r.m.Unlock()

	r.values[key] = &resolvedValue{node: node, err: err, private: private}
}

// copyOf parses the content of the version again into a config that nobody else has. It returns nil if
// that isn't possible, e.g. because the content is a template that renders something else now.
func (r *resolvedValues) copyOf(file *Config) *Config {
	again := &Config{Info: file.Info, Raw: r.raw}
	data, text, err := parse(again, file.Data())
	if err != nil {
		return nil
	}
	return file.viewOf(data, text, nil)
}

// sharedCopy returns the copy that the values of the version are completed in. A load completes a
// value only if it is not completed yet, so a value that is read is not written.
func (r *resolvedValues) sharedCopy(file *Config) *Config {
	r.m.Lock()
	defer r.m.Unlock()

	if !r.sharedMade {
		r.shared, r.sharedMade = r.copyOf(file), true
	}
	return r.shared
}

// markPrivate makes a completed value private to the load that has completed it, see resolvedValue.
func (r *resolvedValues) markPrivate(key valueKey) {
	r.m.Lock()
	defer r.m.Unlock()

	if v, ok := r.values[key]; ok {
		v.private = true
	}
}
