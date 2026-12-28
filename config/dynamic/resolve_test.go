package dynamic_test

import (
	"fmt"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"net/url"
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
