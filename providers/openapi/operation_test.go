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
	"strings"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestOperation_UnmarshalJSON(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T)
	}{
		{
			name: "tags",
			test: func(t *testing.T) {
				o := openapi.Operation{}
				err := json.Unmarshal([]byte(`{ "tags": [ "foo", "bar" ] }`), &o)
				require.NoError(t, err)
				require.Len(t, o.Tags, 2)
				require.Contains(t, o.Tags, "foo")
				require.Contains(t, o.Tags, "bar")
			},
		},
		{
			name: "summary",
			test: func(t *testing.T) {
				o := openapi.Operation{}
				err := json.Unmarshal([]byte(`{ "summary": "foo" }`), &o)
				require.NoError(t, err)
				require.Equal(t, "foo", o.Summary)
			},
		},
		{
			name: "description",
			test: func(t *testing.T) {
				o := openapi.Operation{}
				err := json.Unmarshal([]byte(`{ "description": "foo" }`), &o)
				require.NoError(t, err)
				require.Equal(t, "foo", o.Description)
			},
		},
		{
			name: "deprecated",
			test: func(t *testing.T) {
				o := openapi.Operation{}
				err := json.Unmarshal([]byte(`{ "deprecated": true }`), &o)
				require.NoError(t, err)
				require.True(t, o.IsDeprecated())
			},
		},
		{
			name: "operationId",
			test: func(t *testing.T) {
				o := openapi.Operation{}
				err := json.Unmarshal([]byte(`{ "operationId": "foo" }`), &o)
				require.NoError(t, err)
				require.Equal(t, "foo", o.OperationId)
			},
		},
		{
			name: "parameters",
			test: func(t *testing.T) {
				o := openapi.Operation{}
				err := json.Unmarshal([]byte(`{ "parameters": [] }`), &o)
				require.NoError(t, err)
				require.NotNil(t, o.Parameters)
			},
		},
		{
			name: "requestBody",
			test: func(t *testing.T) {
				o := openapi.Operation{}
				err := json.Unmarshal([]byte(`{ "requestBody": {} }`), &o)
				require.NoError(t, err)
				require.NotNil(t, o.RequestBody)
			},
		},
		{
			name: "responses",
			test: func(t *testing.T) {
				o := openapi.Operation{}
				err := json.Unmarshal([]byte(`{ "responses": {} }`), &o)
				require.NoError(t, err)
				require.NotNil(t, o.Responses)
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

func TestOperation_UnmarshalYAML(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T)
	}{
		{
			name: "tags",
			test: func(t *testing.T) {
				o := openapi.Operation{}
				err := yaml.Unmarshal([]byte(`tags: [ "foo", "bar" ]`), &o)
				require.NoError(t, err)
				require.Len(t, o.Tags, 2)
				require.Contains(t, o.Tags, "foo")
				require.Contains(t, o.Tags, "bar")
			},
		},
		{
			name: "summary",
			test: func(t *testing.T) {
				o := openapi.Operation{}
				err := yaml.Unmarshal([]byte(`summary: "foo"`), &o)
				require.NoError(t, err)
				require.Equal(t, "foo", o.Summary)
			},
		},
		{
			name: "description",
			test: func(t *testing.T) {
				o := openapi.Operation{}
				err := yaml.Unmarshal([]byte(`description: "foo"`), &o)
				require.NoError(t, err)
				require.Equal(t, "foo", o.Description)
			},
		},
		{
			name: "deprecated",
			test: func(t *testing.T) {
				o := openapi.Operation{}
				err := yaml.Unmarshal([]byte(`deprecated: true`), &o)
				require.NoError(t, err)
				require.True(t, o.IsDeprecated())
			},
		},
		{
			name: "operationId",
			test: func(t *testing.T) {
				o := openapi.Operation{}
				err := yaml.Unmarshal([]byte(`operationId: "foo"`), &o)
				require.NoError(t, err)
				require.Equal(t, "foo", o.OperationId)
			},
		},
		{
			name: "parameters",
			test: func(t *testing.T) {
				o := openapi.Operation{}
				err := yaml.Unmarshal([]byte(`parameters: []`), &o)
				require.NoError(t, err)
				require.NotNil(t, o.Parameters)
			},
		},
		{
			name: "requestBody",
			test: func(t *testing.T) {
				o := openapi.Operation{}
				err := yaml.Unmarshal([]byte(`requestBody: {}`), &o)
				require.NoError(t, err)
				require.NotNil(t, o.RequestBody)
			},
		},
		{
			name: "responses",
			test: func(t *testing.T) {
				o := openapi.Operation{}
				err := yaml.Unmarshal([]byte(`responses: {}`), &o)
				require.NoError(t, err)
				require.NotNil(t, o.Responses)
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

func TestOperation_Parse(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T, log *test.Hook)
	}{
		{
			name: "get",
			test: func(t *testing.T, _ *test.Hook) {
				reader := dynamictest.ReaderFunc(func(_ *url.URL, _ any) (*dynamic.Config, error) {
					return nil, nil
				})
				config := openapitest.NewConfig("3.0",
					openapitest.WithPath("/foo",
						openapitest.WithOperation(http.MethodGet),
					),
				)
				err := config.Parse(dynamictest.NewConfig(config, dynamictest.WithInfo(dynamic.ConfigInfo{Url: &url.URL{}})), reader)
				require.NoError(t, err)
				path := config.Paths.Lookup("/foo").Value
				require.Equal(t, path.Get.Path, path)
			},
		},
		{
			name: "get error",
			test: func(t *testing.T, log *test.Hook) {
				reader := dynamictest.ReaderFunc(func(_ *url.URL, _ any) (*dynamic.Config, error) {
					return nil, fmt.Errorf("TEST ERROR")
				})
				config := openapitest.NewConfig("3.0",
					openapitest.WithInfo("HTTP API", "", ""),
					openapitest.WithPath("/foo",
						openapitest.WithOperation(http.MethodGet,
							openapitest.WithOperationParamRef("foo.yml"))),
				)
				err := config.Parse(dynamictest.NewConfig(config, dynamictest.WithInfo(dynamic.ConfigInfo{Url: &url.URL{}})), reader)
				require.Equal(t, logrus.Fields{"method": "GET", "api": "HTTP API", "namespace": "http", "path": "/foo"}, log.LastEntry().Data)
				require.Equal(t, "parse parameter index '0' failed: resolve reference '/foo.yml' failed: TEST ERROR", log.LastEntry().Message)
				require.Equal(t, openapi.StatusInvalid, config.Paths.Lookup("/foo").Value.Operation(http.MethodGet).Status)
				require.NoError(t, err)
			},
		},
		{
			name: "post",
			test: func(t *testing.T, _ *test.Hook) {
				reader := dynamictest.ReaderFunc(func(_ *url.URL, _ any) (*dynamic.Config, error) {
					return nil, nil
				})
				config := openapitest.NewConfig("3.0",
					openapitest.WithPath("/foo",
						openapitest.WithOperation(http.MethodPost),
					),
				)
				err := config.Parse(dynamictest.NewConfig(config, dynamictest.WithInfo(dynamic.ConfigInfo{Url: &url.URL{}})), reader)
				require.NoError(t, err)
				path := config.Paths.Lookup("/foo").Value
				require.Equal(t, path.Post.Path, path)
			},
		},
		{
			name: "post error",
			test: func(t *testing.T, log *test.Hook) {
				reader := dynamictest.ReaderFunc(func(_ *url.URL, _ any) (*dynamic.Config, error) {
					return nil, fmt.Errorf("TEST ERROR")
				})
				config := openapitest.NewConfig("3.0",
					openapitest.WithInfo("HTTP API", "", ""),
					openapitest.WithPath("/foo",
						openapitest.WithOperation(http.MethodPost,
							openapitest.WithOperationParamRef("foo.yml"))),
				)
				err := config.Parse(dynamictest.NewConfig(config, dynamictest.WithInfo(dynamic.ConfigInfo{Url: &url.URL{}})), reader)
				require.Equal(t, logrus.Fields{"method": "POST", "api": "HTTP API", "namespace": "http", "path": "/foo"}, log.LastEntry().Data)
				require.Equal(t, "parse parameter index '0' failed: resolve reference '/foo.yml' failed: TEST ERROR", log.LastEntry().Message)
				require.Equal(t, openapi.StatusInvalid, config.Paths.Lookup("/foo").Value.Operation(http.MethodPost).Status)
				require.NoError(t, err)
			},
		},
		{
			name: "put",
			test: func(t *testing.T, _ *test.Hook) {
				reader := dynamictest.ReaderFunc(func(_ *url.URL, _ any) (*dynamic.Config, error) {
					return nil, nil
				})
				config := openapitest.NewConfig("3.0",
					openapitest.WithPath("/foo",
						openapitest.WithOperation(http.MethodPut),
					),
				)
				err := config.Parse(dynamictest.NewConfig(config, dynamictest.WithInfo(dynamic.ConfigInfo{Url: &url.URL{}})), reader)
				require.NoError(t, err)
				path := config.Paths.Lookup("/foo").Value
				require.Equal(t, path.Put.Path, path)
			},
		},
		{
			name: "put error",
			test: func(t *testing.T, log *test.Hook) {
				reader := dynamictest.ReaderFunc(func(_ *url.URL, _ any) (*dynamic.Config, error) {
					return nil, fmt.Errorf("TEST ERROR")
				})
				config := openapitest.NewConfig("3.0",
					openapitest.WithInfo("HTTP API", "", ""),
					openapitest.WithPath("/foo",
						openapitest.WithOperation(http.MethodPut,
							openapitest.WithOperationParamRef("foo.yml"))),
				)
				err := config.Parse(dynamictest.NewConfig(config, dynamictest.WithInfo(dynamic.ConfigInfo{Url: &url.URL{}})), reader)
				require.Equal(t, logrus.Fields{"method": "PUT", "api": "HTTP API", "namespace": "http", "path": "/foo"}, log.LastEntry().Data)
				require.Equal(t, "parse parameter index '0' failed: resolve reference '/foo.yml' failed: TEST ERROR", log.LastEntry().Message)
				require.Equal(t, openapi.StatusInvalid, config.Paths.Lookup("/foo").Value.Operation(http.MethodPut).Status)
				require.NoError(t, err)
			},
		},
		{
			name: "patch",
			test: func(t *testing.T, _ *test.Hook) {
				reader := dynamictest.ReaderFunc(func(_ *url.URL, _ any) (*dynamic.Config, error) {
					return nil, nil
				})
				config := openapitest.NewConfig("3.0",
					openapitest.WithPath("/foo",
						openapitest.WithOperation(http.MethodPatch),
					),
				)
				err := config.Parse(dynamictest.NewConfig(config, dynamictest.WithInfo(dynamic.ConfigInfo{Url: &url.URL{}})), reader)
				require.NoError(t, err)
				path := config.Paths.Lookup("/foo").Value
				require.Equal(t, path.Patch.Path, path)
			},
		},
		{
			name: "patch error",
			test: func(t *testing.T, log *test.Hook) {
				reader := dynamictest.ReaderFunc(func(_ *url.URL, _ any) (*dynamic.Config, error) {
					return nil, fmt.Errorf("TEST ERROR")
				})
				config := openapitest.NewConfig("3.0",
					openapitest.WithInfo("HTTP API", "", ""),
					openapitest.WithPath("/foo",
						openapitest.WithOperation(http.MethodPatch,
							openapitest.WithOperationParamRef("foo.yml"))),
				)
				err := config.Parse(dynamictest.NewConfig(config, dynamictest.WithInfo(dynamic.ConfigInfo{Url: &url.URL{}})), reader)
				require.Equal(t, logrus.Fields{"method": "PATCH", "api": "HTTP API", "namespace": "http", "path": "/foo"}, log.LastEntry().Data)
				require.Equal(t, "parse parameter index '0' failed: resolve reference '/foo.yml' failed: TEST ERROR", log.LastEntry().Message)
				require.Equal(t, openapi.StatusInvalid, config.Paths.Lookup("/foo").Value.Operation(http.MethodPatch).Status)
				require.NoError(t, err)
			},
		},
		{
			name: "delete",
			test: func(t *testing.T, _ *test.Hook) {
				reader := dynamictest.ReaderFunc(func(_ *url.URL, _ any) (*dynamic.Config, error) {
					return nil, nil
				})
				config := openapitest.NewConfig("3.0",
					openapitest.WithPath("/foo",
						openapitest.WithOperation(http.MethodDelete),
					),
				)
				err := config.Parse(dynamictest.NewConfig(config, dynamictest.WithInfo(dynamic.ConfigInfo{Url: &url.URL{}})), reader)
				require.NoError(t, err)
				path := config.Paths.Lookup("/foo").Value
				require.Equal(t, path.Delete.Path, path)
			},
		},
		{
			name: "delete error",
			test: func(t *testing.T, log *test.Hook) {
				reader := dynamictest.ReaderFunc(func(_ *url.URL, _ any) (*dynamic.Config, error) {
					return nil, fmt.Errorf("TEST ERROR")
				})
				config := openapitest.NewConfig("3.0",
					openapitest.WithInfo("HTTP API", "", ""),
					openapitest.WithPath("/foo",
						openapitest.WithOperation(http.MethodDelete,
							openapitest.WithOperationParamRef("foo.yml"))),
				)
				err := config.Parse(dynamictest.NewConfig(config, dynamictest.WithInfo(dynamic.ConfigInfo{Url: &url.URL{}})), reader)
				require.Equal(t, logrus.Fields{"method": "DELETE", "api": "HTTP API", "namespace": "http", "path": "/foo"}, log.LastEntry().Data)
				require.Equal(t, "parse parameter index '0' failed: resolve reference '/foo.yml' failed: TEST ERROR", log.LastEntry().Message)
				require.Equal(t, openapi.StatusInvalid, config.Paths.Lookup("/foo").Value.Operation(http.MethodDelete).Status)
				require.NoError(t, err)
			},
		},
		{
			name: "head",
			test: func(t *testing.T, _ *test.Hook) {
				reader := dynamictest.ReaderFunc(func(_ *url.URL, _ any) (*dynamic.Config, error) {
					return nil, nil
				})
				config := openapitest.NewConfig("3.0",
					openapitest.WithPath("/foo",
						openapitest.WithOperation(http.MethodHead),
					),
				)
				err := config.Parse(dynamictest.NewConfig(config, dynamictest.WithInfo(dynamic.ConfigInfo{Url: &url.URL{}})), reader)
				require.NoError(t, err)
				path := config.Paths.Lookup("/foo").Value
				require.Equal(t, path.Head.Path, path)
			},
		},
		{
			name: "head error",
			test: func(t *testing.T, log *test.Hook) {
				reader := dynamictest.ReaderFunc(func(_ *url.URL, _ any) (*dynamic.Config, error) {
					return nil, fmt.Errorf("TEST ERROR")
				})
				config := openapitest.NewConfig("3.0",
					openapitest.WithInfo("HTTP API", "", ""),
					openapitest.WithPath("/foo",
						openapitest.WithOperation(http.MethodHead,
							openapitest.WithOperationParamRef("foo.yml"))),
				)
				err := config.Parse(dynamictest.NewConfig(config, dynamictest.WithInfo(dynamic.ConfigInfo{Url: &url.URL{}})), reader)
				require.Equal(t, logrus.Fields{"method": "HEAD", "api": "HTTP API", "namespace": "http", "path": "/foo"}, log.LastEntry().Data)
				require.Equal(t, "parse parameter index '0' failed: resolve reference '/foo.yml' failed: TEST ERROR", log.LastEntry().Message)
				require.Equal(t, openapi.StatusInvalid, config.Paths.Lookup("/foo").Value.Operation(http.MethodHead).Status)
				require.NoError(t, err)
			},
		},
		{
			name: "options",
			test: func(t *testing.T, _ *test.Hook) {
				reader := dynamictest.ReaderFunc(func(_ *url.URL, _ any) (*dynamic.Config, error) {
					return nil, nil
				})
				config := openapitest.NewConfig("3.0",
					openapitest.WithPath("/foo",
						openapitest.WithOperation(http.MethodOptions),
					),
				)
				err := config.Parse(dynamictest.NewConfig(config, dynamictest.WithInfo(dynamic.ConfigInfo{Url: &url.URL{}})), reader)
				require.NoError(t, err)
				path := config.Paths.Lookup("/foo").Value
				require.Equal(t, path.Options.Path, path)
			},
		},
		{
			name: "options error",
			test: func(t *testing.T, log *test.Hook) {
				reader := dynamictest.ReaderFunc(func(_ *url.URL, _ any) (*dynamic.Config, error) {
					return nil, fmt.Errorf("TEST ERROR")
				})
				config := openapitest.NewConfig("3.0",
					openapitest.WithInfo("HTTP API", "", ""),
					openapitest.WithPath("/foo",
						openapitest.WithOperation(http.MethodOptions,
							openapitest.WithOperationParamRef("foo.yml"))),
				)
				err := config.Parse(dynamictest.NewConfig(config, dynamictest.WithInfo(dynamic.ConfigInfo{Url: &url.URL{}})), reader)
				require.Equal(t, logrus.Fields{"method": "OPTIONS", "api": "HTTP API", "namespace": "http", "path": "/foo"}, log.LastEntry().Data)
				require.Equal(t, "parse parameter index '0' failed: resolve reference '/foo.yml' failed: TEST ERROR", log.LastEntry().Message)
				require.Equal(t, openapi.StatusInvalid, config.Paths.Lookup("/foo").Value.Operation(http.MethodOptions).Status)
				require.NoError(t, err)
			},
		},
		{
			name: "trace",
			test: func(t *testing.T, _ *test.Hook) {
				reader := dynamictest.ReaderFunc(func(_ *url.URL, _ any) (*dynamic.Config, error) {
					return nil, nil
				})
				config := openapitest.NewConfig("3.0",
					openapitest.WithPath("/foo",
						openapitest.WithOperation(http.MethodTrace),
					),
				)
				err := config.Parse(dynamictest.NewConfig(config, dynamictest.WithInfo(dynamic.ConfigInfo{Url: &url.URL{}})), reader)
				require.NoError(t, err)
				path := config.Paths.Lookup("/foo").Value
				require.Equal(t, path.Trace.Path, path)
			},
		},
		{
			name: "trace error",
			test: func(t *testing.T, log *test.Hook) {
				reader := dynamictest.ReaderFunc(func(_ *url.URL, _ any) (*dynamic.Config, error) {
					return nil, fmt.Errorf("TEST ERROR")
				})
				config := openapitest.NewConfig("3.0",
					openapitest.WithInfo("HTTP API", "", ""),
					openapitest.WithPath("/foo",
						openapitest.WithOperation(http.MethodTrace,
							openapitest.WithOperationParamRef("foo.yml"))),
				)
				err := config.Parse(dynamictest.NewConfig(config, dynamictest.WithInfo(dynamic.ConfigInfo{Url: &url.URL{}})), reader)
				require.Equal(t, logrus.Fields{"method": "TRACE", "api": "HTTP API", "namespace": "http", "path": "/foo"}, log.LastEntry().Data)
				require.Equal(t, "parse parameter index '0' failed: resolve reference '/foo.yml' failed: TEST ERROR", log.LastEntry().Message)
				require.Equal(t, openapi.StatusInvalid, config.Paths.Lookup("/foo").Value.Operation(http.MethodTrace).Status)
				require.NoError(t, err)
			},
		},
		{
			name: "query",
			test: func(t *testing.T, _ *test.Hook) {
				reader := dynamictest.ReaderFunc(func(_ *url.URL, _ any) (*dynamic.Config, error) {
					return nil, nil
				})
				config := openapitest.NewConfig("3.0",
					openapitest.WithPath("/foo",
						openapitest.WithOperation("QUERY"),
					),
				)
				err := config.Parse(dynamictest.NewConfig(config, dynamictest.WithInfo(dynamic.ConfigInfo{Url: &url.URL{}})), reader)
				require.NoError(t, err)
				path := config.Paths.Lookup("/foo").Value
				require.Equal(t, path.Query.Path, path)
			},
		},
		{
			name: "query error",
			test: func(t *testing.T, log *test.Hook) {
				reader := dynamictest.ReaderFunc(func(_ *url.URL, _ any) (*dynamic.Config, error) {
					return nil, fmt.Errorf("TEST ERROR")
				})
				config := openapitest.NewConfig("3.0",
					openapitest.WithInfo("HTTP API", "", ""),
					openapitest.WithPath("/foo",
						openapitest.WithOperation("QUERY",
							openapitest.WithOperationParamRef("foo.yml"))),
				)
				err := config.Parse(dynamictest.NewConfig(config, dynamictest.WithInfo(dynamic.ConfigInfo{Url: &url.URL{}})), reader)
				require.Equal(t, logrus.Fields{"method": "QUERY", "api": "HTTP API", "namespace": "http", "path": "/foo"}, log.LastEntry().Data)
				require.Equal(t, "parse parameter index '0' failed: resolve reference '/foo.yml' failed: TEST ERROR", log.LastEntry().Message)
				require.Equal(t, openapi.StatusInvalid, config.Paths.Lookup("/foo").Value.Operation("QUERY").Status)
				require.NoError(t, err)
			},
		},
		{
			name: "custom LINK",
			test: func(t *testing.T, _ *test.Hook) {
				reader := dynamictest.ReaderFunc(func(_ *url.URL, _ any) (*dynamic.Config, error) {
					return nil, nil
				})
				config := openapitest.NewConfig("3.0",
					openapitest.WithPath("/foo",
						openapitest.WithOperation("LINK"),
					),
				)
				err := config.Parse(dynamictest.NewConfig(config, dynamictest.WithInfo(dynamic.ConfigInfo{Url: &url.URL{}})), reader)
				require.NoError(t, err)
				path := config.Paths.Lookup("/foo").Value
				require.Equal(t, path.AdditionalOperations["LINK"].Path, path)
			},
		},
		{
			name: "custom LINK error",
			test: func(t *testing.T, log *test.Hook) {
				reader := dynamictest.ReaderFunc(func(_ *url.URL, _ any) (*dynamic.Config, error) {
					return nil, fmt.Errorf("TEST ERROR")
				})
				config := openapitest.NewConfig("3.0",
					openapitest.WithInfo("HTTP API", "", ""),
					openapitest.WithPath("/foo",
						openapitest.WithOperation("LINK",
							openapitest.WithOperationParamRef("foo.yml"))),
				)
				err := config.Parse(dynamictest.NewConfig(config, dynamictest.WithInfo(dynamic.ConfigInfo{Url: &url.URL{}})), reader)
				require.Equal(t, logrus.Fields{"method": "LINK", "api": "HTTP API", "namespace": "http", "path": "/foo"}, log.LastEntry().Data)
				require.Equal(t, "parse parameter index '0' failed: resolve reference '/foo.yml' failed: TEST ERROR", log.LastEntry().Message)
				require.Equal(t, openapi.StatusInvalid, config.Paths.Lookup("/foo").Value.Operation("LINK").Status)
				require.NoError(t, err)
			},
		},
		{
			name: "request body",
			test: func(t *testing.T, _ *test.Hook) {
				reader := dynamictest.ReaderFunc(func(_ *url.URL, _ any) (*dynamic.Config, error) {
					return nil, nil
				})
				config := openapitest.NewConfig("3.0",
					openapitest.WithPath("/foo",
						openapitest.UseOperation(http.MethodTrace, &openapi.Operation{
							RequestBody: &openapi.RequestBodyRef{Value: &openapi.RequestBody{Description: "foo"}},
						}),
					),
				)
				err := config.Parse(dynamictest.NewConfig(config, dynamictest.WithInfo(dynamic.ConfigInfo{Url: &url.URL{}})), reader)
				require.NoError(t, err)
				path := config.Paths.Lookup("/foo").Value
				require.Equal(t, "foo", path.Trace.RequestBody.Value.Description)
			},
		},
		{
			name: "request body reference",
			test: func(t *testing.T, _ *test.Hook) {
				reader := dynamictest.ReaderFunc(func(u *url.URL, _ any) (*dynamic.Config, error) {
					cfg := dynamictest.NewConfig(openapitest.NewConfig("3.0",
						openapitest.WithComponentRequestBody("foo", &openapi.RequestBody{Description: "foo"}),
					), dynamictest.WithInfo(dynamic.ConfigInfo{Url: u}))
					return cfg, nil
				})
				config := openapitest.NewConfig("3.0",
					openapitest.WithPath("/foo",
						openapitest.UseOperation(http.MethodTrace, &openapi.Operation{
							RequestBody: &openapi.RequestBodyRef{Reference: dynamic.Reference[*openapi.RequestBodyRef]{Ref: "foo.yml#/components/requestBodies/foo"}},
						}),
					),
				)
				err := config.Parse(dynamictest.NewConfig(config, dynamictest.WithInfo(dynamic.ConfigInfo{Url: &url.URL{}})), reader)
				require.NoError(t, err)
				path := config.Paths.Lookup("/foo").Value
				require.Equal(t, "foo", path.Trace.RequestBody.Value.Description)
			},
		},
		{
			name: "request body reference error",
			test: func(t *testing.T, log *test.Hook) {
				reader := dynamictest.ReaderFunc(func(_ *url.URL, _ any) (*dynamic.Config, error) {
					return nil, fmt.Errorf("TEST ERROR")
				})
				config := openapitest.NewConfig("3.0",
					openapitest.WithInfo("HTTP API", "", ""),
					openapitest.WithPath("/foo",
						openapitest.UseOperation(http.MethodTrace, &openapi.Operation{
							RequestBody: &openapi.RequestBodyRef{Reference: dynamic.Reference[*openapi.RequestBodyRef]{Ref: "foo.yml#/components/requestBodies/foo"}},
						}),
					),
				)
				err := config.Parse(dynamictest.NewConfig(config, dynamictest.WithInfo(dynamic.ConfigInfo{Url: &url.URL{}})), reader)
				require.Equal(t, logrus.Fields{"method": "TRACE", "api": "HTTP API", "namespace": "http", "path": "/foo"}, log.LastEntry().Data)
				require.Equal(t, "parse request body failed: resolve reference '/foo.yml#/components/requestBodies/foo' failed: TEST ERROR", log.LastEntry().Message)
				require.Equal(t, openapi.StatusInvalid, config.Paths.Lookup("/foo").Value.Operation(http.MethodTrace).Status)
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

func TestConfig_Patch_Operation(t *testing.T) {
	methods := []string{"get", "post", "put", "patch", "delete", "head", "options", "trace"}
	type testType struct {
		name    string
		configs []*openapi.Config
		test    func(t *testing.T, result *openapi.Config)
	}
	var testcases []testType
	for _, m := range methods {
		m := m
		testcases = append(testcases, testType{
			name: "patch path with " + m,
			configs: []*openapi.Config{
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo")),
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation(m))),
			},
			test: func(t *testing.T, result *openapi.Config) {
				require.Equal(t, 1, result.Paths.Len())
				_, ok := result.Paths.Get("/foo")
				require.True(t, ok)
				require.NotNil(t, result.Paths.Lookup("/foo").Value.Operations()[strings.ToTitle(m)])
			},
		})
		testcases = append(testcases, testType{
			name: fmt.Sprintf("patch path %v info", m),
			configs: []*openapi.Config{
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation(m))),
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation(m,
						openapitest.WithOperationInfo("foo", "bar", "id", true),
					))),
			},
			test: func(t *testing.T, result *openapi.Config) {
				require.Equal(t, 1, result.Paths.Len())
				_, ok := result.Paths.Get("/foo")
				require.True(t, ok)
				o := result.Paths.Lookup("/foo").Value.Operations()[strings.ToTitle(m)]
				require.Equal(t, "foo", o.Summary)
				require.Equal(t, "bar", o.Description)
				require.Equal(t, "id", o.OperationId)
				require.True(t, o.IsDeprecated())
			},
		})
	}

	testcases = append(testcases, testType{
		name: "patch is nil",
		configs: []*openapi.Config{
			openapitest.NewConfig("1.0", openapitest.WithPath(
				"/foo", openapitest.WithOperation("get"))),
			openapitest.NewConfig("1.0", openapitest.WithPath(
				"/foo")),
		},
		test: func(t *testing.T, result *openapi.Config) {
			require.Equal(t, 1, result.Paths.Len())
			_, ok := result.Paths.Get("/foo")
			require.True(t, ok)
			o := result.Paths.Lookup("/foo").Value.Get
			require.Equal(t, "", o.Summary)
		},
	})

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

func TestConfig_Patch_Operation_KeepsFieldsNotInPatch(t *testing.T) {
	testcases := []struct {
		name    string
		configs []*openapi.Config
		test    func(t *testing.T, result *openapi.Config)
	}{
		{
			name: "deprecated",
			configs: []*openapi.Config{
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation("get",
						openapitest.WithOperationInfo("", "", "", true)))),
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation("get"))),
			},
			test: func(t *testing.T, result *openapi.Config) {
				require.True(t, result.Paths.Lookup("/foo").Value.Get.IsDeprecated())
			},
		},
		{
			name: "deprecated false in patch overrides true",
			configs: []*openapi.Config{
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation("get",
						openapitest.WithOperationInfo("", "", "", true)))),
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation("get",
						openapitest.WithOperationInfo("", "", "", false)))),
			},
			test: func(t *testing.T, result *openapi.Config) {
				require.False(t, result.Paths.Lookup("/foo").Value.Get.IsDeprecated())
			},
		},
		{
			name: "request body required is not in patch",
			configs: []*openapi.Config{
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation("post",
						openapitest.WithRequestBody("", true)))),
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation("post", func(o *openapi.Operation) {
						o.RequestBody = &openapi.RequestBodyRef{Value: &openapi.RequestBody{Description: "foo"}}
					}))),
			},
			test: func(t *testing.T, result *openapi.Config) {
				require.True(t, result.Paths.Lookup("/foo").Value.Post.RequestBody.Value.IsRequired())
			},
		},
		{
			name: "request body required false in patch overrides true",
			configs: []*openapi.Config{
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation("post",
						openapitest.WithRequestBody("", true)))),
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation("post",
						openapitest.WithRequestBody("", false)))),
			},
			test: func(t *testing.T, result *openapi.Config) {
				require.False(t, result.Paths.Lookup("/foo").Value.Post.RequestBody.Value.IsRequired())
			},
		},
		{
			name: "encoding explode false in patch overrides true",
			configs: []*openapi.Config{
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation("post",
						openapitest.WithRequestBody("", true,
							openapitest.WithRequestContent("application/x-www-form-urlencoded",
								openapitest.WithEncoding("p", &openapi.Encoding{Explode: new(true), AllowReserved: new(true)})))))),
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation("post",
						openapitest.WithRequestBody("", true,
							openapitest.WithRequestContent("application/x-www-form-urlencoded",
								openapitest.WithEncoding("p", &openapi.Encoding{Explode: new(false), AllowReserved: new(false)})))))),
			},
			test: func(t *testing.T, result *openapi.Config) {
				e := result.Paths.Lookup("/foo").Value.Post.RequestBody.Value.Content["application/x-www-form-urlencoded"].Encoding["p"]
				require.False(t, e.IsExplode(), "explode")
				require.False(t, e.IsAllowReserved(), "allowReserved")
			},
		},
		{
			name: "encoding explode and allowReserved",
			configs: []*openapi.Config{
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation("post",
						openapitest.WithRequestBody("", true,
							openapitest.WithRequestContent("application/x-www-form-urlencoded",
								openapitest.WithEncoding("p", &openapi.Encoding{Style: "pipeDelimited", Explode: new(true), AllowReserved: new(true)})))))),
				openapitest.NewConfig("1.0", openapitest.WithPath(
					"/foo", openapitest.WithOperation("post",
						openapitest.WithRequestBody("", true,
							openapitest.WithRequestContent("application/x-www-form-urlencoded",
								openapitest.WithEncoding("p", &openapi.Encoding{ContentType: "text/plain"})))))),
			},
			test: func(t *testing.T, result *openapi.Config) {
				e := result.Paths.Lookup("/foo").Value.Post.RequestBody.Value.Content["application/x-www-form-urlencoded"].Encoding["p"]
				require.True(t, e.IsExplode(), "explode")
				require.True(t, e.IsAllowReserved(), "allowReserved")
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

func TestOperation_HasStreamingResponse(t *testing.T) {
	testcases := []struct {
		name      string
		operation *openapi.Operation
		expected  bool
	}{
		{
			name: "server-sent events",
			operation: openapitest.NewOperation(
				openapitest.WithResponse(http.StatusOK,
					openapitest.WithContent("text/event-stream", openapitest.WithItemSchema(schematest.New("string"))))),
			expected: true,
		},
		{
			name: "JSON sequence",
			operation: openapitest.NewOperation(
				openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json-seq"))),
			expected: true,
		},
		{
			name: "streaming media type among others",
			operation: openapitest.NewOperation(
				openapitest.WithResponse(http.StatusOK,
					openapitest.WithContent("application/json"),
					openapitest.WithContent("application/x-ndjson"))),
			expected: true,
		},
		{
			name: "streaming error response",
			operation: openapitest.NewOperation(
				openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")),
				openapitest.WithResponse(http.StatusInternalServerError, openapitest.WithContent("text/event-stream"))),
			expected: true,
		},
		{
			name: "JSON only",
			operation: openapitest.NewOperation(
				openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json"))),
			expected: false,
		},
		{
			name:      "no responses",
			operation: openapitest.NewOperation(),
			expected:  false,
		},
		{
			name:      "responses not defined",
			operation: &openapi.Operation{},
			expected:  false,
		},
		{
			name: "unresolved response",
			operation: func() *openapi.Operation {
				o := openapitest.NewOperation()
				o.Responses.Set("200", &openapi.ResponseRef{})
				return o
			}(),
			expected: false,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.expected, tc.operation.HasStreamingResponse())
		})
	}
}
