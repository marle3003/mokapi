package engine_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"mokapi/config/dynamic"
	"mokapi/config/static"
	"mokapi/engine"
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"mokapi/safe"
	"mokapi/server"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	r "github.com/stretchr/testify/require"
)

// reload is what the config watcher does when the file of a script changes.
func reload(c *dynamic.Config, source string) dynamic.ConfigEvent {
	c.Raw = []byte(source)
	c.SetData(source)
	return dynamic.ConfigEvent{Event: dynamic.Update, Config: c, Load: c.BeginLoad()}
}

func requireLoaded(t *testing.T, c *dynamic.Config) {
	t.Helper()
	r.Eventually(t, func() bool { return c.LoadState() != nil }, 2*time.Second, time.Millisecond, "not loaded")
}

func TestEngine_LoadState(t *testing.T) {
	logrus.SetOutput(io.Discard)

	testcases := []struct {
		name    string
		file    string
		source  string
		message string
		line    int
		scripts int
		used    bool
	}{
		{name: "script", file: "test.js", source: "import { on } from 'mokapi'\nexport default function() { on('http', () => {}) }", scripts: 1, used: true},
		{name: "no default function", file: "test.js", source: "export const x = 1"},
		{name: "default function without mokapi", file: "test.js", source: "export default function() {}", used: true},
		{name: "mokapi export", file: "test.js", source: "export const mokapi = { http: {} }", scripts: 1, used: true},
		{name: "require of a mokapi module", file: "test.js", source: "const m = require('mokapi/faker')", used: true},
		{name: "side effect import", file: "test.js", source: "import 'mokapi'", used: true},
		{name: "other package with a similar name", file: "test.js", source: "// from 'mokapi-foo'"},
		{name: "failing config of another tool", file: "webpack.config.js", source: "\nthrow new Error('no webpack')", message: "Error: no webpack", line: 2},
		{name: "error in top level code", file: "test.js", source: "throw new Error('setup failed')", message: "Error: setup failed", line: 1},
		{name: "error after a handler", file: "test.js", source: "import { on } from 'mokapi'\non('http', () => {})\nthrow new Error('setup failed')", message: "Error: setup failed", line: 3, scripts: 1, used: true},
		{name: "error in the default function", file: "test.js", source: "export default function() {\n  throw new Error('boom')\n}", message: "Error: boom", line: 2, used: true},
		{name: "syntax error", file: "test.ts", source: "import { on } from 'mokapi'\nconst b = )", message: "unexpected \")\"", line: 2, used: true},
		{name: "lua error", file: "test.lua", source: "local mokapi = require \"mokapi\"\nerror(\"boom\")", message: "boom", used: true},
		{name: "lua syntax error", file: "test.lua", source: "local = 1", message: "syntax error"},
	}

	for _, parallel := range []bool{false, true} {
		for _, tc := range testcases {
			t.Run(fmt.Sprintf("%v parallel=%v", tc.name, parallel), func(t *testing.T) {
				opts := []engine.Options{}
				if parallel {
					opts = append(opts, engine.WithParallel())
				}
				e := enginetest.NewEngine(opts...)
				defer e.Close()
				evt := newScript(tc.file, tc.source)

				err := e.AddScript(evt)
				if !parallel && tc.message != "" {
					r.Error(t, err)
				} else {
					r.NoError(t, err)
				}
				requireLoaded(t, evt.Config)

				state := evt.Config.LoadState()
				if tc.message == "" {
					r.Nil(t, state.Error)
				} else {
					r.NotNil(t, state.Error)
					r.Contains(t, state.Error.Message, tc.message)
					r.NotContains(t, state.Error.Message, tc.file)
					r.NotContains(t, state.Error.Message, "<string>")
					r.Equal(t, tc.line, state.Error.Line)
					r.True(t, state.Error.ActiveSince.IsZero())
				}
				r.Eventually(t, func() bool { return e.Scripts() == tc.scripts }, 2*time.Second, time.Millisecond)
				r.Equal(t, tc.used, evt.Config.Used())
			})
		}
	}
}

func TestEngine_LoadState_UnsupportedFileType(t *testing.T) {
	logrus.SetOutput(io.Discard)
	e := enginetest.NewEngine()
	evt := newScript("test.ldif", "require('mokapi')")
	ref := newScript("ref.js", "").Config
	dynamic.AddRef(evt.Config, ref)

	r.NoError(t, e.AddScript(evt))

	r.Nil(t, evt.Config.LoadState())
	r.Len(t, evt.Config.Refs.List(false), 1)
	r.False(t, evt.Config.Used())
	r.Equal(t, 0, e.Scripts())
}

func TestEngine_LoadState_HandlerAndJobErrors(t *testing.T) {
	logrus.SetOutput(io.Discard)
	e := enginetest.NewEngine()
	defer e.Close()
	evt := newScript("test.js", `
import { on, every } from 'mokapi'
export default function() {
	on('http', () => { throw new Error('handler') })
	every('1h', () => { throw new Error('job') })
}`)
	r.NoError(t, e.AddScript(evt))

	e.EmitHttp("", &common.HttpEventRequest{}, &common.HttpEventResponse{})

	r.Nil(t, evt.Config.LoadState().Error)
}

// fakeScripts are scripts whose Run the test controls.
type fakeScripts struct {
	runs chan *fakeScript
}

type fakeScript struct {
	host   common.Host
	source string
	// Run announces the script in runs and then blocks until it gets the result from run. The loader must not
	// announce it: a script that is closed while loading never runs, and nobody would receive the result.
	runs   chan<- *fakeScript
	run    chan error
	closed atomic.Bool
}

func (s *fakeScript) Run() error {
	s.runs <- s
	return <-s.run
}
func (s *fakeScript) Close()         { s.closed.Store(true) }
func (s *fakeScript) CanClose() bool { return true }

func newFakeEngine(opts ...engine.Options) (*engine.Engine, *fakeScripts) {
	f := &fakeScripts{runs: make(chan *fakeScript, 10)}
	loader := engine.ScriptLoaderFunc(func(file *dynamic.Config, host common.Host) (common.Script, error) {
		return &fakeScript{host: host, source: file.Data().(string), runs: f.runs, run: make(chan error)}, nil
	})
	return enginetest.NewEngine(append(opts, engine.WithScriptLoader(loader))...), f
}

func (f *fakeScripts) next(t *testing.T) *fakeScript {
	t.Helper()
	select {
	case s := <-f.runs:
		return s
	case <-time.After(2 * time.Second):
		t.Fatal("no script run")
		return nil
	}
}

func requireState(t *testing.T, c *dynamic.Config, check func(s *dynamic.LoadState) bool) {
	t.Helper()
	r.Eventually(t, func() bool { return c.LoadState() != nil && check(c.LoadState()) }, 2*time.Second, time.Millisecond)
}

func TestEngine_LoadState_OldRunEndsAfterNewOne(t *testing.T) {
	logrus.SetOutput(io.Discard)

	testcases := []struct {
		name   string
		oldErr error
	}{
		{name: "old run succeeds"},
		{name: "old run fails", oldErr: errors.New("outdated")},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			e, scripts := newFakeEngine(engine.WithParallel())
			evt := newScript("test.js", "v1")
			evt.Load = evt.Config.BeginLoad()
			r.NoError(t, e.AddScript(evt))
			old := scripts.next(t)

			r.NoError(t, e.AddScript(reload(evt.Config, "v2")))
			newest := scripts.next(t)
			newest.host.OnHttp(common.HttpFilter{}, func(*common.EventContext) (bool, error) { return true, nil }, common.EventArgs{})
			newest.run <- errors.New("newest")
			requireState(t, evt.Config, func(s *dynamic.LoadState) bool { return s.Error != nil })

			old.run <- tc.oldErr
			r.Eventually(t, old.closed.Load, 2*time.Second, time.Millisecond)

			// the old run has no handlers, it must not remove the host of the new one
			r.Never(t, func() bool { return e.Scripts() != 1 || newest.closed.Load() }, 100*time.Millisecond, 10*time.Millisecond)
			r.Equal(t, "newest", evt.Config.LoadState().Error.Message)
			r.Equal(t, []byte("v2"), evt.Config.LoadState().Raw)
			r.Len(t, e.EmitHttp("", &common.HttpEventRequest{}, &common.HttpEventResponse{}), 1)
		})
	}
}

func TestEngine_AddScript_EventsInReverseOrder(t *testing.T) {
	logrus.SetOutput(io.Discard)
	e, scripts := newFakeEngine(engine.WithParallel())
	evt := newScript("test.js", "v1")
	old := reload(evt.Config, "v1")
	newest := reload(evt.Config, "v2")

	r.NoError(t, e.AddScript(newest))
	s := scripts.next(t)
	r.NoError(t, e.AddScript(old))

	s.run <- nil
	requireLoaded(t, evt.Config)
	r.Empty(t, scripts.runs, "the outdated event must not run")
	r.Equal(t, []byte("v2"), evt.Config.LoadState().Raw)
}

func TestEngine_AddScript_DeleteDuringRun(t *testing.T) {
	logrus.SetOutput(io.Discard)
	e, scripts := newFakeEngine(engine.WithParallel())
	evt := newScript("test.js", "v1")
	r.NoError(t, e.AddScript(evt))
	s := scripts.next(t)

	r.NoError(t, e.AddScript(dynamic.ConfigEvent{Event: dynamic.Delete, Config: evt.Config}))
	r.Equal(t, 0, e.Scripts())
	r.Eventually(t, s.closed.Load, 2*time.Second, time.Millisecond)
	s.host.OnHttp(common.HttpFilter{}, nil, common.EventArgs{})
	s.run <- nil

	r.Never(t, func() bool { return e.Scripts() != 0 }, 100*time.Millisecond, 10*time.Millisecond)
}

func TestEngine_LoadState_References(t *testing.T) {
	logrus.SetOutput(io.Discard)
	file := newScript("file:///data.txt", "v1").Config
	e := enginetest.NewEngine(engine.WithReader(&fileReader{file: file}))
	defer e.Close()
	open := "import { on } from 'mokapi'\nexport default function() { open('file:///data.txt') }"
	lazy := "import { on } from 'mokapi'\nexport default function() { on('http', (request, response) => { response.data = open('file:///data.txt'); return true }) }"
	evt := newScript("test.js", open)

	r.NoError(t, e.AddScript(evt))
	r.Equal(t, []*dynamic.Config{file}, evt.Config.Refs.List(false))

	r.Error(t, e.AddScript(reload(evt.Config, "throw new Error('x')")))
	r.Len(t, evt.Config.Refs.List(false), 1, "a failed run keeps the references")

	r.NoError(t, e.AddScript(reload(evt.Config, lazy)))
	r.Empty(t, evt.Config.Refs.List(false), "a successful run removes unused references")

	emit := func() any {
		res := &common.HttpEventResponse{}
		r.Len(t, e.EmitHttp("", &common.HttpEventRequest{}, res), 1)
		return *res.Data.(*string)
	}
	r.Equal(t, "v1", emit())
	r.Equal(t, []*dynamic.Config{file}, evt.Config.Refs.List(false), "opened in a handler")
	file.Raw = []byte("v2")
	r.Equal(t, "v2", emit())
}

type fileReader struct {
	file *dynamic.Config
}

func (f *fileReader) Read(*url.URL, any) (*dynamic.Config, error) {
	return f.file, nil
}

func TestEngine_LoadState_Playground(t *testing.T) {
	env := newPlaygroundEnv(t)

	_, err := env.store.Run("orders.js", "\nthrow new Error('boom')")
	r.NoError(t, err)
	evt := <-env.events
	evt.Config = newScript("playground:/orders.js", string(evt.Config.Raw)).Config
	evt.Config.Info.Provider = dynamic.PlaygroundProvider
	_ = env.engine.AddScript(evt)

	r.Equal(t, "Error: boom", evt.Config.LoadState().Error.Message)
	r.Equal(t, 2, evt.Config.LoadState().Error.Line)
}

// scriptProvider is a provider of one script whose changes the test sends.
type scriptProvider struct {
	events chan<- dynamic.ConfigEvent
}

func (p *scriptProvider) Start(events chan dynamic.ConfigEvent, _ *safe.Pool) error {
	p.events = events
	return nil
}

func (p *scriptProvider) Read(u *url.URL) (*dynamic.Config, error) {
	return nil, fmt.Errorf("not found %v", u)
}

func (p *scriptProvider) send(source string, event dynamic.Event) {
	u := &url.URL{Scheme: "test", Host: "host", Path: "/script.js"}
	checksum := sha256.Sum256([]byte(source))
	p.events <- dynamic.ConfigEvent{Name: u.String(), Event: event, Config: &dynamic.Config{
		Info: dynamic.ConfigInfo{Provider: "test", Url: u, Checksum: checksum[:], Time: time.Now()},
		Raw:  []byte(source),
	}}
}

// Run it with -race: a script is reloaded while the run of the previous version is still going on.
func TestEngine_LoadState_QuickReloads(t *testing.T) {
	logrus.SetOutput(io.Discard)

	for _, parallel := range []bool{false, true} {
		t.Run(fmt.Sprintf("parallel=%v", parallel), func(t *testing.T) {
			provider := &scriptProvider{}
			watcher := server.NewConfigWatcher(&static.Config{})
			watcher.AddProvider("test", provider)

			opts := []engine.Options{}
			if parallel {
				opts = append(opts, engine.WithParallel())
			}
			e := enginetest.NewEngine(opts...)
			var m sync.Mutex
			var config *dynamic.Config
			watcher.AddListener(func(evt dynamic.ConfigEvent) {
				m.Lock()
				config = evt.Config
				m.Unlock()
				_ = e.AddScript(evt)
			})
			pool := safe.NewPool(context.Background())
			defer pool.Stop()
			r.NoError(t, watcher.Start(pool))
			defer e.Close()

			source := func(i int) string {
				return fmt.Sprintf("import { on } from 'mokapi'\nexport default function() { on('http', (req, res) => { res.data = 'v%v'; return true }) }", i)
			}
			const last = 30
			for i := 0; i < last; i++ {
				src := source(i)
				if i%3 == 0 {
					src += "\nthrow new Error('broken')"
				}
				event := dynamic.Update
				if i == 0 {
					event = dynamic.Create
				}
				provider.send(src, event)
			}
			provider.send(source(last), dynamic.Update)

			r.Eventually(t, func() bool {
				m.Lock()
				defer m.Unlock()
				if config == nil {
					return false
				}
				s := config.LoadState()
				return s != nil && s.Error == nil && string(s.Raw) == source(last) && e.Scripts() == 1
			}, 10*time.Second, 10*time.Millisecond)
			r.Eventually(t, func() bool {
				res := &common.HttpEventResponse{}
				actions := e.EmitHttp("", &common.HttpEventRequest{}, res)
				data, ok := res.Data.(*string)
				return len(actions) == 1 && ok && *data == fmt.Sprintf("v%v", last)
			}, 5*time.Second, 10*time.Millisecond)
		})
	}
}

// fileProvider holds files by path, the test changes and deletes them.
type fileProvider struct {
	events chan<- dynamic.ConfigEvent
	m      sync.Mutex
	files  map[string]string
}

func (p *fileProvider) Start(events chan dynamic.ConfigEvent, _ *safe.Pool) error {
	p.events = events
	return nil
}

func (p *fileProvider) config(path, source string) *dynamic.Config {
	checksum := sha256.Sum256([]byte(source))
	return &dynamic.Config{
		Info: dynamic.ConfigInfo{Provider: "file", Url: &url.URL{Scheme: "file", Path: path}, Checksum: checksum[:], Time: time.Now()},
		Raw:  []byte(source),
	}
}

func (p *fileProvider) Read(u *url.URL) (*dynamic.Config, error) {
	p.m.Lock()
	defer p.m.Unlock()

	source, ok := p.files[u.Path]
	if !ok {
		return nil, fmt.Errorf("not found %v", u)
	}
	c := p.config(u.Path, source)
	c.SourceType = dynamic.SourceReference
	return c, nil
}

func (p *fileProvider) write(path, source string) {
	p.m.Lock()
	p.files[path] = source
	p.m.Unlock()
}

// notify sends what the file provider sends: a deleted file is only named with its path.
func (p *fileProvider) notify(path string, event dynamic.Event) {
	evt := dynamic.ConfigEvent{Name: path, Event: event}
	if event != dynamic.Delete {
		p.m.Lock()
		evt.Config = p.config(path, p.files[path])
		p.m.Unlock()
		evt.Name = evt.Config.Info.Url.String()
	}
	p.events <- evt
}

func (p *fileProvider) remove(path string) {
	p.m.Lock()
	delete(p.files, path)
	p.m.Unlock()
	p.notify(path, dynamic.Delete)
}

func TestEngine_LoadState_DeletedModule(t *testing.T) {
	logrus.SetOutput(io.Discard)

	const script, module = "/scripts/script.js", "/scripts/module.js"
	moduleSource := func(v string) string { return "export const value = '" + v + "'" }

	setup := func(t *testing.T) (*fileProvider, func(v string), func() *dynamic.Config) {
		provider := &fileProvider{files: map[string]string{}}
		watcher := server.NewConfigWatcher(&static.Config{})
		watcher.AddProvider("file", provider)
		e := enginetest.NewEngine(engine.WithReader(watcher), engine.WithParallel())
		var m sync.Mutex
		var config *dynamic.Config
		watcher.AddListener(func(evt dynamic.ConfigEvent) {
			if evt.Config.Info.Url.Path == script {
				m.Lock()
				config = evt.Config
				m.Unlock()
			}
			_ = e.AddScript(evt)
		})
		pool := safe.NewPool(context.Background())
		t.Cleanup(pool.Stop)
		r.NoError(t, watcher.Start(pool))

		get := func() *dynamic.Config {
			m.Lock()
			defer m.Unlock()
			return config
		}
		requireValue := func(v string) {
			t.Helper()
			r.Eventually(t, func() bool {
				c := get()
				if c == nil || c.LoadState() == nil || c.LoadState().Error != nil {
					return false
				}
				res := &common.HttpEventResponse{}
				actions := e.EmitHttp("", &common.HttpEventRequest{}, res)
				data, ok := res.Data.(*string)
				return len(actions) == 1 && ok && *data == v
			}, 5*time.Second, 10*time.Millisecond, "expected value "+v)
		}

		provider.write(module, moduleSource("v1"))
		provider.write(script, "import { on } from 'mokapi'\nimport { value } from './module.js'\nexport default function() { on('http', (req, res) => { res.data = value; return true }) }")
		provider.notify(script, dynamic.Create)
		requireValue("v1")

		return provider, requireValue, get
	}

	change := func(p *fileProvider, v string) {
		p.write(module, moduleSource(v))
		p.notify(module, dynamic.Update)
	}

	t.Run("restored", func(t *testing.T) {
		p, requireValue, config := setup(t)

		p.remove(module)
		requireState(t, config(), func(s *dynamic.LoadState) bool { return s.Error != nil })

		change(p, "v2")
		requireValue("v2")
		change(p, "v3")
		requireValue("v3")
	})

	t.Run("replaced at once", func(t *testing.T) {
		p, requireValue, _ := setup(t)

		for i := 2; i < 12; i += 2 {
			v := fmt.Sprintf("v%v", i)
			p.write(module, moduleSource(v))
			p.notify(module, dynamic.Delete)
			p.notify(module, dynamic.Create)
			requireValue(v)

			next := fmt.Sprintf("v%v", i+1)
			change(p, next)
			requireValue(next)
		}
	})
}

// A script that was fixed must not keep its old error and source while the new run still waits.
func TestEngine_LoadState_FixedScriptStillRunning(t *testing.T) {
	logrus.SetOutput(io.Discard)

	provider := &scriptProvider{}
	watcher := server.NewConfigWatcher(&static.Config{})
	watcher.AddProvider("test", provider)
	e, scripts := newFakeEngine(engine.WithParallel())
	var m sync.Mutex
	var config *dynamic.Config
	watcher.AddListener(func(evt dynamic.ConfigEvent) {
		m.Lock()
		config = evt.Config
		m.Unlock()
		_ = e.AddScript(evt)
	})
	pool := safe.NewPool(context.Background())
	defer pool.Stop()
	r.NoError(t, watcher.Start(pool))

	provider.send("broken", dynamic.Create)
	scripts.next(t).run <- errors.New("broken")
	m.Lock()
	c := config
	m.Unlock()
	requireState(t, c, func(s *dynamic.LoadState) bool { return s.Error != nil })

	provider.send("fixed", dynamic.Update)
	fixed := scripts.next(t)

	r.Equal(t, "fixed", string(c.LoadState().Raw))
	r.Nil(t, c.LoadState().Error)

	fixed.run <- errors.New("still broken")
	requireState(t, c, func(s *dynamic.LoadState) bool { return s.Error != nil })

	// the same content again, e.g. after a change of a reference
	c.Listeners.Invoke(dynamic.ConfigEvent{Event: dynamic.Update, Config: c, Time: time.Now()})
	again := scripts.next(t)

	r.Equal(t, "still broken", c.LoadState().Error.Message)
	again.run <- nil
	requireState(t, c, func(s *dynamic.LoadState) bool { return s.Error == nil })
}
