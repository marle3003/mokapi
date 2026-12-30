package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/provider/file"
	"mokapi/config/dynamic/provider/git"
	"mokapi/config/dynamic/provider/http"
	"mokapi/config/dynamic/provider/npm"
	"mokapi/config/static"
	"mokapi/safe"
	"net/url"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	log "github.com/sirupsen/logrus"
)

type ConfigWatcher struct {
	providers map[string]dynamic.Provider
	listener  []dynamic.ConfigListener
	// loadErrorListener get the files that failed to load, listener never get them.
	loadErrorListener []dynamic.ConfigListener
	configs           map[string]*entry
	// hasDeleted is set once a config was deleted, only then a reference can wait for a new one.
	hasDeleted bool
	cfg        *static.Config
	// loadMu lets only one load run, a load is the parse of one file with every file it reads. It is
	// taken before m, and before the locks of the references, listeners and load state of the configs.
	// Listeners are called after it is released, so no script runs inside a load.
	loadMu sync.Mutex
	m      sync.Mutex
}

// entry is a config of the watcher. Only a load changes it, so it holds the load lock.
type entry struct {
	config *dynamic.Config
	// parsed is the lock-free fast path of Read: Read doesn't parse the config. It is set by a load
	// and cleared when a (re)parse fails or leaves Data nil, so a later Read can still parse into
	// the caller's target.
	parsed atomic.Bool
	// validated is set once a reload has brought a valid version into use. A file that never
	// was valid can still be referenced, e.g. an OpenAPI file that only has parts of a specification.
	validated bool
	// invalid is the error Read returns while the last good version stays because the newer content
	// doesn't validate. Read can't find this error by parsing, because it doesn't validate.
	invalid atomic.Pointer[error]
}

func NewConfigWatcher(cfg *static.Config) *ConfigWatcher {
	w := &ConfigWatcher{
		providers: make(map[string]dynamic.Provider),
		configs:   make(map[string]*entry),
		cfg:       cfg,
	}

	w.providers["file"] = file.New(cfg.Providers.File)
	h := http.New(cfg.Providers.Http)
	w.providers["http"] = h
	w.providers["https"] = h
	w.providers["git+https"] = git.New(cfg.Providers.Git)
	w.providers["npm"] = npm.New(cfg.Providers.Npm)

	return w
}

// Read returns the config of u, loading it if necessary. A config whose content has an error is
// returned together with the error, so that the caller can reference it and is loaded again after
// its fix. A config that is already parsed is returned without waiting for a load that is running.
func (w *ConfigWatcher) Read(u *url.URL, v any) (*dynamic.Config, error) {
	e, err := w.entryOf(u)
	if err != nil {
		return nil, err
	}

	if !e.parsed.Load() {
		w.loadMu.Lock()
		defer w.loadMu.Unlock()

		// another load may have parsed it while this one waited for the lock
		r := newLoadReader(w)
		defer r.resolving.End()
		err = r.parse(e, v)
		r.finish()
		if err != nil {
			return e.config, err
		}
	}
	return e.outcome()
}

// Load runs parse as a load: no other load runs meanwhile, and the files that parse reads have one
// state of the references, see dynamic.Loader. The caller may hold a lock of its own but no code of a
// load takes one: a load only takes the locks of the watcher and the configs.
func (w *ConfigWatcher) Load(parse func(dynamic.Reader) error) error {
	w.loadMu.Lock()
	defer w.loadMu.Unlock()

	r := newLoadReader(w)
	defer r.resolving.End()
	defer r.finish()
	return parse(r)
}

// entryOf returns the entry of u. A config that the watcher doesn't know yet is read from its provider
// and registered as a reference.
func (w *ConfigWatcher) entryOf(u *url.URL) (*entry, error) {
	p, ok := w.providers[u.Scheme]
	if !ok {
		return nil, fmt.Errorf("unsupported scheme: %v", u.String())
	}
	w.m.Lock()
	e, exists := w.getConfig(u)
	w.m.Unlock()
	if exists {
		return e, nil
	}

	// reading can take long (e.g. a clone), so w.m is not held meanwhile. Inside a load the load lock is, so
	// a slow source makes the other loads wait.
	c, err := p.Read(u)
	if err != nil {
		return nil, err
	}
	w.m.Lock()
	defer w.m.Unlock()
	// another Read might have added the config meanwhile, then its config is used
	if e, exists = w.getConfig(u); !exists {
		c.SourceType = dynamic.SourceReference
		e = &entry{config: c}
		w.configs[getConfigKey(u)] = e
		c.Listeners.Add("ConfigWatcher", w.configChanged)
	}
	return e, nil
}

// outcome returns the config of a parsed entry, together with the error of its newest content that
// doesn't validate.
func (e *entry) outcome() (*dynamic.Config, error) {
	if err := e.invalid.Load(); err != nil {
		return e.config, *err
	}
	return e.config, nil
}

// loadReader is the reader of one load: the parse of one file with every file it reads. The files
// of the load are parsed one after another, so a file that refers to a file that is still being
// parsed gets its unfinished data, see dynamic.Resolving. Waiting for it would never end.
type loadReader struct {
	w         *ConfigWatcher
	resolving *dynamic.Resolving
	// parsing are the files that are being parsed, the innermost one last
	parsing []*entry
	// loaded are the files this load has parsed and published. A file counts as parsed for the others
	// when the load ends, see finish: until then the load still completes its values.
	loaded []*entry
	// stale are the files of loaded that have read a file which failed. They are parsed again if the
	// load reads them, and when the load ends they are not parsed.
	stale map[*entry]bool
	// reads tells which files a file has read
	reads map[*entry][]*entry
}

func newLoadReader(w *ConfigWatcher) *loadReader {
	return &loadReader{w: w, resolving: dynamic.NewResolving(), stale: map[*entry]bool{}, reads: map[*entry][]*entry{}}
}

func (r *loadReader) Resolving() *dynamic.Resolving {
	return r.resolving
}

// Read reads a file for a parse hook of this load.
func (r *loadReader) Read(u *url.URL, v any) (*dynamic.Config, error) {
	e, err := r.w.entryOf(u)
	if err != nil {
		return nil, err
	}
	if len(r.parsing) > 0 {
		reader := r.parsing[len(r.parsing)-1]
		r.reads[reader] = append(r.reads[reader], e)
	}

	if unfinished := r.resolving.Unfinished(e.config); unfinished != nil {
		return unfinished, nil
	}
	if err = r.parse(e, v); err != nil {
		return e.config, err
	}
	return e.outcome()
}

// parse parses the entry if no load has done it yet. v is passed as a hint only, it must not replace the
// data of the last good version.
func (r *loadReader) parse(e *entry, v any) error {
	if e.parsed.Load() || r.resolving.IsParsed(e.config) && !r.stale[e] {
		return nil
	}
	if r.stale[e] {
		r.resolving.Forget(e.config)
		delete(r.stale, e)
	}
	c := e.config
	log.Debugf("read processing %v", c.Info.Path())
	defer log.Debugf("processed %v", c.Info.Path())

	// Currently, read does not validate config. Add Validate would break compatibility
	err := r.load(e, func() error { return dynamic.ParseAs(c, v, r) })
	if err != nil {
		return err
	}
	return nil
}

// finish ends the load. The references that still wait for a target are applied first: a file that counts as
// parsed is read by others, and nothing writes into data they read. The files the load has read count as
// parsed, except the ones that have read a file that failed.
func (r *loadReader) finish() {
	r.resolving.Complete()
	for _, e := range r.loaded {
		if !r.stale[e] {
			e.parsed.Store(e.config.Data() != nil)
		}
	}
}

// load parses the entry as part of this load, see ConfigWatcher.load. If the parse doesn't publish
// the data, the files of this load that have read the entry have unfinished data of it. They are
// parsed again with the next Read, which reports the error.
func (r *loadReader) load(e *entry, parse func() error) error {
	r.parsing = append(r.parsing, e)
	err := r.w.load(e, parse)
	r.parsing = r.parsing[:len(r.parsing)-1]

	if r.resolving.IsParsed(e.config) {
		r.loaded = append(r.loaded, e)
	} else {
		r.forgetReaders(e)
	}
	return err
}

// forgetReaders marks the files of this load that have read the failed entry, also through other files, as
// stale.
func (r *loadReader) forgetReaders(failed *entry) {
	stale := map[*entry]bool{failed: true}
	for found := true; found; {
		found = false
		for _, e := range r.loaded {
			if stale[e] {
				continue
			}
			for _, read := range r.reads[e] {
				if stale[read] {
					stale[e] = true
					r.stale[e] = true
					found = true
					break
				}
			}
		}
	}
}

// load parses the config of the entry and records the outcome as its load state. The caller must
// hold the load lock.
func (w *ConfigWatcher) load(e *entry, parse func() error) error {
	c := e.config
	load := c.BeginLoad()
	err := parse()
	var invalid *dynamic.ValidationError
	switch {
	case errors.As(err, &invalid) && !e.validated:
		load.Invalid(dynamic.DescribeError(err, c.Info))
	case err != nil:
		load.Failed(dynamic.DescribeError(err, c.Info))
	case isText(c):
		// a script is loaded by the engine, ending the load here would remove what it imports
		c.PublishContent()
	default:
		load.Succeeded()
	}
	return err
}

// isText reports whether the file is only text, e.g. a script, so parsing doesn't load it.
func isText(c *dynamic.Config) bool {
	_, ok := c.Data().(string)
	return ok
}

func (w *ConfigWatcher) Start(pool *safe.Pool) error {
	ch := make(chan dynamic.ConfigEvent)
	for _, p := range w.providers {
		err := p.Start(ch, pool)
		if err != nil {
			return err
		}
	}

	pool.Go(func(ctx context.Context) {
		for i, cfg := range w.cfg.Configs {
			u, _ := url.Parse(fmt.Sprintf("cli://configs/%v.json", i))
			c := &dynamic.Config{
				Info: dynamic.ConfigInfo{
					Provider: "cli",
					Url:      u,
					Checksum: nil,
					Time:     time.Now(),
				},
				Raw: []byte(cfg),
			}
			if err := w.addOrUpdate(dynamic.ConfigEvent{Name: u.String(), Config: c, Event: dynamic.Create}); err != nil {
				log.Error(err)
			}
		}

		for {
			select {
			case <-ctx.Done():
				// ch stays open: providers may still be sending and stop on their own context
				return
			case evt := <-ch:
				if evt.Event == dynamic.Delete {
					w.m.Lock()
					e, ok := w.configForDeleteEvent(evt.Name)
					w.m.Unlock()
					if !ok {
						continue
					}
					evt.Config = e.config
					// the config is removed before the next event, which can create the file again
					invokeListeners(evt)
				} else {
					if err := w.addOrUpdate(evt); err != nil {
						log.Error(err)
					}
				}
			}
		}
	})
	return nil
}

// configForDeleteEvent expects the caller to hold w.m. Providers name a delete event with the URL
// of the config; the file provider names it with the path of the file instead.
func (w *ConfigWatcher) configForDeleteEvent(name string) (*entry, bool) {
	if e, ok := w.configs[name]; ok {
		return e, true
	}
	// same conversion as the file provider uses for the config URL, so Windows paths match too
	u, err := file.ParseUrl(name)
	if err != nil {
		return nil, false
	}
	e, ok := w.configs[getConfigKey(u)]
	return e, ok
}

func (w *ConfigWatcher) AddListener(f func(e dynamic.ConfigEvent)) {
	w.listener = append(w.listener, f)
}

// AddLoadErrorListener adds a listener for files that can't be parsed or validated. Their data is
// the one of the last successful load, nil if there is none, and LoadState tells what is wrong.
func (w *ConfigWatcher) AddLoadErrorListener(f func(e dynamic.ConfigEvent)) {
	w.loadErrorListener = append(w.loadErrorListener, f)
}

func (w *ConfigWatcher) addOrUpdate(evt dynamic.ConfigEvent) error {
	e, evt, notify := w.register(evt)
	// also for an unchanged file: a Read may have added it before its event arrived
	defer w.relink(e.config)
	if notify {
		invokeListeners(evt)
	}
	return nil
}

// register adds the config of the event or updates the one the watcher has. It reports whether the
// listeners have to hear about it. It holds the load lock, because a load reads what it changes.
func (w *ConfigWatcher) register(evt dynamic.ConfigEvent) (*entry, dynamic.ConfigEvent, bool) {
	w.loadMu.Lock()
	defer w.loadMu.Unlock()

	c := evt.Config

	w.m.Lock()
	e, ok := w.getConfig(c.Info.Url)
	if !ok && c.Info.Inner() != nil {
		current := c.Info.Inner()
		for !ok {
			if current == nil {
				break
			}
			e, ok = w.getConfig(current.Url)
			current = current.Inner()
		}
		if ok {
			key := getConfigKey(e.config.Info.Url)
			delete(w.configs, key)
			dynamic.Wrap(c.Info, e.config)
			w.configs[key] = e
		}
	}

	if !ok {
		e = &entry{config: c}
		w.configs[getConfigKey(c.Info.Url)] = e
		c.Listeners.Add("ConfigWatcher", w.configChanged)
		evt.Checksum, evt.Time = c.Info.Checksum, c.Info.Time
		w.m.Unlock()
		return e, evt, true
	}
	w.m.Unlock()

	// If the file has been previously read as a reference file, we need to trigger listeners
	if bytes.Equal(e.config.Info.Checksum, c.Info.Checksum) && e.config.SourceType == c.SourceType {
		log.Debugf("Checksum not changed. Skip reloading %v (%s)", e.config.Info.Url.String(), evt.Event)
		return e, evt, false
	}

	if e.config.SourceType == c.SourceType {
		log.Infof("reloading %v", e.config.Info.Url.String())
	}
	e.config.Raw = c.Raw
	e.config.SourceType = c.SourceType
	e.config.Info.Update(c.Info.Checksum)
	evt.Config = e.config
	evt.Checksum, evt.Time = e.config.Info.Checksum, e.config.Info.Time
	return e, evt, true
}

// relink moves the references to a deleted config with the path of c over to c and loads the
// referencing files again. Otherwise they would never hear of a restored file.
func (w *ConfigWatcher) relink(c *dynamic.Config) {
	var parents []*dynamic.Config
	w.m.Lock()
	if w.hasDeleted {
		for _, e := range w.configs {
			if e.config.Refs.AwaitsSuccessor(c) {
				parents = append(parents, e.config)
			}
		}
	}
	w.m.Unlock()

	for _, parent := range parents {
		dynamic.AddRef(parent, c)
		invokeListener(parent.Listeners.Invoke, dynamic.ConfigEvent{Event: dynamic.Update, Config: parent, Name: parent.Info.Path(), Time: time.Now()})
	}
}

func (w *ConfigWatcher) configChanged(evt dynamic.ConfigEvent) {
	if evt.Event == dynamic.Delete {
		w.remove(evt)
		return
	}

	w.m.Lock()
	e, ok := w.getConfig(evt.Config.Info.Url)
	if e == nil || !ok {
		// config deleted
		log.Debugf("received a change event for deleted config: %v", evt.Config.Info.Url.String())
		w.m.Unlock()
		return
	}
	w.m.Unlock()

	// the listeners are called after the load, they may read the config
	for _, l := range w.reload(e, &evt) {
		go invokeListener(l, evt)
	}
}

// reload parses and validates the entry's config and returns the listeners to notify about the
// outcome. The caller calls them, because no listener runs inside a load. The deferred unlock keeps
// the watcher usable if Parse or Validate panics.
func (w *ConfigWatcher) reload(e *entry, evt *dynamic.ConfigEvent) []dynamic.ConfigListener {
	w.loadMu.Lock()
	defer w.loadMu.Unlock()

	c := e.config
	// set config on evt
	evt.Config = c
	// a reload triggered by a reference takes over the reference's time; never move back
	if evt.Time.After(c.Info.Time) {
		c.Info.Time = evt.Time
	}

	log.Debugf("processing %v", c.Info.Path())

	r := newLoadReader(w)
	defer r.resolving.End()
	err := r.load(e, func() error { return w.parseAndValidate(e, r) })
	r.finish()
	var invalid *dynamic.ValidationError
	switch {
	case errors.As(err, &invalid):
		log.Errorf("skipping file %v: %v", c.Info.Path(), err)
		if e.validated {
			// %v: the error of a referencing file must not count as a validation error of that file
			readErr := fmt.Errorf("skipping file %v: %v", c.Info.Path(), err)
			e.invalid.Store(&readErr)
		}
		e.parsed.Store(c.Data() != nil)
		return w.loadErrorListener
	case err != nil:
		log.Errorf("parse error %v: %v", c.Info.Path(), err)
		e.invalid.Store(nil)
		e.parsed.Store(false)
		return w.loadErrorListener
	}

	e.invalid.Store(nil)
	e.parsed.Store(c.Data() != nil)
	log.Debugf("processed %v", c.Info.Path())
	if c.Data() == nil {
		return nil
	}
	e.validated = true
	if isText(c) {
		// the engine runs scripts and ends the load
		evt.Load = c.BeginLoad()
	}
	return w.listener
}

// parseAndValidate publishes an invalid result only if the file never was valid: such a file is in no
// service, but others can reference it. The caller must hold the load lock.
func (w *ConfigWatcher) parseAndValidate(e *entry, r dynamic.Reader) error {
	c := e.config
	if e.validated {
		return dynamic.ParseAndValidate(c, r)
	}
	if err := dynamic.Parse(c, r); err != nil {
		return err
	}
	if err := dynamic.Validate(c); err != nil {
		return &dynamic.ValidationError{Err: err}
	}
	return nil
}

func (w *ConfigWatcher) remove(evt dynamic.ConfigEvent) {
	if !w.forget(evt) {
		return
	}
	for _, l := range w.listener {
		go invokeListener(l, evt)
	}
}

// forget removes the config of the event from the watcher and reports whether the watcher had it.
// It holds the load lock, because a load reads the references the config has.
func (w *ConfigWatcher) forget(evt dynamic.ConfigEvent) bool {
	w.loadMu.Lock()
	defer w.loadMu.Unlock()

	w.m.Lock()
	key := getConfigKey(evt.Config.Info.Url)
	e := w.configs[key]
	delete(w.configs, key)
	w.hasDeleted = true
	w.m.Unlock()

	if e == nil {
		return false
	}
	// before the listeners: others may still have the config, e.g. through a reference
	e.config.MarkDeleted()

	log.Debugf("removing %v", evt.Config.Info.Url.String())

	// events of earlier changes that are still on their way are outdated
	e.config.BeginLoad()

	e.config.Refs.Release()
	return true
}

func (w *ConfigWatcher) getConfig(u *url.URL) (*entry, bool) {
	if e, ok := w.configs[getConfigKey(u)]; ok {
		return e, true
	}

	for _, cfg := range w.configs {
		if cfg.config.Info.Match(u) {
			return cfg, true
		}
	}
	return nil, false
}

func getConfigKey(u *url.URL) string {
	// work on a copy: u is often the config's own URL, read concurrently via ConfigInfo.Key()
	k := *git.CanonicalUrl(u)
	if k.Scheme == "file" || k.Host == "" {
		// Ensures the behavior is always the same for files,
		// otherwise it is sometimes file:/ or file:///
		k.OmitHost = true
	}
	return k.String()
}

func invokeListeners(e dynamic.ConfigEvent) {
	for i, l := range e.Config.Listeners.List() {
		if i == 0 {
			// run parser (ConfigWatcher, first listener) synchronously
			// this ensures config is parsed (or removed) before other listeners are called
			invokeListener(l, e)
		} else {
			go invokeListener(l, e)
		}
	}
}

// invokeListener recovers from a panic in a listener (e.g. a parser or a JavaScript handler),
// so that a single faulty config cannot terminate Mokapi.
func invokeListener(l dynamic.ConfigListener, e dynamic.ConfigEvent) {
	defer func() {
		if r := recover(); r != nil {
			log.Debugf("config listener panic: %v", string(debug.Stack()))
			log.Errorf("config listener panic for %v: %v", e.Config.Info.Path(), r)
		}
	}()
	l(e)
}

func (w *ConfigWatcher) AddProvider(name string, p dynamic.Provider) {
	w.m.Lock()
	defer w.m.Unlock()

	w.providers[name] = p
}
