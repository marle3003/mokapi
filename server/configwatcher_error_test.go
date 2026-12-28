package server_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"mokapi/config/dynamic"
	"mokapi/config/static"
	"mokapi/safe"
	"mokapi/server"
	"net/url"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// validated is a config type that can reference another file and rejects the value "invalid".
type validated struct {
	Version string `yaml:"x-validated"`
	Value   string `yaml:"value"`
	Ref     string `yaml:"ref"`
}

func (v *validated) Parse(config *dynamic.Config, reader dynamic.Reader) error {
	if v.Ref == "" {
		return nil
	}
	ref, err := reader.Read(mustParse(v.Ref), nil)
	if ref != nil {
		dynamic.AddRef(config, ref)
	}
	if err != nil {
		return fmt.Errorf("read %v failed: %w", v.Ref, err)
	}
	return nil
}

func (v *validated) Validate() error {
	if v.Value == "invalid" {
		return errors.New("value is invalid")
	}
	return nil
}

func content(value string) string {
	return "x-validated: '1'\nvalue: " + value + "\n"
}

const unparsable = "x-validated: '1'\nvalue: foo\n  bar: [\n"

type watcherTest struct {
	t       *testing.T
	watcher *server.ConfigWatcher
	ch      chan dynamic.ConfigEvent
	loaded  chan dynamic.ConfigEvent
	failed  chan dynamic.ConfigEvent
	skipped map[chan dynamic.ConfigEvent][]dynamic.ConfigEvent

	m     sync.Mutex
	files map[string]string
}

func newWatcherTest(t *testing.T, cfg *static.Config, setup ...func(w *server.ConfigWatcher)) *watcherTest {
	logrus.SetOutput(io.Discard)
	dynamic.Register("x-validated", dynamic.AnyVersion, &validated{})

	wt := &watcherTest{
		t:       t,
		watcher: server.NewConfigWatcher(cfg),
		loaded:  make(chan dynamic.ConfigEvent, 100),
		failed:  make(chan dynamic.ConfigEvent, 100),
		files:   map[string]string{},
		skipped: map[chan dynamic.ConfigEvent][]dynamic.ConfigEvent{},
	}
	wt.watcher.AddProvider("foo", &testprovider{
		read: wt.read,
		start: func(configs chan dynamic.ConfigEvent, _ *safe.Pool) error {
			wt.ch = configs
			return nil
		},
	})
	for _, f := range setup {
		f(wt.watcher)
	}
	wt.watcher.AddListener(func(e dynamic.ConfigEvent) { wt.loaded <- e })
	wt.watcher.AddLoadErrorListener(func(e dynamic.ConfigEvent) { wt.failed <- e })

	pool := safe.NewPool(context.Background())
	require.NoError(t, wt.watcher.Start(pool))
	t.Cleanup(pool.Stop)
	return wt
}

func (wt *watcherTest) config(path, data string) *dynamic.Config {
	checksum := sha256.Sum256([]byte(data))
	return &dynamic.Config{
		Info: dynamic.ConfigInfo{Url: mustParse(path), Checksum: checksum[:], Time: time.Now()},
		Raw:  []byte(data),
	}
}

func (wt *watcherTest) read(u *url.URL) (*dynamic.Config, error) {
	wt.m.Lock()
	defer wt.m.Unlock()

	data, ok := wt.files[u.String()]
	if !ok {
		return nil, errors.New("file not found")
	}
	return wt.config(u.String(), data), nil
}

func (wt *watcherTest) add(path, data string) {
	wt.m.Lock()
	defer wt.m.Unlock()

	wt.files[path] = data
}

// send delivers a file like a provider does after a change.
func (wt *watcherTest) send(path, data string) {
	wt.ch <- dynamic.ConfigEvent{Name: path, Config: wt.config(path, data), Event: dynamic.Update}
}

// next returns the next event of the file. Events of other files are kept, listeners run in any order.
func (wt *watcherTest) next(events chan dynamic.ConfigEvent, path string) dynamic.ConfigEvent {
	wt.t.Helper()
	for i, e := range wt.skipped[events] {
		if e.Config.Info.Path() == path {
			wt.skipped[events] = slices.Delete(wt.skipped[events], i, i+1)
			return e
		}
	}
	timeout := time.After(2 * time.Second)
	for {
		select {
		case e := <-events:
			if e.Config.Info.Path() == path {
				return e
			}
			wt.skipped[events] = append(wt.skipped[events], e)
		case <-timeout:
			require.FailNow(wt.t, "no event for "+path)
		}
	}
}

// sync returns after the watcher has handled all events sent before.
func (wt *watcherTest) sync() {
	wt.send("foo://sync.yml", content(time.Now().String()))
	wt.next(wt.loaded, "foo://sync.yml")
}

// The engine ends the load of a script, the watcher begins it while nothing writes the config.
func TestConfigWatcher_LoadOfText(t *testing.T) {
	const path = "foo://script.js"
	wt := newWatcherTest(t, &static.Config{})

	wt.send(path, "v1")
	first := wt.next(wt.loaded, path)
	require.NotNil(t, first.Load)
	require.False(t, first.Load.Superseded())

	wt.send(path, "v2")
	second := wt.next(wt.loaded, path)
	require.True(t, first.Load.Superseded())
	require.False(t, second.Load.Superseded())

	wt.send(path, "v3")
	third := wt.next(wt.loaded, path)
	third.Config.Listeners.Invoke(dynamic.ConfigEvent{Event: dynamic.Delete, Config: third.Config, Name: path})
	require.True(t, third.Load.Superseded(), "a late event of a deleted file is outdated")

	wt.send("foo://file.yml", content("good"))
	require.Nil(t, wt.next(wt.loaded, "foo://file.yml").Load)
}

func TestConfigWatcher_LoadError(t *testing.T) {
	const path = "foo://file.yml"

	testcases := []struct {
		name string
		test func(t *testing.T)
	}{
		{
			name: "parse error of a new file",
			test: func(t *testing.T) {
				wt := newWatcherTest(t, &static.Config{})
				wt.send(path, unparsable)

				c := wt.next(wt.failed, path).Config
				state := c.LoadState()
				require.NotEmpty(t, state.Error.Message)
				require.Greater(t, state.Error.Line, 0)
				require.Zero(t, state.Error.ActiveSince)
				require.Equal(t, unparsable, string(state.Raw))
				require.Nil(t, c.Data())

				wt.sync()
				require.Empty(t, wt.loaded, "other listeners must not see the file")
			},
		},
		{
			name: "parse error after a change keeps the last good version",
			test: func(t *testing.T) {
				wt := newWatcherTest(t, &static.Config{})
				wt.send(path, content("good"))
				c := wt.next(wt.loaded, path).Config
				good, since := c.Data(), c.LoadState().Info.Time
				require.Nil(t, c.LoadState().Error)

				wt.send(path, unparsable)
				wt.next(wt.failed, path)

				require.Same(t, good, c.Data())
				require.Equal(t, since, c.LoadState().Error.ActiveSince)
				wt.sync()
				require.Empty(t, wt.loaded)
			},
		},
		{
			name: "validation error of a new file",
			test: func(t *testing.T) {
				wt := newWatcherTest(t, &static.Config{})
				wt.send(path, content("invalid"))

				c := wt.next(wt.failed, path).Config
				require.Equal(t, "value is invalid", c.LoadState().Error.Message)
				require.Zero(t, c.LoadState().Error.Line)
				require.Zero(t, c.LoadState().Error.ActiveSince)
				wt.sync()
				require.Empty(t, wt.loaded)
			},
		},
		{
			name: "a file that never was valid can be referenced with its newest content",
			test: func(t *testing.T) {
				const parent, child = "foo://parent.yml", "foo://child.yml"
				wt := newWatcherTest(t, &static.Config{})
				wt.add(child, content("invalid"))
				wt.send(parent, content("good")+"ref: "+child+"\n")
				p := wt.next(wt.loaded, parent).Config
				child1 := p.Refs.List(false)[0]

				wt.send(child, content("invalid")+"changed: true\n")

				wt.next(wt.failed, child)
				wt.next(wt.loaded, parent)
				require.Contains(t, string(child1.Raw), "changed")
				c, err := wt.watcher.Read(mustParse(child), nil)
				require.NoError(t, err)
				require.IsType(t, &validated{}, c.Data())
				require.NotNil(t, c.LoadState().Error)
			},
		},
		{
			name: "validation error after a change keeps the last good version",
			test: func(t *testing.T) {
				wt := newWatcherTest(t, &static.Config{})
				wt.send(path, content("good"))
				c := wt.next(wt.loaded, path).Config
				good, since := c.Data(), c.LoadState().Info.Time

				wt.send(path, content("invalid"))
				wt.next(wt.failed, path)

				require.Same(t, good, c.Data())
				require.Equal(t, since, c.LoadState().Error.ActiveSince)
			},
		},
		{
			name: "an unchanged file keeps its error",
			test: func(t *testing.T) {
				wt := newWatcherTest(t, &static.Config{})
				wt.send(path, unparsable)
				c := wt.next(wt.failed, path).Config

				wt.send(path, unparsable)
				wt.sync()

				require.NotNil(t, c.LoadState().Error)
				require.Empty(t, wt.failed)
			},
		},
		{
			name: "the error is gone after a fix",
			test: func(t *testing.T) {
				wt := newWatcherTest(t, &static.Config{})
				wt.send(path, unparsable)
				wt.next(wt.failed, path)

				wt.send(path, content("good"))

				c := wt.next(wt.loaded, path).Config
				require.Nil(t, c.LoadState().Error)
				_, err := wt.watcher.Read(mustParse(path), nil)
				require.NoError(t, err)
			},
		},
		{
			name: "read returns a file with a parse error together with the error",
			test: func(t *testing.T) {
				wt := newWatcherTest(t, &static.Config{})
				wt.add(path, unparsable)

				c, err := wt.watcher.Read(mustParse(path), nil)

				require.Error(t, err)
				require.NotNil(t, c)
				require.NotNil(t, c.LoadState().Error)
				wt.sync()
				require.Empty(t, wt.failed, "Read notifies no listener")
			},
		},
		{
			name: "read returns a file with a validation error together with the error",
			test: func(t *testing.T) {
				wt := newWatcherTest(t, &static.Config{})
				wt.send(path, content("good"))
				c := wt.next(wt.loaded, path).Config
				good := c.Data()
				wt.send(path, content("invalid"))
				wt.next(wt.failed, path)

				result, err := wt.watcher.Read(mustParse(path), nil)

				require.EqualError(t, err, "skipping file foo://file.yml: value is invalid")
				require.Same(t, c, result)
				require.Same(t, good, c.Data())
				require.NotNil(t, c.LoadState().Error)
			},
		},
		{
			name: "read doesn't validate",
			test: func(t *testing.T) {
				wt := newWatcherTest(t, &static.Config{})
				wt.add(path, content("invalid"))

				c, err := wt.watcher.Read(mustParse(path), nil)

				require.NoError(t, err)
				require.Nil(t, c.LoadState().Error)
			},
		},
		{
			name: "fixing a broken reference loads the referencing file again",
			test: func(t *testing.T) {
				const parent, child = "foo://parent.yml", "foo://child.yml"
				wt := newWatcherTest(t, &static.Config{})
				wt.add(child, unparsable)
				wt.send(parent, content("good")+"ref: "+child+"\n")

				p := wt.next(wt.failed, parent).Config
				require.Contains(t, p.LoadState().Error.Message, child)
				require.Zero(t, p.LoadState().Error.Line, "the position is in another file")
				require.Len(t, p.Refs.List(false), 1)

				wt.send(child, content("fixed"))

				wt.next(wt.loaded, parent)
				require.Nil(t, p.LoadState().Error)
				require.NotNil(t, p.Data())
			},
		},
		{
			name: "a referenced file that becomes invalid fails the referencing file",
			test: func(t *testing.T) {
				const parent, child = "foo://parent.yml", "foo://child.yml"
				wt := newWatcherTest(t, &static.Config{})
				wt.send(child, content("good"))
				wt.next(wt.loaded, child)
				wt.send(parent, content("good")+"ref: "+child+"\n")
				p := wt.next(wt.loaded, parent).Config
				since := p.LoadState().Info.Time

				wt.send(child, content("invalid"))

				wt.next(wt.failed, child)
				wt.next(wt.failed, parent)
				require.Contains(t, p.LoadState().Error.Message, child)
				require.Equal(t, since, p.LoadState().Error.ActiveSince)

				wt.send(child, content("fixed"))
				wt.next(wt.loaded, parent)
				require.Nil(t, p.LoadState().Error)
			},
		},
		{
			name: "a load caused by a reference has its time",
			test: func(t *testing.T) {
				const parent, child = "foo://parent.yml", "foo://child.yml"
				wt := newWatcherTest(t, &static.Config{})
				wt.add(child, content("good"))
				wt.send(parent, content("good")+"ref: "+child+"\n")
				p := wt.next(wt.loaded, parent).Config
				first := p.LoadState().Info.Time
				time.Sleep(2 * time.Millisecond) // the times must differ

				wt.send(child, content("changed"))
				e := wt.next(wt.loaded, parent)

				require.True(t, e.Time.After(first))
				require.Equal(t, e.Time, p.LoadState().Info.Time)
			},
		},
		{
			name: "delete of a broken file",
			test: func(t *testing.T) {
				wt := newWatcherTest(t, &static.Config{})
				wt.send(path, unparsable)
				c := wt.next(wt.failed, path).Config

				wt.ch <- dynamic.ConfigEvent{Name: path, Event: dynamic.Delete}

				e := wt.next(wt.loaded, path)
				require.Equal(t, dynamic.Delete, e.Event)
				require.Same(t, c, e.Config)
				require.True(t, c.Deleted(), "others may still have the config")
				_, err := wt.watcher.Read(mustParse(path), nil)
				require.EqualError(t, err, "file not found", "the watcher has forgotten the file")
			},
		},
		{
			name: "broken CLI config",
			test: func(t *testing.T) {
				wt := newWatcherTest(t, &static.Config{Configs: []string{`{"x-validated": `}})

				c := wt.next(wt.failed, "cli://configs/0.json").Config

				require.NotNil(t, c.LoadState().Error)
			},
		},
		{
			name: "error listener can read the config and a panic doesn't stop other listeners",
			test: func(t *testing.T) {
				read := make(chan error, 1)
				wt := newWatcherTest(t, &static.Config{}, func(w *server.ConfigWatcher) {
					w.AddLoadErrorListener(func(e dynamic.ConfigEvent) {
						_, err := w.Read(e.Config.Info.Url, nil)
						read <- err
						panic("TEST")
					})
				})
				wt.send(path, unparsable)

				wt.next(wt.failed, path)
				select {
				case err := <-read:
					require.Error(t, err)
				case <-time.After(2 * time.Second):
					require.FailNow(t, "Read blocks")
				}
			},
		},
		{
			name: "a data file without config type is loaded",
			test: func(t *testing.T) {
				wt := newWatcherTest(t, &static.Config{})
				wt.send("foo://data.json", `{"foo": "bar"}`)
				wt.sync()

				c, err := wt.watcher.Read(mustParse("foo://data.json"), nil)

				require.NoError(t, err)
				require.Nil(t, c.LoadState().Error)
			},
		},
		{
			name: "content type of a file without extension",
			test: func(t *testing.T) {
				wt := newWatcherTest(t, &static.Config{})
				wt.send("foo://data", `{"x-validated": "1"}`)

				c := wt.next(wt.loaded, "foo://data").Config

				require.Equal(t, "application/json", c.LoadState().Info.ContentType)
			},
		},
		{
			name: "a file that is only read as text is loaded",
			test: func(t *testing.T) {
				wt := newWatcherTest(t, &static.Config{})
				wt.add("foo://module.js", "export default 1")

				c, err := wt.watcher.Read(mustParse("foo://module.js"), nil)

				require.NoError(t, err)
				require.Equal(t, "export default 1", string(c.LoadState().Raw))
				require.Nil(t, c.LoadState().Error)
			},
		},
		{
			name: "a changed script keeps its references",
			test: func(t *testing.T) {
				const script = "foo://script.js"
				wt := newWatcherTest(t, &static.Config{})
				wt.send(script, "v1")
				c := wt.next(wt.loaded, script).Config
				module := wt.config("foo://module.js", "module")
				dynamic.AddRef(c, module)

				wt.send(script, "v2")
				wt.next(wt.loaded, script)

				require.Equal(t, []*dynamic.Config{module}, c.Refs.List(false))
			},
		},
		{
			name: "a changed script doesn't keep the error of its old content",
			test: func(t *testing.T) {
				const script = "foo://script.js"
				wt := newWatcherTest(t, &static.Config{})
				wt.send(script, "v1")
				c := wt.next(wt.loaded, script).Config
				c.BeginLoad().ScriptFailed("TEST", 1)

				wt.send(script, "v2")
				wt.next(wt.loaded, script)

				require.Nil(t, c.LoadState().Error)
				require.Equal(t, "v2", string(c.LoadState().Raw))
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) { tc.test(t) })
	}
}

// delete sends what a provider sends for a removed file.
func (wt *watcherTest) delete(path string) {
	wt.m.Lock()
	delete(wt.files, path)
	wt.m.Unlock()

	wt.ch <- dynamic.ConfigEvent{Name: path, Event: dynamic.Delete}
}

// requireLinked waits until parent is loaded without error and references the config that the
// watcher has for path, with the given content.
func (wt *watcherTest) requireLinked(parent *dynamic.Config, path, data string) {
	wt.t.Helper()
	require.EventuallyWithT(wt.t, func(t *assert.CollectT) {
		state := parent.LoadState()
		assert.Nil(t, state.Error)
		refs := parent.Refs.List(false)
		if !assert.Len(t, refs, 1) {
			return
		}
		assert.False(t, refs[0].Deleted())
		current, err := wt.watcher.Read(mustParse(path), nil)
		assert.NoError(t, err)
		// not assert.Same: its message reads the whole config, which others write
		assert.True(t, current == refs[0], "the reference is not the current config")
		assert.Equal(t, data, string(refs[0].LoadState().Raw))
	}, 2*time.Second, time.Millisecond)
}

// requireReloads changes the referenced file and waits until that loads parent again.
func (wt *watcherTest) requireReloads(parent *dynamic.Config, path, data string) {
	wt.t.Helper()
	before := parent.LoadState()
	time.Sleep(2 * time.Millisecond) // the times must differ
	wt.add(path, data)
	wt.send(path, data)
	require.Eventually(wt.t, func() bool {
		return parent.LoadState().Info.Time.After(before.Info.Time)
	}, 2*time.Second, time.Millisecond, "parent is not loaded again")
	wt.requireLinked(parent, path, data)
}

func TestConfigWatcher_DeletedReference(t *testing.T) {
	const parent, child = "foo://parent.yml", "foo://child.yml"
	setup := func(t *testing.T) (*watcherTest, *dynamic.Config) {
		wt := newWatcherTest(t, &static.Config{})
		wt.add(child, content("v1"))
		wt.send(parent, content("good")+"ref: "+child+"\n")
		return wt, wt.next(wt.loaded, parent).Config
	}

	t.Run("restoring the file loads the parent again", func(t *testing.T) {
		wt, p := setup(t)
		old := p.Refs.List(false)[0]

		wt.delete(child)
		wt.next(wt.failed, parent)
		require.Contains(t, p.LoadState().Error.Message, child)
		require.Empty(t, p.Refs.List(true), "a deleted file is no reference")

		wt.add(child, content("v2"))
		wt.send(child, content("v2"))

		wt.requireLinked(p, child, content("v2"))
		require.Empty(t, old.Listeners.List()[1:], "the deleted config keeps no listener of the parent")
		wt.requireReloads(p, child, content("v3"))
	})

	t.Run("replaced, the parent reads the new file before its event", func(t *testing.T) {
		wt, p := setup(t)

		wt.add(child, content("v2"))
		wt.ch <- dynamic.ConfigEvent{Name: child, Event: dynamic.Delete}
		wt.requireLinked(p, child, content("v2"))

		wt.send(child, content("v2"))
		wt.requireReloads(p, child, content("v3"))
	})

	t.Run("replaced at once", func(t *testing.T) {
		for i := 0; i < 20; i++ {
			wt, p := setup(t)
			old := p.Refs.List(false)[0]

			wt.add(child, content("v2"))
			wt.ch <- dynamic.ConfigEvent{Name: child, Event: dynamic.Delete}
			wt.send(child, content("v2"))

			require.Eventually(t, func() bool {
				refs := p.Refs.List(false)
				return old.Deleted() && len(refs) == 1 && refs[0] != old
			}, 2*time.Second, time.Millisecond)
			wt.requireLinked(p, child, content("v2"))
			wt.requireReloads(p, child, content("v3"))
		}
	})

	t.Run("a deleted parent doesn't come back", func(t *testing.T) {
		wt, _ := setup(t)
		wt.delete(child)
		wt.next(wt.failed, parent)
		wt.delete(parent)
		wt.next(wt.loaded, parent)

		wt.add(child, content("v2"))
		wt.send(child, content("v2"))
		wt.next(wt.loaded, child)
		wt.sync()

		for _, events := range []chan dynamic.ConfigEvent{wt.loaded, wt.failed} {
			for len(events) > 0 {
				require.NotEqual(t, parent, (<-events).Config.Info.Path())
			}
		}
	})

	t.Run("a file created again at once is kept", func(t *testing.T) {
		wt := newWatcherTest(t, &static.Config{})
		wt.send(child, content("v1"))
		wt.next(wt.loaded, child)

		for i := 0; i < 100; i++ {
			wt.ch <- dynamic.ConfigEvent{Name: child, Event: dynamic.Delete}
			wt.send(child, content("v1"))
			wt.sync()

			c, err := wt.watcher.Read(mustParse(child), nil)
			require.NoError(t, err, "the watcher has forgotten the file")
			require.False(t, c.Deleted())
		}
	})
}
