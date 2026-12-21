package openapi_test

import (
	"encoding/json"
	"fmt"
	"io"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/providers/openapi"
	"mokapi/providers/openapi/openapitest"
	"mokapi/providers/openapi/schema/schematest"
	"net/http"
	"net/url"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestMediaType_UnmarshalJSON(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T)
	}{
		{
			name: "simple",
			test: func(t *testing.T) {
				mt := &openapi.MediaType{}
				err := json.Unmarshal([]byte(`{ "schema": {"type": "string"}, "example": "foo", "examples": {"foo": {"summary": "foo example"}} }`), &mt)
				require.NoError(t, err)
				require.Equal(t, "string", mt.Schema.Type.String())
				require.Equal(t, "foo", mt.Example.Value)
				require.Equal(t, "foo example", mt.Examples["foo"].Value.Summary)
				require.True(t, mt.ContentType.IsEmpty())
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

func TestMediaType_UnmarshalYAML(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T)
	}{
		{
			name: "simple",
			test: func(t *testing.T) {
				mt := &openapi.MediaType{}
				err := yaml.Unmarshal([]byte(`
schema: 
  type: string
example: foo
examples: 
  foo: 
    summary: foo example`), &mt)
				require.NoError(t, err)
				require.Equal(t, "string", mt.Schema.Type.String())
				require.Equal(t, "foo", mt.Example.Value)
				require.Equal(t, "foo example", mt.Examples["foo"].Value.Summary)
				require.True(t, mt.ContentType.IsEmpty())
			},
		},
		{
			name: "response example with date-time string",
			test: func(t *testing.T) {
				mt := &openapi.MediaType{}
				err := yaml.Unmarshal([]byte(`
schema: 
  type: string
example: 2025-04-22T14:30:00Z
examples: 
  foo: 
    value: 2025-04-22T14:30:00Z`), &mt)
				require.NoError(t, err)
				require.Equal(t, "string", mt.Schema.Type.String())
				require.Equal(t, "2025-04-22T14:30:00Z", mt.Example.Value)
				require.Equal(t, "2025-04-22T14:30:00Z", mt.Examples["foo"].Value.Value)
				require.True(t, mt.ContentType.IsEmpty())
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

func TestMediaType_Parse(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T, log *test.Hook)
	}{
		{
			name: "no error",
			test: func(t *testing.T, _ *test.Hook) {
				reader := dynamictest.ReaderFunc(func(_ *url.URL, _ any) (*dynamic.Config, error) {
					return nil, nil
				})
				config := openapitest.NewConfig("3.0",
					openapitest.WithPath("/foo",
						openapitest.WithOperation(http.MethodGet,
							openapitest.WithResponse(http.StatusOK,
								openapitest.WithContent("application/json"),
							)),
					),
				)
				err := config.Parse(dynamictest.NewConfig(config, dynamictest.WithInfo(dynamic.ConfigInfo{Url: &url.URL{}})), reader)
				require.NoError(t, err)
			},
		},
		{
			name: "MediaType is nil",
			test: func(t *testing.T, _ *test.Hook) {
				reader := dynamictest.ReaderFunc(func(_ *url.URL, _ any) (*dynamic.Config, error) {
					return nil, nil
				})
				config := openapitest.NewConfig("3.0",
					openapitest.WithPath("/foo",
						openapitest.WithOperation(http.MethodGet,
							openapitest.WithResponse(http.StatusOK,
								openapitest.UseContent("application/json", nil),
							)),
					),
				)
				err := config.Parse(dynamictest.NewConfig(config, dynamictest.WithInfo(dynamic.ConfigInfo{Url: &url.URL{}})), reader)
				require.NoError(t, err)
			},
		},
		{
			name: "error by resolving schema ref",
			test: func(t *testing.T, log *test.Hook) {
				reader := dynamictest.ReaderFunc(func(_ *url.URL, _ any) (*dynamic.Config, error) {
					return nil, fmt.Errorf("TEST ERROR")
				})
				config := openapitest.NewConfig("3.0",
					openapitest.WithInfo("HTTP API", "", ""),
					openapitest.WithPath("/foo",
						openapitest.WithOperation(http.MethodGet,
							openapitest.WithResponse(http.StatusOK,
								openapitest.WithContent("application/json",

									openapitest.WithSchemaRef("foo.yml"),
								),
							),
						),
					),
				)
				err := config.Parse(dynamictest.NewConfig(config, dynamictest.WithInfo(dynamic.ConfigInfo{Url: &url.URL{}})), reader)
				require.Equal(t, logrus.Fields{"method": "GET", "api": "HTTP API", "namespace": "http", "path": "/foo"}, log.LastEntry().Data)
				require.Equal(t, "parse response '200' failed: parse content 'application/json' failed: parse schema failed: resolve reference '/foo.yml' failed: TEST ERROR", log.LastEntry().Message)
				require.Equal(t, openapi.StatusInvalid, config.Paths.Lookup("/foo").Value.Operation(http.MethodGet).Status)
				require.NoError(t, err)
			},
		},
		{
			name: "error by resolving example ref",
			test: func(t *testing.T, log *test.Hook) {
				reader := dynamictest.ReaderFunc(func(_ *url.URL, _ any) (*dynamic.Config, error) {
					return nil, fmt.Errorf("TEST ERROR")
				})
				config := openapitest.NewConfig("3.0",
					openapitest.WithInfo("HTTP API", "", ""),
					openapitest.WithPath("/foo",
						openapitest.WithOperation(http.MethodGet,
							openapitest.WithResponse(http.StatusOK,
								openapitest.UseContent("application/json",
									&openapi.MediaType{Examples: map[string]*openapi.ExampleRef{"foo": {Reference: dynamic.Reference[*openapi.ExampleRef]{Ref: "foo.yml"}}}},
								),
							),
						),
					),
				)
				err := config.Parse(dynamictest.NewConfig(config, dynamictest.WithInfo(dynamic.ConfigInfo{Url: &url.URL{}})), reader)
				require.Equal(t, logrus.Fields{"method": "GET", "api": "HTTP API", "namespace": "http", "path": "/foo"}, log.LastEntry().Data)
				require.Equal(t, "parse response '200' failed: parse content 'application/json' failed: parse example 'foo' failed: resolve reference '/foo.yml' failed: TEST ERROR", log.LastEntry().Message)
				require.Equal(t, openapi.StatusInvalid, config.Paths.Lookup("/foo").Value.Operation(http.MethodGet).Status)
				require.NoError(t, err)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			logrus.SetOutput(io.Discard)
			hook := test.NewGlobal()
			tc.test(t, hook)
		})
	}
}

func TestConfig_Patch_MediaType(t *testing.T) {
	testcases := []struct {
		name    string
		configs []*openapi.Config
		test    func(t *testing.T, result *openapi.Config)
	}{
		{
			name: "patch is nil",
			configs: []*openapi.Config{
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation(
						"post",
						openapitest.WithResponse(200, openapitest.WithContent("text/plain")),
					),
				),
				),
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation(
						"post",
						openapitest.WithResponse(200, openapitest.UseContent("text/html", nil)),
					),
				),
				),
			},
			test: func(t *testing.T, result *openapi.Config) {
				res := result.Paths.Lookup("/foo").Value.Post.Responses.GetResponse(200)
				require.Len(t, res.Content, 2)
				require.NotNil(t, res.Content["text/plain"])
				require.Nil(t, res.Content["text/html"])
			},
		},
		{
			name: "add schema",
			configs: []*openapi.Config{
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation(
						"post",
						openapitest.WithResponse(200, openapitest.WithContent("text/html")),
					),
				),
				),
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation(
						"post",
						openapitest.WithResponse(200, openapitest.UseContent("text/html", &openapi.MediaType{Schema: schematest.New("string")})),
					),
				),
				),
			},
			test: func(t *testing.T, result *openapi.Config) {
				res := result.Paths.Lookup("/foo").Value.Post.Responses.GetResponse(200)
				mt := res.Content["text/html"]
				require.Equal(t, "string", mt.Schema.Type.String())
			},
		},
		{
			name: "patch schema",
			configs: []*openapi.Config{
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation(
						"post",
						openapitest.WithResponse(200, openapitest.UseContent("text/html", &openapi.MediaType{Schema: schematest.New("string")})),
					),
				),
				),
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation(
						"post",
						openapitest.WithResponse(200, openapitest.UseContent("text/html", &openapi.MediaType{Schema: schematest.New("object")})),
					),
				),
				),
			},
			test: func(t *testing.T, result *openapi.Config) {
				res := result.Paths.Lookup("/foo").Value.Post.Responses.GetResponse(200)
				mt := res.Content["text/html"]
				require.Equal(t, "[string, object]", mt.Schema.Type.String())
			},
		},
		{
			name: "add example",
			configs: []*openapi.Config{
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation(
						"post",
						openapitest.WithResponse(200, openapitest.WithContent("text/html")),
					),
				),
				),
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation(
						"post",
						openapitest.WithResponse(200, openapitest.UseContent("text/html", &openapi.MediaType{Example: &openapi.ExampleValue{Value: "foo"}})),
					),
				),
				),
			},
			test: func(t *testing.T, result *openapi.Config) {
				res := result.Paths.Lookup("/foo").Value.Post.Responses.GetResponse(200)
				mt := res.Content["text/html"]
				require.Equal(t, "foo", mt.Example.Value)
			},
		},
		{
			name: "patch example",
			configs: []*openapi.Config{
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation(
						"post",
						openapitest.WithResponse(200, openapitest.UseContent("text/html", &openapi.MediaType{Example: &openapi.ExampleValue{Value: "foo"}})),
					),
				),
				),
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation(
						"post",
						openapitest.WithResponse(200, openapitest.UseContent("text/html", &openapi.MediaType{Example: &openapi.ExampleValue{Value: "bar"}})),
					),
				),
				),
			},
			test: func(t *testing.T, result *openapi.Config) {
				res := result.Paths.Lookup("/foo").Value.Post.Responses.GetResponse(200)
				mt := res.Content["text/html"]
				require.Equal(t, "bar", mt.Example.Value)
			},
		},
		{
			name: "patch example is nil",
			configs: []*openapi.Config{
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation(
						"post",
						openapitest.WithResponse(200, openapitest.UseContent("text/html", &openapi.MediaType{Example: &openapi.ExampleValue{Value: "foo"}})),
					),
				),
				),
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation(
						"post",
						openapitest.WithResponse(200, openapitest.UseContent("text/html", &openapi.MediaType{Example: nil})),
					),
				),
				),
			},
			test: func(t *testing.T, result *openapi.Config) {
				res := result.Paths.Lookup("/foo").Value.Post.Responses.GetResponse(200)
				mt := res.Content["text/html"]
				require.Equal(t, "foo", mt.Example.Value)
			},
		},
		{
			name: "add examples",
			configs: []*openapi.Config{
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation(
						"post",
						openapitest.WithResponse(200, openapitest.WithContent("text/html")),
					),
				),
				),
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation(
						"post",
						openapitest.WithResponse(200, openapitest.UseContent("text/html", &openapi.MediaType{
							Examples: map[string]*openapi.ExampleRef{"foo": {Value: &openapi.Example{Value: "foo"}}},
						})),
					),
				),
				),
			},
			test: func(t *testing.T, result *openapi.Config) {
				res := result.Paths.Lookup("/foo").Value.Post.Responses.GetResponse(200)
				mt := res.Content["text/html"]
				require.Equal(t, "foo", mt.Examples["foo"].Value.Value)
			},
		},
		{
			name: "patch examples foo",
			configs: []*openapi.Config{
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation(
						"post",
						openapitest.WithResponse(200, openapitest.UseContent("text/html", &openapi.MediaType{
							Examples: map[string]*openapi.ExampleRef{"foo": {Value: &openapi.Example{Value: "foo"}}},
						})),
					),
				),
				),
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation(
						"post",
						openapitest.WithResponse(200, openapitest.UseContent("text/html", &openapi.MediaType{
							Examples: map[string]*openapi.ExampleRef{"foo": {Value: &openapi.Example{Value: "bar"}}},
						})),
					),
				),
				),
			},
			test: func(t *testing.T, result *openapi.Config) {
				res := result.Paths.Lookup("/foo").Value.Post.Responses.GetResponse(200)
				mt := res.Content["text/html"]
				require.Equal(t, "bar", mt.Examples["foo"].Value.Value)
			},
		},
		{
			name: "patch example is nil",
			configs: []*openapi.Config{
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation(
						"post",
						openapitest.WithResponse(200, openapitest.UseContent("text/html", &openapi.MediaType{
							Examples: map[string]*openapi.ExampleRef{"foo": {Value: &openapi.Example{Value: "foo"}}},
						})),
					),
				),
				),
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation(
						"post",
						openapitest.WithResponse(200, openapitest.UseContent("text/html", &openapi.MediaType{Examples: nil})),
					),
				),
				),
			},
			test: func(t *testing.T, result *openapi.Config) {
				res := result.Paths.Lookup("/foo").Value.Post.Responses.GetResponse(200)
				mt := res.Content["text/html"]
				require.Equal(t, "foo", mt.Examples["foo"].Value.Value)
			},
		},
		{
			name: "patch examples overwrites example",
			configs: []*openapi.Config{
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation(
						"post",
						openapitest.WithResponse(200, openapitest.UseContent("text/html", &openapi.MediaType{
							Example: &openapi.ExampleValue{Value: "foo"},
						})),
					),
				),
				),
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation(
						"post",
						openapitest.WithResponse(200, openapitest.UseContent("text/html", &openapi.MediaType{
							Examples: map[string]*openapi.ExampleRef{"foo": {Value: &openapi.Example{Value: "bar"}}},
						})),
					),
				),
				),
			},
			test: func(t *testing.T, result *openapi.Config) {
				res := result.Paths.Lookup("/foo").Value.Post.Responses.GetResponse(200)
				mt := res.Content["text/html"]
				require.Nil(t, mt.Example)
				require.Equal(t, "bar", mt.Examples["foo"].Value.Value)
			},
		},
		{
			name: "patch example overwrites examples",
			configs: []*openapi.Config{
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation(
						"post",
						openapitest.WithResponse(200, openapitest.UseContent("text/html", &openapi.MediaType{
							Examples: map[string]*openapi.ExampleRef{"foo": {Value: &openapi.Example{Value: "foo"}}},
						})),
					),
				),
				),
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation(
						"post",
						openapitest.WithResponse(200, openapitest.UseContent("text/html", &openapi.MediaType{
							Example: &openapi.ExampleValue{Value: "bar"},
						})),
					),
				),
				),
			},
			test: func(t *testing.T, result *openapi.Config) {
				res := result.Paths.Lookup("/foo").Value.Post.Responses.GetResponse(200)
				mt := res.Content["text/html"]
				require.Len(t, mt.Examples, 0)
				require.Equal(t, "bar", mt.Example.Value)
			},
		},
	}

	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			c := tc.configs[0]
			for _, p := range tc.configs[1:] {
				c.Patch(p)
			}
			tc.test(t, c)
		})
	}
}

func TestMediaType_ItemSchema_Unmarshal(t *testing.T) {
	t.Run("json", func(t *testing.T) {
		mt := &openapi.MediaType{}
		err := json.Unmarshal([]byte(`{ "itemSchema": {"type": "string"} }`), &mt)
		require.NoError(t, err)
		require.Equal(t, "string", mt.ItemSchema.Type.String())
		require.Nil(t, mt.Schema)
	})
	t.Run("yaml", func(t *testing.T) {
		mt := &openapi.MediaType{}
		err := yaml.Unmarshal([]byte("itemSchema:\n  type: string"), &mt)
		require.NoError(t, err)
		require.Equal(t, "string", mt.ItemSchema.Type.String())
		require.Nil(t, mt.Schema)
	})
}

func TestMediaType_ItemSchema_Parse(t *testing.T) {
	reader := dynamictest.ReaderFunc(func(u *url.URL, _ any) (*dynamic.Config, error) {
		return dynamictest.NewConfig(
			schematest.New("object", schematest.WithProperty("id", schematest.New("integer"))),
			dynamictest.WithInfo(dynamic.ConfigInfo{Url: u}),
		), nil
	})
	config := openapitest.NewConfig("3.2",
		openapitest.WithPath("/foo",
			openapitest.WithOperation(http.MethodGet,
				openapitest.WithResponse(http.StatusOK,
					openapitest.WithContent("application/jsonl", openapitest.WithItemSchemaRef("item.yml")),
				),
			),
		),
	)
	err := config.Parse(dynamictest.NewConfig(config, dynamictest.WithInfo(dynamic.ConfigInfo{Url: &url.URL{}})), reader)
	require.NoError(t, err)

	mt := config.Paths.Lookup("/foo").Value.Get.Responses.GetResponse(http.StatusOK).Content["application/jsonl"]
	require.Equal(t, "object", mt.ItemSchema.Type.String())
	require.NotNil(t, mt.ItemSchema.Properties.Get("id"))
}

func TestMediaType_StreamItemSchema(t *testing.T) {
	testcases := []struct {
		name string
		mt   *openapi.MediaType
		exp  string
	}{
		{
			name: "itemSchema",
			mt:   openapitest.NewContent(openapitest.WithItemSchema(schematest.New("string"))),
			exp:  "string",
		},
		{
			name: "itemSchema wins over schema",
			mt: openapitest.NewContent(
				openapitest.WithItemSchema(schematest.New("string")),
				openapitest.WithSchema(schematest.New("number")),
			),
			exp: "string",
		},
		{
			name: "schema is the item schema",
			mt:   openapitest.NewContent(openapitest.WithSchema(schematest.New("number"))),
			exp:  "number",
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.exp, tc.mt.StreamItemSchema().Type.String())
		})
	}

	t.Run("none", func(t *testing.T) {
		require.Nil(t, openapitest.NewContent().StreamItemSchema())
	})
}

func TestConfig_Patch_ItemSchema(t *testing.T) {
	mediaTypeOf := func(c *openapi.Config) *openapi.MediaType {
		return c.Paths.Lookup("/foo").Value.Post.Responses.GetResponse(200).Content["application/jsonl"]
	}
	newConfig := func(opts ...openapitest.ContentOptions) *openapi.Config {
		return openapitest.NewConfig("3.2", openapitest.WithPath(
			"/foo", openapitest.WithOperation("post",
				openapitest.WithResponse(200, openapitest.WithContent("application/jsonl", opts...)),
			),
		))
	}

	t.Run("add item schema", func(t *testing.T) {
		patch := newConfig(openapitest.WithItemSchema(schematest.New("string")))
		result := newConfig()
		result.Patch(patch)
		require.Equal(t, "string", mediaTypeOf(result).ItemSchema.Type.String())

		// the result owns its copy
		mediaTypeOf(result).ItemSchema.Type = nil
		require.Equal(t, "string", mediaTypeOf(patch).ItemSchema.Type.String())
	})

	t.Run("patch item schema", func(t *testing.T) {
		result := newConfig(openapitest.WithItemSchema(schematest.New("string")))
		result.Patch(newConfig(openapitest.WithItemSchema(schematest.New("object"))))
		require.Equal(t, "[string, object]", mediaTypeOf(result).ItemSchema.Type.String())
	})
}

func TestMediaType_ExamplesOrder(t *testing.T) {
	order := []string{"zeta", "alpha", "mid"}

	t.Run("yaml", func(t *testing.T) {
		var c openapi.Content
		err := yaml.Unmarshal([]byte("application/jsonl:\n  examples:\n    zeta:\n      value: 1\n    alpha:\n      value: 2\n    mid:\n      value: 3"), &c)
		require.NoError(t, err)
		mt := c["application/jsonl"]
		require.Equal(t, order, mt.ExamplesOrder)
		require.Equal(t, order, mt.ExampleNames())
	})
	t.Run("json", func(t *testing.T) {
		var c openapi.Content
		err := json.Unmarshal([]byte(`{"application/jsonl": {"examples": {"zeta": {"value": {"a": 1}}, "alpha": {"value": 2}, "mid": {"value": 3}}}}`), &c)
		require.NoError(t, err)
		mt := c["application/jsonl"]
		require.Equal(t, order, mt.ExamplesOrder)
		require.Equal(t, order, mt.ExampleNames())
	})
	t.Run("no examples", func(t *testing.T) {
		var y, j openapi.Content
		require.NoError(t, yaml.Unmarshal([]byte("application/jsonl:\n  example: 1"), &y))
		require.Empty(t, y["application/jsonl"].ExamplesOrder)
		require.NoError(t, json.Unmarshal([]byte(`{"application/jsonl": {"example": 1}}`), &j))
		require.Empty(t, j["application/jsonl"].ExamplesOrder)
	})
	t.Run("without recorded order the names are sorted", func(t *testing.T) {
		mt := &openapi.MediaType{Examples: openapi.Examples{"zeta": {}, "alpha": {}, "mid": {}}}
		require.Equal(t, []string{"alpha", "mid", "zeta"}, mt.ExampleNames())
	})
	t.Run("names without example are ignored, unrecorded ones follow", func(t *testing.T) {
		mt := &openapi.MediaType{
			Examples:      openapi.Examples{"zeta": {}, "alpha": {}, "mid": {}},
			ExamplesOrder: []string{"mid", "gone", "zeta"},
		}
		require.Equal(t, []string{"mid", "zeta", "alpha"}, mt.ExampleNames())
	})

	mediaTypeOf := func(c *openapi.Config) *openapi.MediaType {
		return c.Paths.Lookup("/foo").Value.Post.Responses.GetResponse(200).Content["application/jsonl"]
	}
	newConfig := func(names ...string) *openapi.Config {
		mt := &openapi.MediaType{Examples: openapi.Examples{}, ExamplesOrder: names}
		for _, n := range names {
			mt.Examples[n] = &openapi.ExampleRef{Value: &openapi.Example{Value: n}}
		}
		return openapitest.NewConfig("3.2", openapitest.WithPath("/foo", openapitest.WithOperation("post",
			openapitest.WithResponse(200, openapitest.UseContent("application/jsonl", mt)))))
	}

	t.Run("patch into empty keeps the order", func(t *testing.T) {
		patch := newConfig(order...)
		result := newConfig()
		mediaTypeOf(result).Examples = nil
		result.Patch(patch)
		require.Equal(t, order, mediaTypeOf(result).ExamplesOrder)

		// the result owns its copy
		mediaTypeOf(result).ExamplesOrder[0] = "changed"
		require.Equal(t, order, mediaTypeOf(patch).ExamplesOrder)
	})
	t.Run("patched-in examples go to the end", func(t *testing.T) {
		result := newConfig("zeta", "alpha")
		result.Patch(newConfig("aaa", "alpha", "mid"))
		require.Equal(t, []string{"zeta", "alpha", "aaa", "mid"}, mediaTypeOf(result).ExamplesOrder)
		require.Equal(t, []string{"zeta", "alpha", "aaa", "mid"}, mediaTypeOf(result).ExampleNames())
	})
}
