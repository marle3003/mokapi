package dynamic

import (
	"reflect"
	"strings"
)

// Resolving is the state of the references of one load. A load starts with one file and includes
// every file that is read while it is parsed. All views of these files share one Resolving, so
// a circle of references is noticed, also if it leads from one file to another and back, and a
// value is resolved once per load.
//
// A Resolving is not safe for concurrent use: the files of a load are parsed one after another.
type Resolving struct {
	resolutions map[resolutionKey]*resolution
	// parsing are the files whose parse hook is running, with the view that is filled
	parsing map[*Config]*Config
	// parsed are the files this load has parsed and published
	parsed map[*Config]bool
	// leadsBack caches whether the references of a published file reach a file of this load
	leadsBack map[*Config]bool
	// copies are the private copies of files, see privateCopy
	copies map[*Config]*Config
	// open are the values that are being parsed, the innermost last
	open []*openValue
	// hits are the open values that the value that is being parsed contains unfinished: references
	// have led to them, or to a completed value that contains them
	hits []*openValue
	// dynamicRefs counts the $dynamicRef that were resolved, see leave
	dynamicRefs int
	// loadReferences counts the references to a file of this load. A value that was completed while it
	// went up is not complete for the others: the file of the load can still change or fail.
	loadReferences int
	// pendingRefs counts the references that haven't been applied to the value that holds them, by the
	// reference, see Reference.ResolveAndApply
	pendingRefs map[any]int
	// parsingValues counts the values that are being parsed, by the value, see enter
	parsingValues map[any]int
	// openRefs are the references that wait for their target
	openRefs []openReference
	// ended is set when the load is over, see End
	ended bool
}

// openReference is a reference whose target is not complete yet.
type openReference struct {
	// complete reports whether the target is complete
	complete func() bool
	apply    func()
}

// resolutionKey is a value in a file. The file is the config itself, so all spellings of the
// same file are one, and the same reference in two files is not.
type resolutionKey struct {
	file     *Config
	fragment string
	typ      reflect.Type
	// decoded tells that the value is decoded from the content of the file, so it isn't part of the data
	decoded bool
}

// resolution is a value a reference has led to in this load.
type resolution struct {
	value any
	// finished is false while the value is parsed: a reference to it is a circle
	finished bool
	err      error
	// parse is the state of the parse of the value
	parse *openValue
}

// openValue is the parse of a value. A value that was completed while an outer value was open and has
// referred to it contains it unfinished, so if the result of the outer value can't be used by others, the
// result of the completed value can't be either.
type openValue struct {
	finished bool
	// deps are the open values that the value contained unfinished when it was completed
	deps []*openValue
	// dependents are the completed values that contain this value unfinished
	dependents []*dependent
}

// dependent is a completed value that contains an open value unfinished.
type dependent struct {
	key resolutionKey
	// version and valueKey tell where the version of the file remembers the value, nil if it doesn't
	version  *resolvedValues
	valueKey valueKey
	parse    *openValue
	// invalid is set when the result can't be used by others
	invalid bool
}

// completion is the state of the counters when the parse of a value began.
type completion struct {
	dynamicRefs    int
	loadReferences int
	hits           []*openValue
}

func NewResolving() *Resolving {
	return &Resolving{
		resolutions:   map[resolutionKey]*resolution{},
		parsing:       map[*Config]*Config{},
		parsed:        map[*Config]bool{},
		leadsBack:     map[*Config]bool{},
		copies:        map[*Config]*Config{},
		pendingRefs:   map[any]int{},
		parsingValues: map[any]int{},
	}
}

// End ends the load. It completes the references that are still open. Published data keeps views of the
// files, and with them this state, so it lets go of what it holds. A view that is used later gets a state
// of its own, see Config.resolvingRefs.
func (r *Resolving) End() {
	r.Complete()
	*r = Resolving{ended: true}
}

func (r *Resolving) addPending(ref any) {
	r.pendingRefs[ref]++
}

func (r *Resolving) removePending(ref any) {
	if r.pendingRefs[ref] > 1 {
		r.pendingRefs[ref]--
		return
	}
	delete(r.pendingRefs, ref)
}

func (r *Resolving) isPending(ref any) bool {
	return r.pendingRefs[ref] > 0
}

// isIncomplete reports whether the target of a reference has nothing to apply yet: it is still being parsed,
// or it is a value that holds a reference that is pending.
func (r *Resolving) isIncomplete(target any) bool {
	if !isPointer(target) {
		return false
	}
	if r.parsingValues[target] > 0 {
		return true
	}
	h, ok := target.(interface{ pendingKey() any })
	return ok && r.isPending(h.pendingKey())
}

// addOpen remembers a reference whose target is not complete. apply is called by Complete after the target is.
func (r *Resolving) addOpen(targetComplete func() bool, apply func()) {
	r.openRefs = append(r.openRefs, openReference{complete: targetComplete, apply: apply})
}

// Complete applies the references whose target was not complete when they were resolved, because it is part
// of a circle that was still being resolved. It has to be called before the data that holds the references
// is published, because nothing writes into published data. A reference is applied after its target, which
// can be open as well. What can't be applied that way only refers to other references, in a circle, and has
// nothing to apply.
func (r *Resolving) Complete() {
	for len(r.openRefs) > 0 {
		var waiting []openReference
		for _, ref := range r.openRefs {
			if ref.complete() {
				ref.apply()
			} else {
				waiting = append(waiting, ref)
			}
		}
		if len(waiting) == len(r.openRefs) {
			// no target is complete, because they wait for each other
			for _, ref := range waiting {
				ref.apply()
			}
			waiting = nil
		}
		r.openRefs = waiting
	}
}

// Unfinished returns the view with the data of c that its parse hook is filling. It is nil if the
// hook of c isn't running in this load. A reader hands the view to a file that c refers to and that
// refers back to c, which closes the circle without waiting for c.
func (r *Resolving) Unfinished(c *Config) *Config {
	return r.parsing[c.file()]
}

// isParsing reports whether the parse hook of a file of this load is running.
func (r *Resolving) isParsing() bool {
	return len(r.parsing) > 0
}

func (r *Resolving) beginParse(c, view *Config) {
	r.parsing[c] = view
}

func (r *Resolving) endParse(c *Config) {
	delete(r.parsing, c)
}

func (r *Resolving) finishParse(c *Config) {
	r.parsed[c] = true
}

// IsParsed reports whether this load has published the data of c.
func (r *Resolving) IsParsed(c *Config) bool {
	return r.parsed[c.file()]
}

// Forget takes back that this load has parsed c, because its data refers to data of a file that failed.
// The values that the load has resolved in the file belong to the data that is replaced, so they are
// forgotten as well. The next parse of the file starts without them.
func (r *Resolving) Forget(c *Config) {
	file := c.file()
	delete(r.parsed, file)
	delete(r.leadsBack, file)
	delete(r.copies, file)
	for key, res := range r.resolutions {
		// a value that is being parsed ends first
		if key.file == file && res.finished {
			delete(r.resolutions, key)
		}
	}
}

// inLoad reports whether c is parsed in this load, finished or not. Its data is not published
// by an earlier load.
func (r *Resolving) inLoad(c *Config) bool {
	return r.parsing[c] != nil || r.parsed[c]
}

// countReferenceTo notes a reference to the file, see loadReferences.
func (r *Resolving) countReferenceTo(file *Config) {
	if r.inLoad(file) {
		r.loadReferences++
	}
}

// leadsToLoad reports whether c refers to a file of this load, also through other files. Its data
// refers to the data that this load replaces.
func (r *Resolving) leadsToLoad(c *Config) bool {
	if leads, ok := r.leadsBack[c]; ok {
		return leads
	}
	leads := false
	for _, ref := range c.Refs.List(true) {
		if r.inLoad(ref.file()) {
			leads = true
			break
		}
	}
	r.leadsBack[c] = leads
	return leads
}

// resolvedValuesOf returns the values of the file c that this load has resolved, by their JSON pointer.
// data is the data the load publishes. The values are the completed values of the version.
func (r *Resolving) resolvedValuesOf(c *Config, data any) map[valueKey]*resolvedValue {
	values := map[valueKey]*resolvedValue{}
	for key, res := range r.resolutions {
		if key.file != c || key.decoded || !res.finished || !strings.HasPrefix(key.fragment, "/") {
			continue
		}
		if node, err := resolvePath(key.fragment, data); err == nil {
			values[valueKey{pointer: key.fragment}] = &resolvedValue{node: node, err: res.err}
		}
	}
	return values
}

// access tells what a reference to a value may do.
type access int

const (
	// parseInPlace parses the value in the data it is found in: the file is parsed by this load
	parseInPlace access = iota
	// readPublished takes the value of the published data as it is
	readPublished
	// readCompleted takes the value that is completed already
	readCompleted
	// completeShared completes the value in the shared copy of the version
	completeShared
	// completeOnCopy completes the value on a copy that only this reference has, and the version keeps it
	completeOnCopy
	// completePrivately completes the value on a copy of the file that only this load has
	completePrivately
)

// plan is what a reference to a value of a published file does.
type plan struct {
	access  access
	version *resolvedValues
	// completed is the value that readCompleted takes and rest is the part of the pointer below it
	completed *resolvedValue
	rest      string
	// own tells that the copy is made for this reference only, also if the load has one already
	own bool
}

// planFor decides what a reference to the value at fragment in target does. Published data can be in
// use by an API, so it is never written. A value is completed once in the shared copy of the version
// and read from then on. If only a part of the value is completed, the part is in use, so the value is
// completed on a copy of its own.
func (r *Resolving) planFor(target *Config, fragment string) plan {
	file := target.file()
	if target.private || r.inLoad(file) {
		return plan{access: parseInPlace}
	}
	version := target.resolvedValues()
	if version == nil {
		// not published by a parse, e.g. data of a test
		return plan{access: parseInPlace}
	}

	switch {
	case r.leadsToLoad(file):
		return plan{access: completePrivately, version: version}
	case !strings.HasPrefix(fragment, "/"):
		// the parse hook of the file has parsed what an anchor names, and the root
		if version.usesDynamicRef {
			return plan{access: completePrivately, version: version, own: true}
		}
		return plan{access: readPublished, version: version}
	}
	if completed, rest, ok := version.covering(fragment); ok {
		if completed.private {
			return plan{access: completePrivately, version: version, own: true}
		}
		return plan{access: readCompleted, version: version, completed: completed, rest: rest}
	}
	if version.hasCompletedBelow(fragment) {
		return plan{access: completeOnCopy, version: version}
	}
	return plan{access: completeShared, version: version}
}

// planForDecoded decides what a reference to a value that is decoded from the content of target does. Every
// decoded value is an object of its own, so there is no copy of the file to complete it in: it is decoded
// again instead, and the version remembers the result.
func (r *Resolving) planForDecoded(target *Config, key valueKey) plan {
	file, version := target.file(), target.resolvedValues()
	switch {
	case target.private:
		return plan{access: completePrivately}
	case r.inLoad(file) || version == nil:
		return plan{access: parseInPlace}
	case r.leadsToLoad(file):
		return plan{access: completePrivately}
	}
	if completed, ok := version.completed(key); ok {
		if completed.private {
			return plan{access: completePrivately}
		}
		return plan{access: readCompleted, completed: completed}
	}
	return plan{access: completeShared, version: version}
}

// copyFor returns the root of the copy that the value is completed in, nil if there is none because the
// content of the version can't be parsed again.
func (r *Resolving) copyFor(p plan, file *Config) *Config {
	switch p.access {
	case completeShared:
		return p.version.sharedCopy(file)
	case completeOnCopy:
		return p.version.copyOf(file)
	default:
		return r.privateCopy(file, p.version, p.own)
	}
}

// privateCopy returns a copy of the file for this load. A file that refers to a file of this load has
// one for the whole load, so that all its values belong together. A value that is private to the load
// that has completed it is completed on a copy for each use, own.
func (r *Resolving) privateCopy(file *Config, version *resolvedValues, own bool) *Config {
	if own {
		return version.copyOf(file)
	}
	if c, ok := r.copies[file]; ok {
		return c
	}
	c := version.copyOf(file)
	r.copies[file] = c
	return c
}

// complete parses the value of key. The version remembers the result as node under vk, if there is one.
func (r *Resolving) complete(key resolutionKey, value any, version *resolvedValues, vk valueKey, node any, parse func() error) error {
	started := r.enter(key, value)
	err := parse()
	if version == nil {
		r.leave(key, err, started, nil)
		return err
	}
	private := r.leave(key, err, started, &dependent{version: version, valueKey: vk})
	version.record(vk, node, err, private)
	return err
}

// enter starts the parse of the value of key.
func (r *Resolving) enter(key resolutionKey, value any) completion {
	parse := &openValue{}
	r.resolutions[key] = &resolution{value: value, parse: parse}
	r.open = append(r.open, parse)
	if isPointer(value) {
		r.parsingValues[value]++
	}
	c := completion{dynamicRefs: r.dynamicRefs, loadReferences: r.loadReferences, hits: r.hits}
	r.hits = nil
	return c
}

// referTo is called when a reference leads to a value of this load. If the value is being parsed, the
// value that is parsed now contains it unfinished. If it is completed, it can contain open values as well.
func (r *Resolving) referTo(res *resolution) {
	if !res.parse.finished {
		r.hits = addOpen(r.hits, res.parse)
		return
	}
	for _, open := range unfinishedDeps(res.parse, nil) {
		r.hits = addOpen(r.hits, open)
	}
}

// unfinishedDeps returns the open values that a completed value contains unfinished, also through the
// completed values it refers to.
func unfinishedDeps(parse *openValue, found []*openValue) []*openValue {
	for _, dep := range parse.deps {
		if dep.finished {
			found = unfinishedDeps(dep, found)
		} else {
			found = addOpen(found, dep)
		}
	}
	return found
}

func addOpen(list []*openValue, open *openValue) []*openValue {
	for _, o := range list {
		if o == open {
			return list
		}
	}
	return append(list, open)
}

// leave ends the parse of the value of key, which is remembered as remembered if the version of its file
// has it. It reports whether the result is private to this load: it has used a $dynamicRef, whose result
// depends on the place of the reference, or it has led to a file of the load, which isn't complete yet and
// can fail.
//
// The value is kept for the next reference if it can be reused: only a value that is found by a JSON
// pointer and was resolved without $dynamicRef. An anchor name can be used twice.
//
// A value that contains open values unfinished, because of a circle, depends on them. If the result of
// one of them can't be used by others, because of one of the reasons above or an error, the result of the
// value can't be either.
func (r *Resolving) leave(key resolutionKey, err error, started completion, remembered *dependent) (private bool) {
	parse := r.open[len(r.open)-1]
	r.open = r.open[:len(r.open)-1]

	// what remains are the outer values, the value itself is finished now
	var deps []*openValue
	for _, hit := range r.hits {
		if hit != parse {
			deps = append(deps, hit)
		}
	}
	parse.finished, parse.deps = true, deps
	r.hits = started.hits
	for _, dep := range deps {
		r.hits = addOpen(r.hits, dep)
	}

	res := r.resolutions[key]
	if isPointer(res.value) {
		if r.parsingValues[res.value] > 1 {
			r.parsingValues[res.value]--
		} else {
			delete(r.parsingValues, res.value)
		}
	}
	res.finished = true
	res.err = err
	usedDynamicRef := r.dynamicRefs != started.dynamicRefs
	private = usedDynamicRef || r.loadReferences != started.loadReferences
	reusable := len(key.fragment) > 0 && key.fragment[0] == '/' && !usedDynamicRef
	if !reusable {
		delete(r.resolutions, key)
	}
	if private || err != nil {
		r.invalidate(parse)
	}
	if len(deps) > 0 {
		d := &dependent{key: key, parse: parse}
		if remembered != nil {
			d.version, d.valueKey = remembered.version, remembered.valueKey
		}
		for _, dep := range deps {
			dep.dependents = append(dep.dependents, d)
		}
	}
	return private
}

// invalidate makes the values that contain the value unfinished private to the load and removes them
// from the ones to reuse.
func (r *Resolving) invalidate(parse *openValue) {
	for _, d := range parse.dependents {
		if d.invalid {
			continue
		}
		d.invalid = true
		delete(r.resolutions, d.key)
		if d.version != nil {
			d.version.markPrivate(d.valueKey)
		}
		r.invalidate(d.parse)
	}
}

// isPointer reports whether v is a pointer that isn't nil, the values that can be told apart by their address.
func isPointer(v any) bool {
	rv := reflect.ValueOf(v)
	return rv.Kind() == reflect.Pointer && !rv.IsNil()
}
