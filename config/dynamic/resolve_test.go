package dynamic_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"net/url"
	"path"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestResolve(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T)
	}{
		{
			name: "invalid ref",
			test: func(t *testing.T) {
				r := dynamic.Reference[*ref]{Ref: ":80"}
				_, err := r.Resolve(&dynamic.Config{}, &dynamictest.Reader{})
				require.Error(t, err)
				require.EqualError(t, err, "resolve reference ':80' failed: parse \":80\": missing protocol scheme")
			},
		},
		{
			name: "resolve local reference root",
			test: func(t *testing.T) {
				type v struct {
					Foo string
				}
				s := v{Foo: "foo"}

				r := dynamic.Reference[v]{Ref: "#/"}
				result, err := r.Resolve(dynamictest.NewConfig(s), &dynamictest.Reader{})

				require.NoError(t, err)
				require.Equal(t, s, result)
			},
		},
		{
			name: "resolve local reference",
			test: func(t *testing.T) {
				s := struct {
					Foo string
				}{Foo: "foo"}

				r := dynamic.Reference[string]{Ref: "#/foo"}
				result, err := r.Resolve(dynamictest.NewConfig(s), &dynamictest.Reader{})

				require.NoError(t, err)
				require.Equal(t, "foo", result)
			},
		},
		{
			name: "resolve local nested reference map",
			test: func(t *testing.T) {
				s := struct {
					Foo map[string]string
				}{Foo: map[string]string{"bar": "bar"}}

				r := dynamic.Reference[string]{Ref: "#/foo/bar"}
				result, err := r.Resolve(dynamictest.NewConfig(s), &dynamictest.Reader{})

				require.NoError(t, err)
				require.Equal(t, "bar", result)
			},
		},
		{
			name: "resolve local containing a slash",
			test: func(t *testing.T) {
				s := struct {
					Foo map[string]string
				}{Foo: map[string]string{"/bar": "bar"}}

				r := dynamic.Reference[string]{Ref: "#/foo/~1bar"}
				result, err := r.Resolve(dynamictest.NewConfig(s), &dynamictest.Reader{})

				require.NoError(t, err)
				require.Equal(t, "bar", result)
			},
		},
		{
			name: "resolve local containing a ~",
			test: func(t *testing.T) {
				s := struct {
					Foo map[string]string
				}{Foo: map[string]string{"~bar": "bar"}}

				r := dynamic.Reference[string]{Ref: "#/foo/~0bar"}
				result, err := r.Resolve(dynamictest.NewConfig(s), &dynamictest.Reader{})

				require.NoError(t, err)
				require.Equal(t, "bar", result)
			},
		},
		{
			name: "resolve local map entry not found",
			test: func(t *testing.T) {
				s := map[string]string{}

				r := dynamic.Reference[string]{Ref: "#/foo"}
				_, err := r.Resolve(dynamictest.NewConfig(s), &dynamictest.Reader{})

				require.Error(t, err)
				require.EqualError(t, err, "resolve reference '#/foo' failed: path element 'foo' not found")
			},
		},
		{
			name: "resolve local map when value is ref wrapper",
			test: func(t *testing.T) {
				type ref struct {
					Value string
				}
				s := map[string]ref{"foo": {Value: "foo"}}

				r := dynamic.Reference[ref]{Ref: "#/foo"}
				resolved, err := r.Resolve(dynamictest.NewConfig(s), &dynamictest.Reader{})

				require.NoError(t, err)
				require.Equal(t, "foo", resolved.Value)
			},
		},
		{
			name: "resolve local nested reference struct",
			test: func(t *testing.T) {
				type n struct {
					Bar string
				}
				s := struct {
					Foo n
				}{Foo: n{Bar: "bar"}}

				r := dynamic.Reference[string]{Ref: "#/foo/bar"}
				result, err := r.Resolve(dynamictest.NewConfig(s), &dynamictest.Reader{})

				require.NoError(t, err)
				require.Equal(t, "bar", result)
			},
		},
		{
			name: "resolve local nested reference struct with pointer",
			test: func(t *testing.T) {
				v := "bar"
				type n struct {
					Bar interface{}
				}
				s := struct {
					Foo n
				}{Foo: n{Bar: &v}}

				r := dynamic.Reference[string]{Ref: "#/foo/bar"}
				result, err := r.Resolve(dynamictest.NewConfig(s), &dynamictest.Reader{})

				require.NoError(t, err)
				require.Equal(t, "bar", result)
			},
		},
		{
			name: "resolve local struct field not found",
			test: func(t *testing.T) {
				s := struct{}{}

				r := dynamic.Reference[string]{Ref: "#/foo"}
				_, err := r.Resolve(dynamictest.NewConfig(s), &dynamictest.Reader{})

				require.Error(t, err)
				require.EqualError(t, err, "resolve reference '#/foo' failed: path element 'foo' not found")
			},
		},
		{
			name: "resolve local struct when field is ref wrapper",
			test: func(t *testing.T) {
				type ref struct {
					Value string
					Ref   interface{}
				}
				s := struct {
					Foo ref
				}{Foo: ref{Value: "foo"}}

				r := dynamic.Reference[*ref]{Ref: "#/foo"}
				result, err := r.Resolve(dynamictest.NewConfig(s), &dynamictest.Reader{})

				require.NoError(t, err)
				require.Equal(t, "foo", result.Value)
			},
		},
		{
			name: "resolve local struct when field is ref wrapper but nil value",
			test: func(t *testing.T) {
				type ref struct {
					Value interface{}
					Ref   interface{}
				}
				s := struct {
					Foo ref
				}{Foo: ref{Value: nil}}

				r := dynamic.Reference[*ref]{Ref: "#/foo"}
				result, err := r.Resolve(dynamictest.NewConfig(s), &dynamictest.Reader{})
				require.NoError(t, err)
				require.Nil(t, result.Value)
			},
		},
		{
			name: "resolve local struct when field is ref wrapper and pointer",
			test: func(t *testing.T) {
				v := "foo"
				type ref struct {
					Value interface{}
					Ref   interface{}
				}
				s := struct {
					Foo ref
				}{Foo: ref{Value: &v}}

				r := dynamic.Reference[*ref]{Ref: "#/foo"}
				result, err := r.Resolve(dynamictest.NewConfig(s), &dynamictest.Reader{})

				require.NoError(t, err)
				require.Equal(t, "foo", *result.Value.(*string))
			},
		},
		{
			name: "resolve local nested struct with ref wrapper",
			test: func(t *testing.T) {
				type ref struct {
					Value map[string]string
				}
				s := struct {
					Foo ref
				}{Foo: ref{Value: map[string]string{"bar": "bar"}}}

				r := dynamic.Reference[string]{Ref: "#/foo/bar"}
				result, err := r.Resolve(dynamictest.NewConfig(s), &dynamictest.Reader{})

				require.NoError(t, err)
				require.Equal(t, "bar", result)
			},
		},
		{
			name: "resolve local reference float but int",
			test: func(t *testing.T) {
				s := struct {
					Foo int
				}{Foo: 12}

				r := dynamic.Reference[float32]{Ref: "#/foo"}
				_, err := r.Resolve(dynamictest.NewConfig(s), &dynamictest.Reader{})

				require.Error(t, err)
				require.EqualError(t, err, "resolve reference '#/foo' failed: expected type float32, got int")
			},
		},
		{
			name: "resolve local reference pointer to struct",
			test: func(t *testing.T) {
				type v struct {
					Value string
				}
				s := struct {
					Foo *v
				}{Foo: &v{Value: "foo"}}

				r := dynamic.Reference[v]{Ref: "#/foo"}
				result, err := r.Resolve(dynamictest.NewConfig(s), &dynamictest.Reader{})

				require.NoError(t, err)
				require.Equal(t, "foo", result.Value)
			},
		},
		{
			name: "resolve local reference value is map",
			test: func(t *testing.T) {
				s := struct {
					Foo map[string]string
				}{Foo: map[string]string{"foo": "foo"}}

				r := dynamic.Reference[map[string]string]{Ref: "#/foo"}
				result, err := r.Resolve(dynamictest.NewConfig(s), &dynamictest.Reader{})

				require.NoError(t, err)
				require.Contains(t, result, "foo")
			},
		},
		{
			name: "resolve local reference value implements PathResolver",
			test: func(t *testing.T) {
				s := struct {
					Foo *pathResolver
				}{Foo: &pathResolver{resolve: func(token string) (interface{}, error) {
					return "foo", nil
				}}}

				r := dynamic.Reference[string]{Ref: "#/foo"}
				result, err := r.Resolve(dynamictest.NewConfig(s), &dynamictest.Reader{})

				require.NoError(t, err)
				require.Contains(t, result, "foo")
			},
		},
		{
			name: "resolve local reference value implements PathResolver but returns error",
			test: func(t *testing.T) {
				s := struct {
					Foo *pathResolver
				}{Foo: &pathResolver{resolve: func(token string) (interface{}, error) {
					return nil, fmt.Errorf("TEST ERROR")
				}}}

				r := dynamic.Reference[string]{Ref: "#/foo"}
				_, err := r.Resolve(dynamictest.NewConfig(s), &dynamictest.Reader{})

				require.Error(t, err)
				require.EqualError(t, err, "resolve reference '#/foo' failed: TEST ERROR")
			},
		},
		{
			name: "resolve local reference nested with PathResolver",
			test: func(t *testing.T) {
				s := struct {
					Foo *pathResolver
				}{Foo: &pathResolver{resolve: func(token string) (interface{}, error) {
					require.Equal(t, "bar", token)
					return "foo", nil
				}}}

				r := dynamic.Reference[string]{Ref: "#/foo/bar"}
				result, err := r.Resolve(dynamictest.NewConfig(s), &dynamictest.Reader{})

				require.NoError(t, err)
				require.Contains(t, result, "foo")
			},
		},
		{
			name: "resolve local reference nested with PathResolver but error",
			test: func(t *testing.T) {
				s := struct {
					Foo *pathResolver
				}{Foo: &pathResolver{resolve: func(token string) (interface{}, error) {
					return nil, fmt.Errorf("TEST ERROR")
				}}}

				r := dynamic.Reference[string]{Ref: "#/foo/bar"}
				_, err := r.Resolve(dynamictest.NewConfig(s), &dynamictest.Reader{})

				require.Error(t, err)
				require.EqualError(t, err, "resolve reference '#/foo/bar' failed: TEST ERROR")
			},
		},
		{
			name: "resolve local reference nested with Converter",
			test: func(t *testing.T) {
				s := struct {
					Foo *converter
				}{
					Foo: &converter{
						convert: func(interface{}) (interface{}, error) {
							return "foo", nil
						},
					},
				}

				r := dynamic.Reference[string]{Ref: "#/foo"}
				result, err := r.Resolve(dynamictest.NewConfig(s), &dynamictest.Reader{})

				require.NoError(t, err)
				require.Contains(t, result, "foo")
			},
		},
		{
			name: "resolve global reference",
			test: func(t *testing.T) {
				reader := dynamictest.ReaderFunc(func(u *url.URL, v any) (*dynamic.Config, error) {
					require.Equal(t, "https://foo.bar", u.String())
					return dynamictest.NewConfig("foo"), nil
				})

				r := dynamic.Reference[string]{Ref: "https://foo.bar"}
				result, err := r.Resolve(&dynamic.Config{Info: dynamictest.NewConfigInfo()}, reader)

				require.NoError(t, err)
				require.Equal(t, "foo", result)
			},
		},
		{
			name: "resolve global reference but not found",
			test: func(t *testing.T) {
				reader := dynamictest.ReaderFunc(func(u *url.URL, v any) (*dynamic.Config, error) {
					return nil, fmt.Errorf("TESTING ERROR")
				})

				r := dynamic.Reference[string]{Ref: "https://foo.bar"}
				_, err := r.Resolve(&dynamic.Config{Info: dynamictest.NewConfigInfo()}, reader)

				require.Error(t, err)
				require.EqualError(t, err, "resolve reference 'https://foo.bar' failed: TESTING ERROR")
			},
		},
		{
			name: "resolve global reference with fragment",
			test: func(t *testing.T) {
				type value struct {
					Foo string
				}

				reader := dynamictest.ReaderFunc(func(u *url.URL, v any) (*dynamic.Config, error) {
					return dynamictest.NewConfig(value{Foo: "foo"}), nil
				})
				cfg := dynamictest.NewConfig(&value{}, dynamictest.WithInfo(dynamictest.NewConfigInfo()))

				r := dynamic.Reference[string]{Ref: "https://foo.bar#/foo"}
				result, err := r.Resolve(cfg, reader)

				require.NoError(t, err)
				require.Equal(t, "foo", result)
			},
		},
		{
			name: "resolve global reference with fragment but error",
			test: func(t *testing.T) {
				type value struct {
					Foo string
				}

				reader := dynamictest.ReaderFunc(func(u *url.URL, v any) (*dynamic.Config, error) {
					return dynamictest.NewConfig(value{Foo: "foo"}), nil
				})
				cfg := dynamictest.NewConfig(&value{}, dynamictest.WithInfo(dynamictest.NewConfigInfo()))

				r := dynamic.Reference[string]{Ref: "https://foo.bar#/bar"}
				_, err := r.Resolve(cfg, reader)

				require.Error(t, err)
				require.EqualError(t, err, "resolve reference 'https://foo.bar#/bar' failed: path element 'bar' not found")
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

type pathResolver struct {
	resolve func(token string) (interface{}, error)
}

func (p *pathResolver) Resolve(token string) (interface{}, error) {
	return p.resolve(token)
}

type converter struct {
	convert func(i interface{}) (interface{}, error)
}

func (c *converter) ConvertTo(i interface{}) (interface{}, error) {
	return c.convert(i)
}

// refList references the root of each file it lists.
type refList struct {
	Files []string `json:"files"`
}

func (l *refList) Parse(c *dynamic.Config, reader dynamic.Reader) error {
	for _, file := range l.Files {
		r := dynamic.Reference[any]{Ref: file}
		if _, err := r.Resolve(c, reader); err != nil {
			return err
		}
	}
	return nil
}

// lazyRef is a reference that is only followed when it is resolved itself.
type lazyRef struct {
	Ref string
}

func (l *lazyRef) Parse(c *dynamic.Config, reader dynamic.Reader) error {
	r := dynamic.Reference[any]{Ref: l.Ref}
	_, err := r.Resolve(c, reader)
	return err
}

func TestResolve_References(t *testing.T) {
	newConfig := func(name string, data any) *dynamic.Config {
		return dynamictest.NewConfig(data, dynamictest.WithInfo(dynamictest.NewConfigInfo(dynamictest.WithUrl("file:///"+name))))
	}
	readerOf := func(broken string, configs ...*dynamic.Config) dynamic.Reader {
		return dynamictest.ReaderFunc(func(u *url.URL, _ any) (*dynamic.Config, error) {
			for _, c := range configs {
				if c.Info.Url.String() == u.String() {
					if u.Path == "/"+broken {
						return c, fmt.Errorf("TEST ERROR")
					}
					return c, nil
				}
			}
			return nil, dynamictest.NotFound
		})
	}
	// load parses raw as the config watcher does
	load := func(c *dynamic.Config, raw string, reader dynamic.Reader) error {
		c.Raw = []byte(raw)
		l := c.BeginLoad()
		err := dynamic.Parse(c, reader)
		if err != nil {
			l.Failed(err.Error(), 0)
			return err
		}
		l.Succeeded()
		return nil
	}

	testcases := []struct {
		name string
		test func(t *testing.T)
	}{
		{
			name: "removed $ref is no longer a reference",
			test: func(t *testing.T) {
				a, b := newConfig("a.json", map[string]any{}), newConfig("b.json", map[string]any{})
				c := newConfig("main.json", &refList{})
				reader := readerOf("", a, b)
				require.NoError(t, load(c, `{"files": ["file:///a.json", "file:///b.json"]}`, reader))

				require.NoError(t, load(c, `{"files": ["file:///b.json"]}`, reader))

				require.Equal(t, []*dynamic.Config{b}, c.Refs.List(false))
				require.Empty(t, a.Listeners.List())
			},
		},
		{
			name: "failed load keeps the references",
			test: func(t *testing.T) {
				a, b := newConfig("a.json", map[string]any{}), newConfig("b.json", map[string]any{})
				c := newConfig("main.json", &refList{})
				reader := readerOf("", a, b)
				require.NoError(t, load(c, `{"files": ["file:///a.json", "file:///b.json"]}`, reader))

				require.Error(t, load(c, `{"files": ["file:///missing.json"]}`, reader))

				require.ElementsMatch(t, []*dynamic.Config{a, b}, c.Refs.List(false))
			},
		},
		{
			name: "a reference with an error is kept, so that fixing it reloads the file",
			test: func(t *testing.T) {
				a := newConfig("a.json", nil)
				c := newConfig("main.json", &refList{})
				changes := 0
				c.Listeners.Add("test", func(dynamic.ConfigEvent) { changes++ })

				require.Error(t, load(c, `{"files": ["file:///a.json"]}`, readerOf("a.json", a)))

				require.Equal(t, []*dynamic.Config{a}, c.Refs.List(false))
				a.Listeners.Invoke(dynamic.ConfigEvent{Config: a, Event: dynamic.Update})
				require.Equal(t, 1, changes)
			},
		},
		{
			name: "nested reference of a referenced file is registered on that file",
			test: func(t *testing.T) {
				nested := newConfig("nested.json", map[string]any{})
				// the parse of the referenced file does not follow the reference of its item
				referenced := newConfig("a.json", &struct{ Item *lazyRef }{Item: &lazyRef{Ref: "nested.json"}})

				r := dynamic.Reference[*lazyRef]{Ref: "file:///a.json#/item"}
				c := newConfig("main.json", &struct{}{})
				_, err := r.Resolve(c, readerOf("", referenced, nested))
				require.NoError(t, err)

				require.Equal(t, []*dynamic.Config{nested}, referenced.Refs.List(false))
				require.ElementsMatch(t, []*dynamic.Config{referenced, nested}, c.Refs.List(true))
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			tc.test(t)
		})
	}
}

// node is a value with the references it follows when it is parsed. It counts how often it is parsed.
type node struct {
	// Refs are references to nodes, an error of one of them doesn't stop the others
	Refs []string
	// DynamicRef is a $dynamicRef to a node
	DynamicRef string `json:"$dynamicRef,omitempty"`
	// DynamicAnchor is the name that the node has as $dynamicAnchor
	DynamicAnchor string
	// Scope opens a scope while the node is parsed, in which Anchor is the anchor "A"
	Scope  string
	Anchor *node
	// Child is parsed with the node
	Child *node
	// Name is counted by parsed(), the copies of a node have the same one
	Name string

	parses int
}

// parseCounts are the parses by the name of the node. Published data is never parsed again, a value is
// completed in a copy of its file, so the copy is not the node that a test holds.
var parseCounts = struct {
	sync.Mutex
	byName map[string]int
	byNode map[*node]int
}{byName: map[string]int{}, byNode: map[*node]int{}}

// mostParsedNode is how often the node that was parsed most often is parsed. A node that is parsed twice
// is written twice, also if it is in use after the first parse.
func mostParsedNode() int {
	parseCounts.Lock()
	defer parseCounts.Unlock()
	most := 0
	for _, n := range parseCounts.byNode {
		most = max(most, n)
	}
	return most
}

func parsed(name string) int {
	parseCounts.Lock()
	defer parseCounts.Unlock()
	return parseCounts.byName[name]
}

func (n *node) Parse(c *dynamic.Config, reader dynamic.Reader) error {
	n.parses++
	parseCounts.Lock()
	parseCounts.byName[n.Name]++
	parseCounts.byNode[n]++
	parseCounts.Unlock()
	c.Scope().OpenIfNeeded(c.Info.Path())
	if n.DynamicAnchor != "" {
		if err := c.Scope().SetDynamic(n.DynamicAnchor, n); err != nil {
			return err
		}
	}
	if n.Scope != "" {
		c.OpenScope(n.Scope)
		defer c.CloseScope()
		if err := c.Scope().SetLexical("A", n.Anchor); err != nil {
			return err
		}
	}

	var errs []error
	if n.Child != nil {
		errs = append(errs, n.Child.Parse(c, reader))
	}
	for _, ref := range n.Refs {
		r := dynamic.Reference[*node]{Ref: ref}
		_, err := r.Resolve(c, reader)
		errs = append(errs, err)
	}
	if n.DynamicRef != "" {
		r := dynamic.Reference[*node]{DynamicRef: n.DynamicRef}
		_, err := r.Resolve(c, reader)
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// nodes is a file with nodes by name, which it parses in the order of the names.
type nodes struct {
	Items map[string]*node
	// Walk are the names of the nodes the parse hook of the file parses, all if it is nil. Another
	// node is only parsed if a reference leads to it.
	Walk []string
}

func (n *nodes) Parse(c *dynamic.Config, reader dynamic.Reader) error {
	walk := n.Walk
	if walk == nil {
		walk = slices.Sorted(maps.Keys(n.Items))
	}
	for _, name := range walk {
		if err := n.Items[name].Parse(c, reader); err != nil {
			return err
		}
	}
	return nil
}

// testLoad is a reader of one load, like the one of the config watcher: the files that it reads are parsed
// in the same load, and a file that is being parsed gives its unfinished data.
type testLoad struct {
	res   *dynamic.Resolving
	files map[string]*dynamic.Config
}

func (l *testLoad) Resolving() *dynamic.Resolving { return l.res }

func (l *testLoad) Read(u *url.URL, v any) (*dynamic.Config, error) {
	c, ok := l.files[path.Clean(u.Path)]
	if !ok {
		return nil, dynamictest.NotFound
	}
	if unfinished := l.res.Unfinished(c); unfinished != nil {
		return unfinished, nil
	}
	if c.Data() == nil {
		return c, dynamic.ParseAs(c, v, l)
	}
	return c, nil
}

// TestResolve_ReferencesOfOneLoad covers the state that the files of one load share: the references
// that are open and the values that are resolved.
func TestResolve_ReferencesOfOneLoad(t *testing.T) {
	file := func(name string, items map[string]*node) *dynamic.Config {
		return dynamictest.NewConfig(&nodes{Items: items},
			dynamictest.WithInfo(dynamictest.NewConfigInfo(dynamictest.WithUrl("file:///"+name))))
	}
	// readerOf finds a file by its cleaned path, so that "/./a.json" is "/a.json"
	readerOf := func(files ...*dynamic.Config) dynamic.Reader {
		return dynamictest.ReaderFunc(func(u *url.URL, _ any) (*dynamic.Config, error) {
			for _, f := range files {
				if f.Info.Url.Path == path.Clean(u.Path) {
					return f, nil
				}
			}
			return nil, dynamictest.NotFound
		})
	}
	// parse parses a file with the items as the config watcher does, so the references of its nodes
	// belong to one load
	parse := func(items map[string]*node, reader dynamic.Reader) (*nodes, error) {
		raw, err := json.Marshal(&nodes{Items: items})
		require.NoError(t, err)
		main := &dynamic.Config{
			Info: dynamictest.NewConfigInfo(dynamictest.WithUrl("file:///main.json")),
			Raw:  raw,
		}
		err = dynamic.ParseAs(main, &nodes{}, reader)
		if main.Data() == nil {
			return nil, err
		}
		return main.Data().(*nodes), err
	}

	t.Run("a circle across two files ends", func(t *testing.T) {
		x := &node{Refs: []string{"file:///b.json#/items/y"}}
		y := &node{Refs: []string{"file:///a.json#/items/x"}}
		reader := readerOf(file("a.json", map[string]*node{"x": x}), file("b.json", map[string]*node{"y": y}))

		_, err := parse(map[string]*node{"root": {Refs: []string{"file:///a.json#/items/x"}}}, reader)

		require.NoError(t, err)
		require.Equal(t, 1, x.parses)
		require.Equal(t, 1, y.parses)
	})

	t.Run("a file that refers to itself by its file name", func(t *testing.T) {
		x := &node{Refs: []string{"file:///a.json#/items/y"}}
		y := &node{Refs: []string{"./a.json#/items/x"}}
		reader := readerOf(file("a.json", map[string]*node{"x": x, "y": y}))

		_, err := parse(map[string]*node{"root": {Refs: []string{"file:///a.json#/items/x"}}}, reader)

		require.NoError(t, err)
		require.Equal(t, 1, x.parses)
		require.Equal(t, 1, y.parses)
	})

	t.Run("every value is parsed once, however the file is spelled", func(t *testing.T) {
		shared := &node{}
		reader := readerOf(file("common.json", map[string]*node{"shared": shared}))

		_, err := parse(map[string]*node{"root": {Refs: []string{
			"file:///common.json#/items/shared",
			"file:///common.json#/items/shared",
			"file:///./common.json#/items/shared",
		}}}, reader)

		require.NoError(t, err)
		require.Equal(t, 1, shared.parses)
	})

	t.Run("the same reference in two files is not the same value", func(t *testing.T) {
		sharedOfA, sharedOfB := &node{}, &node{}
		reader := readerOf(
			file("a.json", map[string]*node{"first": {Refs: []string{"#/items/shared"}}, "shared": sharedOfA}),
			file("b.json", map[string]*node{"first": {Refs: []string{"#/items/shared"}}, "shared": sharedOfB}),
		)

		_, err := parse(map[string]*node{"root": {Refs: []string{"file:///a.json#/items/first", "file:///b.json#/items/first"}}}, reader)

		require.NoError(t, err)
		require.Equal(t, 1, sharedOfA.parses)
		require.Equal(t, 1, sharedOfB.parses)
	})

	t.Run("a target with a $dynamicRef is parsed for each use", func(t *testing.T) {
		shared := &node{DynamicRef: "#T"}
		reader := readerOf(file("common.json", map[string]*node{"shared": shared}))

		_, err := parse(map[string]*node{"root": {
			DynamicAnchor: "T",
			Refs:          []string{"file:///common.json#/items/shared", "file:///common.json#/items/shared"},
		}}, reader)

		require.NoError(t, err)
		require.Equal(t, 2, shared.parses)
	})

	t.Run("the same anchor name in two places is two values", func(t *testing.T) {
		items, err := parse(map[string]*node{
			"one": {Scope: "one", Anchor: &node{}, Refs: []string{"#A"}},
			"two": {Scope: "two", Anchor: &node{}, Refs: []string{"#A"}},
		}, readerOf())

		require.NoError(t, err)
		require.Equal(t, 1, items.Items["one"].Anchor.parses)
		require.Equal(t, 1, items.Items["two"].Anchor.parses)
	})

	t.Run("an error in the target is reported for every use", func(t *testing.T) {
		shared := &node{Refs: []string{"file:///missing.json#/items/x"}}
		reader := readerOf(file("common.json", map[string]*node{"shared": shared}))

		_, err := parse(map[string]*node{"root": {Refs: []string{
			"file:///common.json#/items/shared",
			"file:///common.json#/items/shared",
		}}}, reader)

		require.Error(t, err)
		require.Equal(t, 1, shared.parses)
		require.Equal(t, 2, strings.Count(err.Error(), "resolve reference 'file:///common.json#/items/shared' failed"))
	})

	// published parses a file as a load does and keeps the config, so later loads find its resolved values
	published := func(name string, items map[string]*node, walk []string, reader dynamic.Reader) *dynamic.Config {
		parseCounts.Lock()
		parseCounts.byName = map[string]int{}
		parseCounts.byNode = map[*node]int{}
		parseCounts.Unlock()
		raw, err := json.Marshal(&nodes{Items: items, Walk: walk})
		require.NoError(t, err)
		c := &dynamic.Config{
			Info: dynamictest.NewConfigInfo(dynamictest.WithUrl("file:///" + name)),
			Raw:  raw,
		}
		require.NoError(t, dynamic.ParseAs(c, &nodes{}, reader))
		return c
	}
	itemOf := func(c *dynamic.Config, name string) *node {
		return c.Data().(*nodes).Items[name]
	}
	// load is a load of a file that refers to a value of the common file
	load := func(reader dynamic.Reader, refs ...string) error {
		_, err := parse(map[string]*node{"root": {Refs: refs}}, reader)
		return err
	}
	const (
		unused = "file:///common.json#/items/unused"
		hooked = "file:///common.json#/items/hooked"
	)

	// Published data is never written. A reference completes the value in a copy of the file that the
	// version of the file keeps, and the value is only read after that.
	t.Run("a value that its file has parsed is not parsed again in the published data", func(t *testing.T) {
		common := published("common.json", map[string]*node{"hooked": {Name: "hooked"}, "unused": {}}, []string{"hooked"}, readerOf())
		reader := readerOf(common)

		require.NoError(t, load(reader, hooked))
		require.NoError(t, load(reader, hooked))

		require.Equal(t, 1, itemOf(common, "hooked").parses, "parsed by the hook of the file only")
		require.Equal(t, 2, parsed("hooked"), "once by the hook and once in the copy")
	})

	t.Run("a value that nobody has used is completed once in the copy, later loads only read it", func(t *testing.T) {
		common := published("common.json", map[string]*node{"unused": {Name: "once"}}, []string{}, readerOf())
		reader := readerOf(common)

		require.NoError(t, load(reader, unused))
		require.NoError(t, load(reader, unused))
		require.NoError(t, load(reader, unused))

		require.Equal(t, 0, itemOf(common, "unused").parses, "the published data isn't written")
		require.Equal(t, 1, parsed("once"))
	})

	t.Run("a value inside a completed value is only read", func(t *testing.T) {
		common := published("common.json", map[string]*node{"unused": {Name: "x", Child: &node{Name: "child"}}}, []string{}, readerOf())
		reader := readerOf(common)

		require.NoError(t, load(reader, unused))
		require.NoError(t, load(reader, "file:///common.json#/items/unused/child"))

		require.Equal(t, 1, parsed("child"))
	})

	t.Run("a value that reaches values in use completes them in the copy", func(t *testing.T) {
		common := published("common.json", map[string]*node{
			"hooked": {Name: "hooked-reached"},
			"unused": {Name: "unused-reaching", Refs: []string{"#/items/hooked"}},
		}, []string{"hooked"}, readerOf())
		reader := readerOf(common)

		require.NoError(t, load(reader, unused))

		require.Equal(t, 1, parsed("unused-reaching"))
		require.Equal(t, 1, itemOf(common, "hooked").parses, "the published value isn't written")
	})

	t.Run("the error of a completed value is reported for every later use", func(t *testing.T) {
		common := published("common.json", map[string]*node{
			"unused": {Name: "failing", Refs: []string{"file:///missing.json#/items/x"}},
		}, []string{}, readerOf())
		reader := readerOf(common)

		first := load(reader, unused)
		second := load(reader, unused)

		require.Error(t, first)
		require.Error(t, second)
		require.Equal(t, 1, parsed("failing"))
	})

	t.Run("a reload of the file starts with a new list and a new copy", func(t *testing.T) {
		common := published("common.json", map[string]*node{"unused": {Name: "reloaded"}}, []string{}, readerOf())
		reader := readerOf(common)
		require.NoError(t, load(reader, unused))

		require.NoError(t, dynamic.ParseAs(common, &nodes{}, reader))
		require.NoError(t, load(reader, unused))
		require.NoError(t, load(reader, unused))

		require.Equal(t, 2, parsed("reloaded"), "once for each version")
	})

	t.Run("a part of a value is completed first, then the whole value on a copy of its own", func(t *testing.T) {
		common := published("common.json", map[string]*node{"x": {Name: "x", Child: &node{Name: "child"}}}, []string{}, readerOf())
		reader := readerOf(common)

		require.NoError(t, load(reader, "file:///common.json#/items/x/child"))
		require.NoError(t, load(reader, "file:///common.json#/items/x"))
		require.Equal(t, 1, parsed("x"))
		require.Equal(t, 2, parsed("child"), "the child that is in use isn't written, the copy has its own")

		require.NoError(t, load(reader, "file:///common.json#/items/x"))
		require.NoError(t, load(reader, "file:///common.json#/items/x/child"))
		require.Equal(t, 1, parsed("x"), "the next load reads the copy of the version")
		require.Equal(t, 2, parsed("child"))
		require.Equal(t, 1, mostParsedNode(), "a node that is in use isn't parsed again")
	})

	t.Run("a part that is reached by a reference inside another value", func(t *testing.T) {
		common := published("common.json", map[string]*node{
			"x":     {Name: "x", Child: &node{Name: "child"}},
			"other": {Name: "other", Refs: []string{"#/items/x/child"}},
		}, []string{}, readerOf())
		reader := readerOf(common)

		require.NoError(t, load(reader, "file:///common.json#/items/other"))
		require.NoError(t, load(reader, "file:///common.json#/items/x"))

		require.Equal(t, 1, parsed("x"))
		require.Equal(t, 2, parsed("child"))
		require.Equal(t, 1, mostParsedNode())
	})

	t.Run("the whole value first, then a part of it", func(t *testing.T) {
		common := published("common.json", map[string]*node{"x": {Name: "x", Child: &node{Name: "child"}}}, []string{}, readerOf())
		reader := readerOf(common)

		require.NoError(t, load(reader, "file:///common.json#/items/x"))
		require.NoError(t, load(reader, "file:///common.json#/items/x/child"))

		require.Equal(t, 1, parsed("child"))
		require.Equal(t, 1, mostParsedNode())
	})

	t.Run("three levels, each completed from the bottom up", func(t *testing.T) {
		common := published("common.json", map[string]*node{
			"x": {Name: "x", Child: &node{Name: "child", Child: &node{Name: "grandchild"}}},
		}, []string{}, readerOf())
		reader := readerOf(common)

		require.NoError(t, load(reader, "file:///common.json#/items/x/child/child"))
		require.NoError(t, load(reader, "file:///common.json#/items/x/child"))
		require.NoError(t, load(reader, "file:///common.json#/items/x"))
		before := []int{parsed("x"), parsed("child"), parsed("grandchild")}
		require.Equal(t, []int{1, 2, 3}, before)

		for _, ref := range []string{"x", "x/child", "x/child/child"} {
			require.NoError(t, load(reader, "file:///common.json#/items/"+ref))
		}
		require.Equal(t, before, []int{parsed("x"), parsed("child"), parsed("grandchild")}, "nothing is parsed again")
		require.Equal(t, 1, mostParsedNode())
	})

	t.Run("a value that reaches a $dynamicRef through another file is completed again for each use", func(t *testing.T) {
		nested := published("nested.json", map[string]*node{"dyn": {Name: "dyn", DynamicRef: "#T"}}, []string{}, readerOf())
		common := published("common.json", map[string]*node{
			"x": {Name: "x", Refs: []string{"file:///nested.json#/items/dyn"}},
			"w": {Name: "w", Refs: []string{"#/items/x"}},
		}, []string{}, readerOf(nested))
		reader := readerOf(common, nested)
		loadWithAnchor := func(ref string) {
			_, err := parse(map[string]*node{"root": {DynamicAnchor: "T", Refs: []string{ref}}}, reader)
			require.NoError(t, err)
		}
		// published resets the counts, so count what the loads do
		before := parsed("x")

		loadWithAnchor("file:///common.json#/items/x")
		loadWithAnchor("file:///common.json#/items/x")
		loadWithAnchor("file:///common.json#/items/x")

		require.Equal(t, before+3, parsed("x"), "the value of the first use belongs to it, the others complete their own")

		beforeW := parsed("w")
		loadWithAnchor("file:///common.json#/items/w")
		loadWithAnchor("file:///common.json#/items/w")

		require.Equal(t, beforeW+2, parsed("w"), "a value that reaches it does the same")
		require.Equal(t, 0, itemOf(common, "x").parses, "the published data isn't written")
	})

	// x and y refer to each other, x reaches a $dynamicRef after its reference to y. Whichever of them is
	// completed first, neither is shared, because each contains the other.
	for _, order := range [][2]string{{"x", "y"}, {"y", "x"}} {
		first, second := order[0], order[1]
		t.Run("two values in a circle, one reaches a $dynamicRef: "+first+" is completed first", func(t *testing.T) {
			common := published("common.json", map[string]*node{
				"x": {Name: "x", Refs: []string{"#/items/y"}, DynamicRef: "#T"},
				"y": {Name: "y", Refs: []string{"#/items/x"}},
			}, []string{}, readerOf())
			reader := readerOf(common)
			loadWithAnchor := func(name string) {
				_, err := parse(map[string]*node{"root": {DynamicAnchor: "T", Refs: []string{"file:///common.json#/items/" + name}}}, reader)
				require.NoError(t, err)
			}

			loadWithAnchor(first)
			loadWithAnchor(second)
			loadWithAnchor(second)

			require.Equal(t, 3, parsed("x"), "completed for each use")
			require.Equal(t, 3, parsed("y"), "completed for each use")
			require.Equal(t, 0, itemOf(common, "x").parses, "the published data isn't written")
		})
	}

	// x refers to a chain of values that leads back to x, and then to z, and then it reaches what makes its
	// result private: a $dynamicRef, or a file of the load. z refers to the head of the chain, which is
	// completed by then and contains x unfinished. A later load that refers to z must not get a z that is
	// completed in the context of the first one.
	for _, reason := range []string{"a $dynamicRef", "a file of the load"} {
		for _, chain := range []int{1, 2, 4, 6} {
			t.Run(fmt.Sprintf("a value that refers to a completed value in a circle, x reaches %v, chain of %v", reason, chain), func(t *testing.T) {
				items := map[string]*node{"z": {Name: "z", Refs: []string{"#/items/c1"}}}
				names := []string{"x", "z"}
				x := &node{Name: "x", Refs: []string{"#/items/c1", "#/items/z"}}
				if reason == "a $dynamicRef" {
					x.DynamicRef = "#T"
				} else {
					x.Refs = append(x.Refs, "file:///main.json#/items/other")
				}
				items["x"] = x
				for i := 1; i <= chain; i++ {
					next := fmt.Sprintf("#/items/c%d", i+1)
					if i == chain {
						next = "#/items/x"
					}
					name := fmt.Sprintf("c%d", i)
					items[name] = &node{Name: name, Refs: []string{next}}
					names = append(names, name)
				}
				common := published("common.json", items, []string{}, readerOf())

				load := func(target string) {
					raw, err := json.Marshal(&nodes{Items: map[string]*node{
						"root":  {DynamicAnchor: "T", Refs: []string{"file:///common.json#/items/" + target}},
						"other": {Name: "other"},
					}})
					require.NoError(t, err)
					main := &dynamic.Config{Info: dynamictest.NewConfigInfo(dynamictest.WithUrl("file:///main.json")), Raw: raw}
					l := &testLoad{res: dynamic.NewResolving(), files: map[string]*dynamic.Config{"/common.json": common, "/main.json": main}}
					require.NoError(t, dynamic.ParseAs(main, &nodes{}, l))
					l.res.End()
				}
				load("x")
				load("z")
				load("z")

				for _, name := range names {
					require.Equal(t, 3, parsed(name), "%v is completed for each use", name)
				}
			})
		}
	}

	t.Run("a content that can't be parsed again is not written", func(t *testing.T) {
		raw := `{{ if env "MOKAPI_TEST_BREAK_SHARED" }}{{ fail "broken" }}{{ end }}{"items": {"unused": {"name": "broken", "refs": ["file:///missing.json#/items/x"]}}, "walk": []}`
		common := &dynamic.Config{
			Info: dynamictest.NewConfigInfo(dynamictest.WithUrl("file:///common.json.tmpl")),
			Raw:  []byte(raw),
		}
		require.NoError(t, dynamic.ParseAs(common, &nodes{}, readerOf()))
		reader := dynamictest.ReaderFunc(func(u *url.URL, _ any) (*dynamic.Config, error) { return common, nil })
		t.Setenv("MOKAPI_TEST_BREAK_SHARED", "yes")

		err := load(reader, "file:///common.json.tmpl#/items/unused")

		require.NoError(t, err, "nothing is parsed")
		require.Equal(t, 0, parsed("broken"))
		require.Equal(t, 0, itemOf(common, "unused").parses)
	})

	t.Run("a target with a $dynamicRef is parsed on a copy for each use", func(t *testing.T) {
		common := published("common.json", map[string]*node{"unused": {DynamicRef: "#T"}}, []string{}, readerOf())
		reader := readerOf(common)

		for i := 0; i < 2; i++ {
			_, err := parse(map[string]*node{"root": {DynamicAnchor: "T", Refs: []string{unused}}}, reader)
			require.NoError(t, err)
		}

		require.Equal(t, 0, itemOf(common, "unused").parses, "the published data isn't written")
	})

	t.Run("a copy that can't be made leaves the published data as it is", func(t *testing.T) {
		// the template renders the content again as it was, until the variable is set
		raw := `{{ if env "MOKAPI_TEST_BREAK" }}{{ fail "broken" }}{{ end }}{"items": {"unused": {"$dynamicRef": "#T", "refs": ["file:///missing.json#/items/x"]}}, "walk": []}`
		common := &dynamic.Config{
			Info: dynamictest.NewConfigInfo(dynamictest.WithUrl("file:///common.json.tmpl")),
			Raw:  []byte(raw),
		}
		require.NoError(t, dynamic.ParseAs(common, &nodes{}, readerOf()))
		reader := dynamictest.ReaderFunc(func(u *url.URL, _ any) (*dynamic.Config, error) { return common, nil })
		ref := "file:///common.json.tmpl#/items/unused"
		require.Error(t, load(reader, ref), "with a copy the missing file is found")

		t.Setenv("MOKAPI_TEST_BREAK", "yes")
		err := load(reader, ref)

		require.NoError(t, err, "nothing is parsed")
		require.Equal(t, 0, itemOf(common, "unused").parses)
	})
}
