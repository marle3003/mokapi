package dynamic

import (
	"bytes"
	"mokapi/sortedmap"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"text/template"
	"time"

	"github.com/go-sprout/sprout/sprigin"
)

type Event int

const (
	Create Event = iota + 1
	Update
	Delete
	Chmod
)

var EventText = map[Event]string{
	Create: "Create",
	Update: "Update",
	Delete: "Delete",
	Chmod:  "Chmod",
}

type ConfigListener func(event ConfigEvent)

type Validator interface {
	Validate() error
}

type SourceType int

const (
	SourceMain SourceType = iota
	SourceReference
)

type Config struct {
	Info       ConfigInfo
	Raw        []byte
	Refs       Refs
	Listeners  Listeners
	SourceType SourceType
	data       atomic.Pointer[dataBox]
	// loads counts the started loads, loadMu serialises their begin and end.
	loads     atomic.Uint64
	loadMu    sync.Mutex
	loadState atomic.Pointer[LoadState]
	used      atomic.Bool
	deleted   atomic.Bool
	// origin is set on a view created by Parse and is the config the view stands for.
	origin *Config
	// resolving is shared by the views of one load, see Resolving. It is nil on a config that no
	// parse has created.
	resolving *Resolving
	// private is set on a view of a copy of a file that only this load has, see Resolving.privateCopy.
	private bool
	// decoding is set on a view that a value decoded from the content of the file is parsed on, see resolveContent
	decoding bool
}

// viewOf returns a config for running a parse hook on other data than the published one. text is the
// content that data was parsed from. References and listeners are registered on the real config, see AddRef.
func (c *Config) viewOf(data any, text *content, res *Resolving) *Config {
	v := &Config{Info: c.Info, Raw: c.Raw, SourceType: c.SourceType, origin: c.file(), resolving: res}
	v.data.Store(&dataBox{value: data, scope: v.Scope(), content: text})
	return v
}

// resolvedValues returns what the published version of the data knows about its resolved values, nil
// if no parse has published the data.
func (c *Config) resolvedValues() *resolvedValues {
	if b := c.file().data.Load(); b != nil {
		return b.resolved
	}
	return nil
}

// file returns the config a view stands for, or c itself.
func (c *Config) file() *Config {
	if c.origin != nil {
		return c.origin
	}
	return c
}

// resolvingRefs returns the state of the references of the load that c belongs to. A config that no
// parse has created, e.g. in a test of a parse hook, has none: it gets one until release is called, which
// ends it, so a later call doesn't find what an earlier one has left.
func (c *Config) resolvingRefs() (res *Resolving, release func()) {
	if c.resolving != nil && !c.resolving.ended {
		return c.resolving, func() {}
	}
	res = NewResolving()
	c.resolving = res
	return res, func() {
		res.End()
		c.resolving = nil
	}
}

// dataBox lets the field hold values of changing concrete types, which atomic.Value forbids.
// It also carries the scope of the parse that produced the value, so a reader always
// gets data and scope of the same parse. A published scope must not be modified.
type dataBox struct {
	value any
	scope *Scope
	// content is the text the value was parsed from, nil if the file has a header, see content
	content *content
	// resolved is set by a parse that published the data, see resolvedValues. Data a hook has
	// set has none.
	resolved *resolvedValues
}

// Data returns the parsed data of the last parse that succeeded. The returned object is not
// changed by a later parse, parsing publishes a new object with SetData.
func (c *Config) Data() any {
	if b := c.data.Load(); b != nil {
		return b.value
	}
	return nil
}

// SetData publishes v and keeps the current scope and content, so a hook can replace the data of
// its view without losing the scope name set by Parse. It is not safe against a
// concurrent Parse of the same config.
func (c *Config) SetData(v any) {
	c.data.Store(&dataBox{value: v, scope: c.Scope(), content: c.content()})
}

// content returns the content of a file without a header, nil for all others.
func (c *Config) content() *content {
	if b := c.data.Load(); b != nil {
		return b.content
	}
	return nil
}

// Scope returns the scope published together with the data. It is never nil, a config
// without data has an empty scope.
func (c *Config) Scope() *Scope {
	if b := c.data.Load(); b != nil {
		return b.scope
	}
	c.data.CompareAndSwap(nil, &dataBox{scope: &Scope{}})
	return c.data.Load().scope
}

// Refs are the configs a config needs, e.g. by $ref, import or open.
type Refs struct {
	refs map[string]*reference
	m    sync.Mutex
}

type reference struct {
	config *Config
	// load is the number of the newest load of the parent that used the reference.
	load uint64
	// lasting tells that a load of the parent that doesn't use the reference doesn't remove it, as long as the
	// content of the parent is the same, see Config.decoding and Refs.removeUnused.
	lasting bool
	// listenerKey identifies the listener of the parent on the referenced config.
	listenerKey string
}

type Listeners struct {
	list *sortedmap.LinkedHashMap[string, ConfigListener]
	m    sync.Mutex
}

type ConfigEvent struct {
	Name   string
	Config *Config
	Event  Event
	// Checksum and Time are a snapshot of Config.Info taken when the event was created.
	// Listeners run concurrently with the next update of Config.Info, so they must
	// not read these values from Config.
	Checksum []byte
	Time     time.Time
	// Load is the load of a file with only text, e.g. a script, that the receiver has to end. It
	// is begun while nothing writes Config. Nil for other events.
	Load *Load
	// changed are the references this change has passed on its way to Config.
	changed []*Config
}

// AddRef registers ref as a reference of parent and reloads parent if ref changes. The reference
// lasts until a later load of parent succeeds without adding it again, see Config.BeginLoad. It
// also lasts while ref is deleted, so that a new config of the same path can take its place.
func AddRef(parent, ref *Config) {
	// The references of a value that is decoded from the content belong to the file for good: only the loads
	// that decode the value add them, the load of the file itself doesn't.
	lasting := parent.decoding
	parent, ref = parent.file(), ref.file()
	if parent.Info.Key() == ref.Info.Key() {
		return
	}

	parent.Refs.use(parent, ref, lasting)
}

// reloadOnChange returns the listener on ref that notifies parent.
func reloadOnChange(parent, ref *Config) ConfigListener {
	checksum := ref.Info.Checksum
	return func(e ConfigEvent) {
		// event Create is used for reading first time
		if bytes.Equal(e.Checksum, checksum) && e.Event == Create {
			return
		}
		// files that reference each other would notify each other endlessly
		if slices.Contains(e.changed, parent) {
			return
		}

		parent.Listeners.Invoke(ConfigEvent{
			Event: Update, Config: parent, Name: parent.Info.Path(), Time: e.Time,
			changed: append(slices.Clip(e.changed), ref),
		})
	}
}

func (l *Listeners) Add(key string, fn ConfigListener) {
	l.m.Lock()
	defer l.m.Unlock()

	if l.list == nil {
		l.list = &sortedmap.LinkedHashMap[string, ConfigListener]{}
	}
	if _, found := l.list.Get(key); !found {
		l.list.Set(key, fn)
	}
}

func (l *Listeners) Remove(key string) {
	l.m.Lock()
	defer l.m.Unlock()

	if l.list == nil {
		return
	}
	l.list.Del(key)
}

func (l *Listeners) Invoke(e ConfigEvent) {
	for _, fn := range l.List() {
		fn(e)
	}
}

// List returns a snapshot of the listeners in insertion order. Callers invoke them
// without holding the lock, because a listener may add or invoke other listeners.
func (l *Listeners) List() []ConfigListener {
	l.m.Lock()
	defer l.m.Unlock()

	if l.list == nil {
		return nil
	}
	var fns []ConfigListener
	for it := l.list.Iter(); it.Next(); {
		fns = append(fns, it.Value())
	}
	return fns
}

func Wrap(i ConfigInfo, c *Config) {
	inner := c.Info
	i.Checksum = inner.Checksum
	c.Info = i
	c.Info.inner = &inner

}

func Validate(c *Config) error {
	if v, ok := c.Data().(Validator); ok {
		return v.Validate()
	}
	return nil
}

// List returns the references, with recursive also the references of the references. Each config
// is listed once, a cycle can lead back to the config the references belong to. Deleted configs
// are not listed.
func (r *Refs) List(recursive bool) []*Config {
	var result []*Config
	r.collect(recursive, map[string]bool{}, &result)
	return result
}

func (r *Refs) collect(recursive bool, visited map[string]bool, result *[]*Config) {
	// the lock is not held during the recursion, a cycle would deadlock
	for path, ref := range r.direct() {
		if visited[path] {
			continue
		}
		visited[path] = true
		*result = append(*result, ref)
		if recursive {
			ref.Refs.collect(recursive, visited, result)
		}
	}
}

func (r *Refs) direct() map[string]*Config {
	r.m.Lock()
	defer r.m.Unlock()

	configs := make(map[string]*Config, len(r.refs))
	for path, ref := range r.refs {
		if !ref.config.Deleted() {
			configs[path] = ref.config
		}
	}
	return configs
}

// use marks ref as used by the current load of parent, the owner of r. The listener on ref is
// added and removed under r.m, so a reference never exists without it.
func (r *Refs) use(parent, ref *Config, lasting bool) {
	r.m.Lock()
	defer r.m.Unlock()

	path := ref.Info.Path()
	load := parent.loads.Load()
	if existing, ok := r.refs[path]; ok {
		// a new config takes the place of a deleted one, a load that still has the deleted one
		// must not go back to it
		if existing.config == ref || ref.Deleted() {
			existing.load, existing.lasting = load, existing.lasting || lasting
			return
		}
		existing.config.Listeners.Remove(existing.listenerKey)
	}

	added := &reference{config: ref, load: load, lasting: lasting}
	if parent.Info.Url != nil {
		added.listenerKey = parent.Info.Url.String()
		ref.Listeners.Add(added.listenerKey, reloadOnChange(parent, ref))
	}
	if r.refs == nil {
		r.refs = make(map[string]*reference)
	}
	r.refs[path] = added
}

// removeUnused removes the references that were last used before the given load. A lasting reference stays, unless
// the content of the file has changed: the values that need it are decoded again by the files that read them, and
// add what they need.
func (r *Refs) removeUnused(load uint64, contentChanged bool) {
	r.m.Lock()
	defer r.m.Unlock()

	for path, ref := range r.refs {
		if ref.load < load && (!ref.lasting || contentChanged) {
			ref.config.Listeners.Remove(ref.listenerKey)
			delete(r.refs, path)
		}
	}
}

// AwaitsSuccessor reports whether a reference to a deleted config has the path of c.
func (r *Refs) AwaitsSuccessor(c *Config) bool {
	r.m.Lock()
	defer r.m.Unlock()

	ref, ok := r.refs[c.Info.Path()]
	return ok && ref.config != c && ref.config.Deleted()
}

// Release removes the listeners from all referenced configs, also from deleted ones. It is for a
// config that doesn't exist anymore.
func (r *Refs) Release() {
	r.m.Lock()
	defer r.m.Unlock()

	for _, ref := range r.refs {
		ref.config.Listeners.Remove(ref.listenerKey)
	}
}

func renderTemplate(b []byte) ([]byte, error) {
	content := string(b)

	funcMap := sprigin.FuncMap()
	tmpl := template.New("").Funcs(funcMap)

	tmpl, err := tmpl.Parse(content)
	if err != nil {
		return nil, err
	}

	var buffer bytes.Buffer
	err = tmpl.Execute(&buffer, false)
	if err != nil {
		return nil, err
	}

	return buffer.Bytes(), nil
}

func extractUsername(s string) string {
	slice := strings.Split(s, "\\")
	return slice[len(slice)-1]
}

func (c *Config) OpenScope(name string) {
	c.Scope().Open(name)
}

func (c *Config) CloseScope() {
	c.Scope().Close()
}

func (e Event) String() string {
	return EventText[e]
}
