package dynamic_test

import (
	"fmt"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestWrap(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T)
	}{
		{
			name: "wrap simple",
			test: func(t *testing.T) {
				info := dynamictest.NewConfigInfo()
				config := &dynamic.Config{Info: dynamictest.NewConfigInfo()}
				inner := config.Info

				dynamic.Wrap(info, config)

				require.Equal(t, info.Key(), config.Info.Key())
				require.Equal(t, inner.Key(), config.Info.Inner().Key())
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			tc.test(t)
		})
	}
}

func TestListeners(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T)
	}{
		{
			name: "listener add and invoke",
			test: func(t *testing.T) {
				l := dynamic.Listeners{}
				called := false
				l.Add("foo", func(event dynamic.ConfigEvent) {
					called = true
				})
				l.Invoke(dynamic.ConfigEvent{})
				require.True(t, called)
			},
		},
		{
			name: "removed listener should not be invoked",
			test: func(t *testing.T) {
				l := dynamic.Listeners{}
				called := false
				l.Add("foo", func(event dynamic.ConfigEvent) {
					called = true
				})
				l.Remove("foo")
				l.Invoke(dynamic.ConfigEvent{})
				require.False(t, called)
			},
		},
		{
			name: "remove on empty listeners does not panic",
			test: func(t *testing.T) {
				l := dynamic.Listeners{}
				require.NotPanics(t, func() { l.Remove("foo") })
			},
		},
		{
			name: "listener added while invoking is not called for that event",
			test: func(t *testing.T) {
				l := dynamic.Listeners{}
				late := false
				l.Add("first", func(event dynamic.ConfigEvent) {
					l.Add("late", func(event dynamic.ConfigEvent) { late = true })
				})
				l.Invoke(dynamic.ConfigEvent{})
				require.False(t, late)

				l.Invoke(dynamic.ConfigEvent{})
				require.True(t, late)
			},
		},
		{
			name: "list keeps insertion order",
			test: func(t *testing.T) {
				l := dynamic.Listeners{}
				var order []string
				for _, key := range []string{"a", "b", "c"} {
					l.Add(key, func(event dynamic.ConfigEvent) { order = append(order, key) })
				}
				for _, fn := range l.List() {
					fn(dynamic.ConfigEvent{})
				}
				require.Equal(t, []string{"a", "b", "c"}, order)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			tc.test(t)
		})
	}
}

// Invoke and List must not walk the listener map without the lock while Add (e.g. from AddRef
// during parsing) modifies it.
func TestListeners_ConcurrentAccess(t *testing.T) {
	for _, name := range []string{"invoke", "list"} {
		t.Run(name+" while adding listeners", func(t *testing.T) {
			l := dynamic.Listeners{}
			l.Add("first", func(dynamic.ConfigEvent) {})

			var wg sync.WaitGroup
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := 0; i < 500; i++ {
					l.Add(strconv.Itoa(i), func(dynamic.ConfigEvent) {})
				}
			}()
			for i := 0; i < 500; i++ {
				if name == "invoke" {
					l.Invoke(dynamic.ConfigEvent{})
				} else {
					_ = l.List()
				}
			}
			wg.Wait()
		})
	}
}

func TestAddRef(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T)
	}{
		{
			name: "reference is in list",
			test: func(t *testing.T) {
				parent := &dynamic.Config{Info: dynamictest.NewConfigInfo()}
				ref := &dynamic.Config{}

				dynamic.AddRef(parent, ref)

				require.Len(t, parent.Refs.List(true), 1)
				require.Equal(t, ref, parent.Refs.List(true)[0])
			},
		},
		{
			name: "same ref is added only once",
			test: func(t *testing.T) {
				parent := &dynamic.Config{Info: dynamictest.NewConfigInfo(dynamictest.WithUrl("file://parent.yaml"))}
				ref := &dynamic.Config{Info: dynamictest.NewConfigInfo(dynamictest.WithUrl("file://ref.yaml"))}

				dynamic.AddRef(parent, ref)
				dynamic.AddRef(parent, ref)

				require.Len(t, parent.Refs.List(true), 1)
			},
		},
		{
			name: "add ref itself",
			test: func(t *testing.T) {
				parent := &dynamic.Config{Info: dynamictest.NewConfigInfo()}

				dynamic.AddRef(parent, parent)

				require.Len(t, parent.Refs.List(true), 0)
			},
		},
		{
			name: "add nested references and get all references",
			test: func(t *testing.T) {
				parent := &dynamic.Config{Info: dynamictest.NewConfigInfo(dynamictest.WithUrl("file://parent.yaml"))}
				child := &dynamic.Config{Info: dynamictest.NewConfigInfo(dynamictest.WithUrl("file://child.yaml"))}
				nested := &dynamic.Config{Info: dynamictest.NewConfigInfo(dynamictest.WithUrl("file://nested.yaml"))}

				dynamic.AddRef(parent, child)
				dynamic.AddRef(child, nested)

				list := parent.Refs.List(true)
				require.Len(t, list, 2)
				require.Contains(t, list, child)
				require.Contains(t, list, nested)
			},
		},
		{
			name: "add nested references but get only first level",
			test: func(t *testing.T) {
				parent := &dynamic.Config{Info: dynamictest.NewConfigInfo(dynamictest.WithUrl("file://parent.yaml"))}
				child := &dynamic.Config{Info: dynamictest.NewConfigInfo(dynamictest.WithUrl("file://child.yaml"))}
				nested := &dynamic.Config{Info: dynamictest.NewConfigInfo(dynamictest.WithUrl("file://nested.yaml"))}

				dynamic.AddRef(parent, child)
				dynamic.AddRef(child, nested)

				list := parent.Refs.List(false)
				require.Len(t, list, 1)
				require.Contains(t, list, child)
			},
		},
		{
			name: "a deleted ref is not listed",
			test: func(t *testing.T) {
				parent := &dynamic.Config{Info: dynamictest.NewConfigInfo(dynamictest.WithUrl("file://parent.yaml"))}
				child := &dynamic.Config{Info: dynamictest.NewConfigInfo(dynamictest.WithUrl("file://child.yaml"))}

				dynamic.AddRef(parent, child)

				child.MarkDeleted()
				child.Listeners.Invoke(dynamic.ConfigEvent{Config: child, Event: dynamic.Delete})
				list := parent.Refs.List(false)
				require.Len(t, list, 0)
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tc.test(t)
		})
	}
}

func TestValidate(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T)
	}{
		{
			name: "validate is called",
			test: func(t *testing.T) {
				called := false
				v := &validatedData{
					validate: func() error {
						called = true
						return nil
					},
				}

				err := dynamic.Validate(dynamictest.NewConfig(v))

				require.True(t, called, "validate is called")
				require.NoError(t, err)
			},
		},
		{
			name: "validate returns error",
			test: func(t *testing.T) {
				v := &validatedData{
					validate: func() error {
						return fmt.Errorf("TEST ERROR")
					},
				}

				err := dynamic.Validate(dynamictest.NewConfig(v))

				require.Error(t, err)
				require.EqualError(t, err, "TEST ERROR")
			},
		},
		{
			name: "no error when validator is not implemented",
			test: func(t *testing.T) {
				v := struct {
				}{}

				err := dynamic.Validate(dynamictest.NewConfig(v))

				require.NoError(t, err)
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tc.test(t)
		})
	}
}

func TestConfigScope(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T)
	}{
		{
			name: "open and close top scope",
			test: func(t *testing.T) {
				c := &dynamic.Config{}
				c.OpenScope("foo")
				require.Equal(t, "foo", c.Scope().Name())
				c.CloseScope()
				// top scope is never closed
				require.Equal(t, "foo", c.Scope().Name())
			},
		},
		{
			name: "open and close sub scope",
			test: func(t *testing.T) {
				c := &dynamic.Config{}
				c.OpenScope("foo")
				c.OpenScope("bar")
				require.Equal(t, "bar", c.Scope().Name())
				c.CloseScope()
				require.Equal(t, "foo", c.Scope().Name())
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			tc.test(t)
		})
	}
}

func TestConfigEventText(t *testing.T) {
	require.Equal(t, "Create", dynamic.Create.String())
	require.Equal(t, "Update", dynamic.Update.String())
	require.Equal(t, "Delete", dynamic.Delete.String())
	require.Equal(t, "Chmod", dynamic.Chmod.String())
}

type validatedData struct {
	validate func() error
}

func (v *validatedData) Validate() error {
	return v.validate()
}

func TestConfig_LoadState(t *testing.T) {
	newConfig := func() *dynamic.Config {
		return &dynamic.Config{
			Info: dynamictest.NewConfigInfo(dynamictest.WithUrl("file://foo.yaml")),
			Raw:  []byte("v1"),
		}
	}
	// change simulates what the config watcher does before it loads a changed file
	change := func(c *dynamic.Config, raw string) {
		c.Raw = []byte(raw)
		c.Info.Time = c.Info.Time.Add(time.Minute)
		c.Info.Checksum = []byte(raw)
	}

	testcases := []struct {
		name string
		test func(t *testing.T)
	}{
		{
			name: "no state before a load ended",
			test: func(t *testing.T) {
				c := newConfig()
				require.Nil(t, c.LoadState())

				c.BeginLoad()

				require.Nil(t, c.LoadState())
			},
		},
		{
			name: "successful load",
			test: func(t *testing.T) {
				c := newConfig()

				c.BeginLoad().Succeeded()

				s := c.LoadState()
				require.Nil(t, s.Error)
				require.Equal(t, c.Info, s.Info)
				require.Equal(t, []byte("v1"), s.Raw)
				require.Same(t, &c.Raw[0], &s.Raw[0], "content is not copied")
			},
		},
		{
			name: "state belongs to the content of its load",
			test: func(t *testing.T) {
				c := newConfig()
				loadedAt := c.Info.Time
				load := c.BeginLoad()

				change(c, "v2")
				load.Succeeded()

				require.Equal(t, []byte("v1"), c.LoadState().Raw)
				require.Equal(t, loadedAt, c.LoadState().Info.Time)
			},
		},
		{
			name: "first load fails",
			test: func(t *testing.T) {
				c := newConfig()

				c.BeginLoad().Failed("broken", 3)

				s := c.LoadState()
				require.Equal(t, &dynamic.LoadError{Message: "broken", Line: 3}, s.Error)
				require.Equal(t, []byte("v1"), s.Raw)
			},
		},
		{
			name: "failed change keeps the time of the version in use",
			test: func(t *testing.T) {
				c := newConfig()
				activeSince := c.Info.Time
				c.BeginLoad().Succeeded()

				change(c, "v2")
				c.BeginLoad().Failed("broken", 0)

				s := c.LoadState()
				require.Equal(t, activeSince, s.Error.ActiveSince)
				require.Equal(t, c.Info.Time, s.Info.Time)
				require.Equal(t, []byte("v2"), s.Raw, "the content that was read last")
			},
		},
		{
			name: "repeated failures keep the time of the version in use",
			test: func(t *testing.T) {
				c := newConfig()
				activeSince := c.Info.Time
				c.BeginLoad().Succeeded()
				change(c, "v2")
				c.BeginLoad().Failed("broken", 0)

				change(c, "v3")
				c.BeginLoad().Failed("still broken", 0)
				// the same content again, e.g. because a reference changed
				c.BeginLoad().Failed("still broken", 0)

				require.Equal(t, activeSince, c.LoadState().Error.ActiveSince)
			},
		},
		{
			name: "invalid content is in use, there is no version from before",
			test: func(t *testing.T) {
				c := newConfig()
				// e.g. read as reference, which doesn't validate, before its own load
				c.BeginLoad().Succeeded()

				c.BeginLoad().Invalid("no title", 2)

				s := c.LoadState()
				require.Equal(t, &dynamic.LoadError{Message: "no title", Line: 2}, s.Error)
				require.True(t, s.IsInvalidButReadable())
				require.False(t, s.IsScriptError())

				c.BeginLoad().Failed("broken", 0)
				require.False(t, c.LoadState().IsInvalidButReadable())
				require.Zero(t, c.LoadState().Error.ActiveSince)
			},
		},
		{
			name: "fixed file has no error",
			test: func(t *testing.T) {
				c := newConfig()
				c.BeginLoad().Failed("broken", 1)

				change(c, "v2")
				c.BeginLoad().Succeeded()
				require.Nil(t, c.LoadState().Error)

				change(c, "v3")
				c.BeginLoad().Failed("broken", 1)
				require.Equal(t, c.Info.Time.Add(-time.Minute), c.LoadState().Error.ActiveSince)
			},
		},
		{
			name: "a published state is not modified",
			test: func(t *testing.T) {
				c := newConfig()
				c.BeginLoad().Succeeded()
				s := c.LoadState()
				info := s.Info

				change(c, "v2")
				c.BeginLoad().Failed("broken", 1)

				require.Nil(t, s.Error)
				require.Equal(t, info, s.Info)
				require.Equal(t, []byte("v1"), s.Raw)
			},
		},
		{
			name: "failed script has no version in use",
			test: func(t *testing.T) {
				c := newConfig()
				c.BeginLoad().Succeeded()

				change(c, "v2")
				c.BeginLoad().ScriptFailed("boom", 2)
				require.Equal(t, &dynamic.LoadError{Message: "boom", Line: 2}, c.LoadState().Error)

				c.BeginLoad().ScriptFailed("boom", 2)
				require.Zero(t, c.LoadState().Error.ActiveSince)
			},
		},
		{
			name: "only the newest load counts",
			test: func(t *testing.T) {
				c := newConfig()
				old := c.BeginLoad()
				change(c, "v2")
				newest := c.BeginLoad()

				old.Failed("outdated", 0)
				require.Nil(t, c.LoadState())

				newest.Succeeded()
				old.ScriptFailed("outdated", 0)
				require.Nil(t, c.LoadState().Error)
				require.Equal(t, []byte("v2"), c.LoadState().Raw)
			},
		},
		{
			name: "content published without a load keeps the references",
			test: func(t *testing.T) {
				c := newConfig()
				dynamic.AddRef(c, &dynamic.Config{Info: dynamictest.NewConfigInfo(dynamictest.WithUrl("file://ref.js"))})
				c.BeginLoad()

				c.PublishContent()

				require.Nil(t, c.LoadState().Error)
				require.Equal(t, []byte("v1"), c.LoadState().Raw)
				require.Len(t, c.Refs.List(false), 1)
			},
		},
		{
			name: "content published without a load replaces a failed load",
			test: func(t *testing.T) {
				c := newConfig()
				c.BeginLoad().Failed("broken", 1)
				change(c, "v2")

				c.PublishContent()

				require.Nil(t, c.LoadState().Error)
				require.Equal(t, []byte("v2"), c.LoadState().Raw)
			},
		},
		{
			name: "the same content published again keeps the error of a script run",
			test: func(t *testing.T) {
				c := newConfig()
				c.BeginLoad().ScriptFailed("boom", 2)

				c.PublishContent()

				require.Equal(t, "boom", c.LoadState().Error.Message)
			},
		},
		{
			name: "changed content doesn't have the error of the run before",
			test: func(t *testing.T) {
				c := newConfig()
				old := c.BeginLoad()
				old.ScriptFailed("boom", 2)
				change(c, "v2")
				c.BeginLoad()

				c.PublishContent()
				old.ScriptFailed("late", 2)

				require.Nil(t, c.LoadState().Error)
				require.Equal(t, []byte("v2"), c.LoadState().Raw)
			},
		},
		{
			name: "content published without a load doesn't end the running one",
			test: func(t *testing.T) {
				c := newConfig()
				load := c.BeginLoad()
				c.PublishContent()

				load.ScriptFailed("boom", 2)

				require.Equal(t, "boom", c.LoadState().Error.Message)
			},
		},
		{
			name: "a newer load supersedes a load",
			test: func(t *testing.T) {
				c := newConfig()
				old := c.BeginLoad()
				require.False(t, old.Superseded())

				newest := c.BeginLoad()

				require.True(t, old.Superseded())
				require.False(t, newest.Superseded())
			},
		},
		{
			name: "a load has the info of its begin",
			test: func(t *testing.T) {
				c := newConfig()
				load := c.BeginLoad()
				checksum := c.Info.Checksum

				change(c, "v2")

				require.Equal(t, checksum, load.Info().Checksum)
			},
		},
		{
			name: "failed import of a file that is loaded",
			test: func(t *testing.T) {
				c := newConfig()
				c.PublishContent()

				c.ImportFailed("broken", 3)

				require.Equal(t, &dynamic.LoadError{Message: "broken", Line: 3}, c.LoadState().Error)
				require.Equal(t, []byte("v1"), c.LoadState().Raw)
			},
		},
		{
			name: "failed import of a file without a load state",
			test: func(t *testing.T) {
				c := newConfig()

				c.ImportFailed("broken", 3)

				require.Equal(t, []byte("v1"), c.LoadState().Raw)
			},
		},
		{
			name: "a successful import removes the error of an earlier one only",
			test: func(t *testing.T) {
				c := newConfig()
				c.ImportFailed("broken", 3)
				c.ImportSucceeded()
				require.Nil(t, c.LoadState().Error)

				c.BeginLoad().ScriptFailed("boom", 2)
				c.ImportFailed("other", 1)
				c.ImportSucceeded()

				require.Equal(t, "boom", c.LoadState().Error.Message)
			},
		},
		{
			name: "content published after a failed import has no error",
			test: func(t *testing.T) {
				c := newConfig()
				c.ImportFailed("broken", 3)
				change(c, "v2")

				c.PublishContent()

				require.Nil(t, c.LoadState().Error)
			},
		},
		{
			name: "used once is used",
			test: func(t *testing.T) {
				c := newConfig()
				require.False(t, c.Used())

				c.MarkUsed()
				c.BeginLoad().Succeeded()

				require.True(t, c.Used())
			},
		},
		{
			name: "concurrent loads and readers",
			test: func(t *testing.T) {
				c := newConfig()
				var wg sync.WaitGroup
				for range 20 {
					wg.Add(2)
					go func() {
						defer wg.Done()
						c.BeginLoad().Failed("broken", 0)
					}()
					go func() {
						defer wg.Done()
						_ = c.LoadState()
					}()
				}
				wg.Wait()
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			tc.test(t)
		})
	}
}

func TestRefs_PerLoad(t *testing.T) {
	newConfig := func(url string) *dynamic.Config {
		return &dynamic.Config{Info: dynamictest.NewConfigInfo(dynamictest.WithUrl(url))}
	}

	testcases := []struct {
		name string
		test func(t *testing.T)
	}{
		{
			name: "successful load removes the references it did not use",
			test: func(t *testing.T) {
				parent, a, b := newConfig("file://parent.yaml"), newConfig("file://a.yaml"), newConfig("file://b.yaml")
				load := parent.BeginLoad()
				dynamic.AddRef(parent, a)
				dynamic.AddRef(parent, b)
				load.Succeeded()

				load = parent.BeginLoad()
				dynamic.AddRef(parent, a)
				require.Len(t, parent.Refs.List(false), 2, "nothing is removed while the load runs")
				load.Succeeded()

				require.Equal(t, []*dynamic.Config{a}, parent.Refs.List(false))
				require.Len(t, a.Listeners.List(), 1)
				require.Empty(t, b.Listeners.List())
			},
		},
		{
			name: "failed load keeps all references",
			test: func(t *testing.T) {
				for _, fail := range []func(*dynamic.Load){
					func(l *dynamic.Load) { l.Failed("broken", 0) },
					func(l *dynamic.Load) { l.ScriptFailed("broken", 0) },
				} {
					parent, a := newConfig("file://parent.yaml"), newConfig("file://a.yaml")
					load := parent.BeginLoad()
					dynamic.AddRef(parent, a)
					load.Succeeded()

					fail(parent.BeginLoad())

					require.Equal(t, []*dynamic.Config{a}, parent.Refs.List(false))
					require.Len(t, a.Listeners.List(), 1)
				}
			},
		},
		{
			name: "reference added outside of a load is kept until the next load ends",
			test: func(t *testing.T) {
				parent, a := newConfig("file://parent.yaml"), newConfig("file://a.yaml")
				parent.BeginLoad().Succeeded()

				// e.g. a script opens a file in an event handler
				dynamic.AddRef(parent, a)
				load := parent.BeginLoad()
				require.Len(t, parent.Refs.List(false), 1)
				load.Succeeded()

				require.Empty(t, parent.Refs.List(false))
				require.Empty(t, a.Listeners.List())
			},
		},
		{
			name: "an outdated load does not remove references",
			test: func(t *testing.T) {
				parent, a := newConfig("file://parent.yaml"), newConfig("file://a.yaml")
				old := parent.BeginLoad()
				newest := parent.BeginLoad()
				dynamic.AddRef(parent, a)
				newest.Succeeded()

				old.Succeeded()

				require.Equal(t, []*dynamic.Config{a}, parent.Refs.List(false))
			},
		},
		{
			name: "an outdated load does not remove while the newest one runs",
			test: func(t *testing.T) {
				parent, a := newConfig("file://parent.yaml"), newConfig("file://a.yaml")
				old := parent.BeginLoad()
				dynamic.AddRef(parent, a)
				parent.BeginLoad()

				old.Succeeded()

				require.Equal(t, []*dynamic.Config{a}, parent.Refs.List(false))
			},
		},
		{
			name: "a reference used again keeps its listener",
			test: func(t *testing.T) {
				parent, a := newConfig("file://parent.yaml"), newConfig("file://a.yaml")
				a.Info.Checksum = []byte{1}
				events := 0
				parent.Listeners.Add("test", func(dynamic.ConfigEvent) { events++ })
				load := parent.BeginLoad()
				dynamic.AddRef(parent, a)
				load.Succeeded()

				load = parent.BeginLoad()
				dynamic.AddRef(parent, a)
				load.Succeeded()

				a.Listeners.Invoke(dynamic.ConfigEvent{Config: a, Event: dynamic.Create, Checksum: []byte{1}})
				require.Equal(t, 0, events, "the version already read does not reload the parent")
				a.Listeners.Invoke(dynamic.ConfigEvent{Config: a, Event: dynamic.Update, Checksum: []byte{2}})
				require.Equal(t, 1, events)
			},
		},
		{
			name: "removed reference can be added again",
			test: func(t *testing.T) {
				parent, a := newConfig("file://parent.yaml"), newConfig("file://a.yaml")
				dynamic.AddRef(parent, a)
				parent.BeginLoad().Succeeded()
				require.Empty(t, parent.Refs.List(false))

				dynamic.AddRef(parent, a)

				require.Len(t, parent.Refs.List(false), 1)
				require.Len(t, a.Listeners.List(), 1)
			},
		},
		{
			name: "cycle lists each config once",
			test: func(t *testing.T) {
				a, b, c := newConfig("file://a.yaml"), newConfig("file://b.yaml"), newConfig("file://c.yaml")
				dynamic.AddRef(a, b)
				dynamic.AddRef(b, c)
				dynamic.AddRef(c, a)
				dynamic.AddRef(c, b)

				require.ElementsMatch(t, []*dynamic.Config{a, b, c}, a.Refs.List(true))
				require.Equal(t, []*dynamic.Config{b}, a.Refs.List(false))
			},
		},
		{
			name: "densely connected references are listed without exponential effort",
			test: func(t *testing.T) {
				var configs []*dynamic.Config
				for i := range 30 {
					configs = append(configs, newConfig(fmt.Sprintf("file://%d.yaml", i)))
				}
				for _, parent := range configs {
					for _, ref := range configs {
						dynamic.AddRef(parent, ref)
					}
				}

				require.ElementsMatch(t, configs, configs[0].Refs.List(true))
			},
		},
		{
			name: "concurrent add, load and list",
			test: func(t *testing.T) {
				parent, child := newConfig("file://parent.yaml"), newConfig("file://child.yaml")
				dynamic.AddRef(child, parent)
				var wg sync.WaitGroup
				for i := range 50 {
					ref := newConfig(fmt.Sprintf("file://%d.yaml", i))
					wg.Add(3)
					go func() {
						defer wg.Done()
						dynamic.AddRef(parent, ref)
						dynamic.AddRef(parent, child)
						dynamic.AddRef(ref, parent)
					}()
					go func() {
						defer wg.Done()
						parent.BeginLoad().Succeeded()
					}()
					go func() {
						defer wg.Done()
						parent.Refs.List(true)
					}()
				}
				wg.Wait()
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			tc.test(t)
		})
	}
}
