package openapi_test

import (
	"encoding/json"
	"fmt"
	"io"
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"mokapi/providers/openapi"
	"mokapi/providers/openapi/openapitest"
	"mokapi/providers/openapi/schema"
	"mokapi/providers/openapi/schema/schematest"
	"mokapi/runtime/events"
	"mokapi/runtime/events/eventstest"
	"mokapi/schema/json/generator"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/require"
)

func TestHandler_Response(t *testing.T) {
	getConfig := func(s *schema.Schema, contentType string) *openapi.Config {
		var opts []openapitest.ResponseOptions
		if contentType != "" {
			opts = append(opts, openapitest.WithContent(contentType,
				openapitest.WithSchema(s)),
			)
		}

		return openapitest.NewConfig("3.0",
			openapitest.WithPath("/foo", openapitest.WithOperation(http.MethodGet, openapitest.WithResponse(http.StatusOK, opts...))))
	}

	testcases := []struct {
		name    string
		config  *openapi.Config
		handler func(req *common.HttpEventRequest, res *common.HttpEventResponse)
		req     func() *http.Request
		test    func(t *testing.T, rr *httptest.ResponseRecorder, eh events.Handler)
	}{
		{
			name:   "string as response body",
			config: getConfig(schematest.New("string"), "application/json"),
			handler: func(req *common.HttpEventRequest, res *common.HttpEventResponse) {
				res.Body = "foo"
			},
			req: func() *http.Request {
				return httptest.NewRequest("get", "http://localhost/foo", nil)
			},
			test: func(t *testing.T, rr *httptest.ResponseRecorder, eh events.Handler) {
				require.Equal(t, http.StatusOK, rr.Code)
				require.Equal(t, "foo", rr.Body.String())
			},
		},
		{
			name:   "boolean with enum as response body",
			config: getConfig(schematest.New("boolean", schematest.WithEnumValues(true)), "application/json"),
			handler: func(req *common.HttpEventRequest, res *common.HttpEventResponse) {
				res.Data = true
			},
			req: func() *http.Request {
				return httptest.NewRequest("get", "http://localhost/foo", nil)
			},
			test: func(t *testing.T, rr *httptest.ResponseRecorder, eh events.Handler) {
				require.Equal(t, http.StatusOK, rr.Code)
				require.Equal(t, "true", rr.Body.String())
			},
		},
		{
			name:   "object for a oneOf with string and object",
			config: getConfig(schematest.NewOneOf(schematest.New("string"), schematest.New("object", schematest.WithProperty("id", schematest.New("integer")))), "application/json"),
			handler: func(req *common.HttpEventRequest, res *common.HttpEventResponse) {
				res.Data = map[string]any{"id": 1}
			},
			req: func() *http.Request {
				return httptest.NewRequest("get", "http://localhost/foo", nil)
			},
			test: func(t *testing.T, rr *httptest.ResponseRecorder, eh events.Handler) {
				require.Equal(t, http.StatusOK, rr.Code)
				require.JSONEq(t, `{"id": 1}`, rr.Body.String())
			},
		},
		{
			name:   "object for an anyOf with string",
			config: getConfig(schematest.NewAny(schematest.New("string")), "application/json"),
			handler: func(req *common.HttpEventRequest, res *common.HttpEventResponse) {
				res.Data = map[string]any{"id": 1}
			},
			req: func() *http.Request {
				return httptest.NewRequest("get", "http://localhost/foo", nil)
			},
			test: func(t *testing.T, rr *httptest.ResponseRecorder, eh events.Handler) {
				require.Equal(t, http.StatusInternalServerError, rr.Code)
				require.Contains(t, rr.Body.String(), "invalid type, expected string but got object")
			},
		},
		{
			name:   "invalid string body",
			config: getConfig(schematest.New("string", schematest.WithFormat("date")), "application/json"),
			handler: func(req *common.HttpEventRequest, res *common.HttpEventResponse) {
				res.Data = "foo"
			},
			req: func() *http.Request {
				return httptest.NewRequest("get", "http://localhost/foo", nil)
			},
			test: func(t *testing.T, rr *httptest.ResponseRecorder, eh events.Handler) {
				require.Equal(t, http.StatusInternalServerError, rr.Code)
				require.Equal(t, "HTTP body marshalling failed.\n\nBody: foo\n\n1 validation error:\n\t- /: string 'foo' does not match format 'date' (format)\n", rr.Body.String())
			},
		},
		{
			name:   "object with null property",
			config: getConfig(schematest.New("object", schematest.WithProperty("foo", schematest.New("string", schematest.IsNullable(true)))), "application/json"),
			handler: func(req *common.HttpEventRequest, res *common.HttpEventResponse) {
				res.Data = map[string]any{"foo": nil}
			},
			req: func() *http.Request {
				return httptest.NewRequest("get", "http://localhost/foo", nil)
			},
			test: func(t *testing.T, rr *httptest.ResponseRecorder, eh events.Handler) {
				require.Equal(t, http.StatusOK, rr.Code)
				require.Equal(t, `{"foo":null}`, rr.Body.String())
			},
		},
		{
			name:   "detect content type on byte array",
			config: getConfig(schematest.New("object", schematest.WithProperty("foo", schematest.New("string"))), "*/*"),
			handler: func(req *common.HttpEventRequest, res *common.HttpEventResponse) {
				res.Data = []byte(`{"foo":"bar"}`)
			},
			req: func() *http.Request {
				return httptest.NewRequest("get", "http://localhost/foo", nil)
			},
			test: func(t *testing.T, rr *httptest.ResponseRecorder, eh events.Handler) {
				require.Equal(t, http.StatusOK, rr.Code)
				require.Equal(t, "application/json", rr.Header().Get("Content-Type"))
				require.Equal(t, `{"foo":"bar"}`, rr.Body.String())
			},
		},
		{
			name:   "application/octet-stream with string",
			config: getConfig(schematest.New("string"), "application/octet-stream"),
			handler: func(req *common.HttpEventRequest, res *common.HttpEventResponse) {
				res.Data = "foo"
			},
			req: func() *http.Request {
				return httptest.NewRequest("get", "http://localhost/foo", nil)
			},
			test: func(t *testing.T, rr *httptest.ResponseRecorder, eh events.Handler) {
				require.Equal(t, http.StatusOK, rr.Code)
				require.Equal(t, "foo", rr.Body.String())
			},
		},
		{
			name:   "application/octet-stream with object",
			config: getConfig(schematest.New("object"), "application/octet-stream"),
			handler: func(req *common.HttpEventRequest, res *common.HttpEventResponse) {
				res.Data = map[string]any{"foo": "bar"}
			},
			req: func() *http.Request {
				return httptest.NewRequest("get", "http://localhost/foo", nil)
			},
			test: func(t *testing.T, rr *httptest.ResponseRecorder, eh events.Handler) {
				require.Equal(t, http.StatusInternalServerError, rr.Code)
				require.Equal(t, "HTTP body marshalling failed.\n\nBody: {\n  \"foo\": \"bar\"\n}\n\nnot supported encoding of content types 'application/octet-stream', except simple data types\n", rr.Body.String())
			},
		},
		{
			name:   "no content defined should send empty response body",
			config: getConfig(nil, ""),
			handler: func(req *common.HttpEventRequest, res *common.HttpEventResponse) {
				res.Data = map[string]any{"foo": "bar"}
			},
			req: func() *http.Request {
				return httptest.NewRequest("get", "http://localhost/foo", nil)
			},
			test: func(t *testing.T, rr *httptest.ResponseRecorder, eh events.Handler) {
				require.Equal(t, http.StatusOK, rr.Code)
				require.Equal(t, "", rr.Header().Get("Content-Type"))

				evt := eh.GetEvents(events.NewTraits())
				require.Len(t, evt, 1)
				data := evt[0].Data.(*openapi.HttpLog)
				require.Equal(t, "", data.Response.Body)
				require.Equal(t, "", data.Response.Headers["Content-Type"])
				require.Len(t, data.Actions, 1)
			},
		},
		{
			name:   "no content defined should send body, when res.Body is used",
			config: getConfig(nil, ""),
			handler: func(req *common.HttpEventRequest, res *common.HttpEventResponse) {
				res.Headers["Content-Type"] = "text/plain"
				res.Body = "foo"
			},
			req: func() *http.Request {
				return httptest.NewRequest("get", "http://localhost/foo", nil)
			},
			test: func(t *testing.T, rr *httptest.ResponseRecorder, eh events.Handler) {
				require.Equal(t, http.StatusOK, rr.Code)
				require.Equal(t, "text/plain", rr.Header().Get("Content-Type"))
				require.Equal(t, "foo", rr.Body.String())

				evt := eh.GetEvents(events.NewTraits())
				require.Len(t, evt, 1)
				data := evt[0].Data.(*openapi.HttpLog)
				require.Equal(t, "foo", data.Response.Body)
				require.Equal(t, "text/plain", data.Response.Headers["Content-Type"])
				require.Len(t, data.Actions, 1)
			},
		},
		{
			name:   "response body from res.Data is logged",
			config: getConfig(schematest.New("object", schematest.WithProperty("foo", schematest.New("string"))), "application/json"),
			handler: func(req *common.HttpEventRequest, res *common.HttpEventResponse) {
				res.Data = map[string]any{"foo": "bar"}
			},
			req: func() *http.Request {
				return httptest.NewRequest("get", "http://localhost/foo", nil)
			},
			test: func(t *testing.T, rr *httptest.ResponseRecorder, eh events.Handler) {
				require.Equal(t, `{"foo":"bar"}`, rr.Body.String())

				evt := eh.GetEvents(events.NewTraits())
				require.Len(t, evt, 1)
				data := evt[0].Data.(*openapi.HttpLog)
				require.Equal(t, len(rr.Body.String()), data.Response.Size)
				require.Equal(t, `{"foo":"bar"}`, data.Response.Body)
			},
		},
		{
			name:   "response body from res.Body is logged",
			config: getConfig(schematest.New("string"), "application/json"),
			handler: func(req *common.HttpEventRequest, res *common.HttpEventResponse) {
				res.Body = "foo"
			},
			req: func() *http.Request {
				return httptest.NewRequest("get", "http://localhost/foo", nil)
			},
			test: func(t *testing.T, rr *httptest.ResponseRecorder, eh events.Handler) {
				require.Equal(t, "foo", rr.Body.String())

				evt := eh.GetEvents(events.NewTraits())
				require.Len(t, evt, 1)
				data := evt[0].Data.(*openapi.HttpLog)
				require.Equal(t, 3, data.Response.Size)
				require.Equal(t, "foo", data.Response.Body)
			},
		},
		{
			name:   "binary response body from res.Data is logged",
			config: getConfig(schematest.New("string", schematest.WithFormat("binary")), "application/octet-stream"),
			handler: func(req *common.HttpEventRequest, res *common.HttpEventResponse) {
				res.Data = []byte("foo")
			},
			req: func() *http.Request {
				return httptest.NewRequest("get", "http://localhost/foo", nil)
			},
			test: func(t *testing.T, rr *httptest.ResponseRecorder, eh events.Handler) {
				require.Equal(t, "foo", rr.Body.String())

				evt := eh.GetEvents(events.NewTraits())
				require.Len(t, evt, 1)
				data := evt[0].Data.(*openapi.HttpLog)
				require.Equal(t, 3, data.Response.Size)
				require.Equal(t, "foo", data.Response.Body)
			},
		},
		{
			name: "set response header",
			config: func() *openapi.Config {
				return openapitest.NewConfig("3.0",
					openapitest.WithPath("/foo", openapitest.WithOperation(
						http.MethodGet,
						openapitest.WithResponse(http.StatusOK,
							openapitest.WithResponseHeader("foo", "", schematest.New("string")),
						),
					)))
			}(),
			handler: func(req *common.HttpEventRequest, res *common.HttpEventResponse) {
				res.Headers = map[string]any{"foo": "bar"}
			},
			req: func() *http.Request {
				return httptest.NewRequest("get", "http://localhost/foo", nil)
			},
			test: func(t *testing.T, rr *httptest.ResponseRecorder, eh events.Handler) {
				require.Equal(t, http.StatusOK, rr.Code)
				require.Equal(t, "bar", rr.Header().Get("foo"))

				evt := eh.GetEvents(events.NewTraits())
				require.Len(t, evt, 1)
				data := evt[0].Data.(*openapi.HttpLog)
				require.Equal(t, "bar", data.Response.Headers["Foo"])
				require.Len(t, data.Actions, 1)
			},
		},
	}

	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			logrus.SetOutput(io.Discard)

			m := &events.StoreManager{}
			m.SetStore(10, events.NewTraits().WithNamespace("http"))

			e := enginetest.HttpEventHandlerFunc(func(request *common.HttpEventRequest, response *common.HttpEventResponse) []*common.Action {
				tc.handler(request, response)
				return []*common.Action{
					{
						Duration: 16,
						Tags:     map[string]string{"foo": "bar"},
					},
				}
			})

			h := openapi.NewHandler(tc.config, e, m)
			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, tc.req())

			tc.test(t, rr, m)
		})
	}
}

func TestHandler_Response_Context(t *testing.T) {
	testcases := []struct {
		name string
		opt  openapitest.ConfigOptions
		req  func() *http.Request
		test func(t *testing.T, rr *httptest.ResponseRecorder)
	}{
		{
			name: "use query data in random response",
			opt: openapitest.WithPath("/foo",
				openapitest.WithOperation(http.MethodGet,
					openapitest.WithQueryParam("name", false, openapitest.WithParamSchema(schematest.New("string"))),
					openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json",
						openapitest.WithSchema(
							schematest.New("object", schematest.WithProperty("name", schematest.New("string")))),
					),
					),
				),
			),
			req: func() *http.Request {
				return httptest.NewRequest("get", "http://localhost/foo?name=foo", nil)
			},
			test: func(t *testing.T, rr *httptest.ResponseRecorder) {
				require.Equal(t, http.StatusOK, rr.Code)
				require.Equal(t, `{"name":"foo"}`, rr.Body.String())
			},
		},
		{
			name: "use from path parameter",
			opt: openapitest.WithPath("/users/{id}",
				openapitest.WithPathParam("id", openapitest.WithParamSchema(schematest.New("integer"))),
				openapitest.WithOperation(http.MethodGet,
					openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json",
						openapitest.WithSchema(
							schematest.New("object", schematest.WithProperty("id", schematest.New("integer")))),
					),
					),
				),
			),
			req: func() *http.Request {
				return httptest.NewRequest("get", "http://localhost/users/123", nil)
			},
			test: func(t *testing.T, rr *httptest.ResponseRecorder) {
				require.Equal(t, http.StatusOK, rr.Code)
				require.Equal(t, `{"id":123}`, rr.Body.String())
			},
		},
		{
			name: "parameter does not match response type",
			opt: openapitest.WithPath("/users/{id}",
				openapitest.WithPathParam("id", openapitest.WithParamSchema(schematest.New("integer"))),
				openapitest.WithOperation(http.MethodGet,
					openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json",
						openapitest.WithSchema(
							schematest.New("object",
								schematest.WithProperty("id", schematest.New("string")),
								schematest.WithRequired("id"),
							),
						),
					),
					),
				),
			),
			req: func() *http.Request {
				return httptest.NewRequest("get", "http://localhost/users/123", nil)
			},
			test: func(t *testing.T, rr *httptest.ResponseRecorder) {
				require.Equal(t, http.StatusOK, rr.Code)
				require.Equal(t, `{"id":"b4ddf623-4ea6-48e5-9292-541f028d1fdb"}`, rr.Body.String())
			},
		},
		{
			name: "parameter does not match response type but string to int",
			opt: openapitest.WithPath("/users/{id}",
				openapitest.WithPathParam("id", openapitest.WithParamSchema(schematest.New("string"))),
				openapitest.WithOperation(http.MethodGet,
					openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json",
						openapitest.WithSchema(
							schematest.New("object",
								schematest.WithProperty("id", schematest.New("integer")),
								schematest.WithRequired("id"),
							)),
					),
					),
				),
			),
			req: func() *http.Request {
				return httptest.NewRequest("get", "http://localhost/users/123", nil)
			},
			test: func(t *testing.T, rr *httptest.ResponseRecorder) {
				require.Equal(t, http.StatusOK, rr.Code)
				require.Equal(t, `{"id":123}`, rr.Body.String())
			},
		},
		{
			name: "response reference is nil",
			opt: openapitest.WithPath("/users",
				openapitest.WithOperation(http.MethodGet,
					openapitest.UseResponse(http.StatusOK, nil),
				),
			),
			req: func() *http.Request {
				return httptest.NewRequest("get", "http://localhost/users", nil)
			},
			test: func(t *testing.T, rr *httptest.ResponseRecorder) {
				require.Equal(t, http.StatusInternalServerError, rr.Code)
				require.Equal(t, "response not defined for HTTP status 200\n", rr.Body.String())
			},
		},
		{
			name: "from context and parameter is array ",
			opt: openapitest.WithPath("/foo",
				openapitest.WithOperation(http.MethodGet,
					openapitest.WithQueryParam(
						"name",
						false,
						openapitest.WithParamSchema(schematest.New("array", schematest.WithItems("string"))),
						openapitest.WithExplode(true)),
					openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json",
						openapitest.WithSchema(
							schematest.New("array", schematest.WithItems(
								"object", schematest.WithProperty("name", schematest.New("string"))),
							),
						),
					),
					),
				),
			),
			req: func() *http.Request {
				return httptest.NewRequest("get", "http://localhost/foo?name=foo&name=bar", nil)
			},
			test: func(t *testing.T, rr *httptest.ResponseRecorder) {
				require.Equal(t, http.StatusOK, rr.Code)
				require.Equal(t, `[{},{"name":"bar"},{"name":"bar"},{"name":"foo"},{}]`, rr.Body.String())
			},
		},
		{
			name: "path parameter is only used in the root object",
			opt: openapitest.WithPath("/foo/{name}",
				openapitest.WithPathParam("name", openapitest.WithParamSchema(schematest.New("string"))),
				openapitest.WithOperation(http.MethodGet,
					openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json",
						openapitest.WithSchema(nestedNameSchema()),
					),
					),
				),
			),
			req: func() *http.Request {
				req := httptest.NewRequest("get", "http://localhost/foo/acme", nil)
				return req
			},
			test: requireNameOnlyInRootObject,
		},
		{
			name: "query parameter is only used in the root object",
			opt: openapitest.WithPath("/foo",
				openapitest.WithOperation(http.MethodGet,
					openapitest.WithQueryParam("name", false, openapitest.WithParamSchema(schematest.New("string"))),
					openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json",
						openapitest.WithSchema(nestedNameSchema()),
					),
					),
				),
			),
			req: func() *http.Request {
				req := httptest.NewRequest("get", "http://localhost/foo?name=acme", nil)
				return req
			},
			test: requireNameOnlyInRootObject,
		},
		{
			name: "header parameter is only used in the root object",
			opt: openapitest.WithPath("/foo",
				openapitest.WithOperation(http.MethodGet,
					openapitest.WithHeaderParam("name", false, openapitest.WithParamSchema(schematest.New("string"))),
					openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json",
						openapitest.WithSchema(nestedNameSchema()),
					),
					),
				),
			),
			req: func() *http.Request {
				req := httptest.NewRequest("get", "http://localhost/foo", nil)
				req.Header.Set("name", "acme")
				return req
			},
			test: requireNameOnlyInRootObject,
		},
		{
			name: "cookie parameter is only used in the root object",
			opt: openapitest.WithPath("/foo",
				openapitest.WithOperation(http.MethodGet,
					openapitest.WithCookieParam("name", false, openapitest.WithParamSchema(schematest.New("string"))),
					openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json",
						openapitest.WithSchema(nestedNameSchema()),
					),
					),
				),
			),
			req: func() *http.Request {
				req := httptest.NewRequest("get", "http://localhost/foo", nil)
				req.AddCookie(&http.Cookie{Name: "name", Value: "acme"})
				return req
			},
			test: requireNameOnlyInRootObject,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			logrus.SetOutput(io.Discard)
			generator.Seed(11)

			config := openapitest.NewConfig("3.0", tc.opt)

			h := openapi.NewHandler(config, enginetest.NewEngine(), &events.StoreManager{})
			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, tc.req())

			tc.test(t, rr)
		})
	}
}

func nestedNameSchema() *schema.Schema {
	return schematest.New("object",
		schematest.WithProperty("name", schematest.New("string")),
		schematest.WithProperty("child", schematest.New("object",
			schematest.WithProperty("name", schematest.New("string")),
			schematest.WithRequired("name"))),
		schematest.WithRequired("name", "child"),
	)
}

func requireNameOnlyInRootObject(t *testing.T, rr *httptest.ResponseRecorder) {
	require.Equal(t, http.StatusOK, rr.Code)
	var v struct {
		Name  string
		Child struct{ Name string }
	}
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &v), rr.Body.String())
	require.Equal(t, "acme", v.Name)
	require.NotEqual(t, "acme", v.Child.Name)
}

// TestHandler_ResponseResolvedAfterHandlers covers how the response definition, the content
// type and the media type are selected after the event handlers changed the response.
func TestHandler_ResponseResolvedAfterHandlers(t *testing.T) {
	config := func(withDefault bool) *openapi.Config {
		opts := []openapitest.OperationOptions{
			openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json", openapitest.WithSchema(schematest.New("string")))),
		}
		if withDefault {
			opts = append(opts, openapitest.WithResponse(0, openapitest.WithContent("application/json", openapitest.WithSchema(schematest.New("string")))))
		}
		return openapitest.NewConfig("3.0", openapitest.WithInfo("Test", "", ""),
			openapitest.WithPath("/chat", openapitest.WithOperation(http.MethodGet, opts...)))
	}

	testcases := []struct {
		name    string
		config  *openapi.Config
		handler func(res *common.HttpEventResponse)
		status  int
		body    string
	}{
		{
			name:    "status code without definition uses default",
			config:  config(true),
			handler: func(res *common.HttpEventResponse) { res.StatusCode = http.StatusNotFound; res.Data = "gone" },
			status:  http.StatusNotFound,
			body:    `"gone"`,
		},
		{
			name:    "status code without definition and without default",
			config:  config(false),
			handler: func(res *common.HttpEventResponse) { res.StatusCode = http.StatusNotFound },
			status:  http.StatusInternalServerError,
			body:    "no configuration was found for HTTP status code 404, https://swagger.io/docs/specification/describing-responses\n",
		},
		{
			name:    "content type of the handler without definition",
			config:  config(false),
			handler: func(res *common.HttpEventResponse) { res.Headers["Content-Type"] = "text/plain" },
			status:  http.StatusInternalServerError,
			body:    "response has no definition for content type: text/plain\n",
		},
		{
			name:    "empty content type of the handler uses the requested one",
			config:  config(false),
			handler: func(res *common.HttpEventResponse) { res.Headers["Content-Type"] = []string{}; res.Data = "foo" },
			status:  http.StatusOK,
			body:    `"foo"`,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			logrus.SetOutput(io.Discard)
			h := openapi.NewHandler(tc.config, enginetest.HttpEventHandlerFunc(func(_ *common.HttpEventRequest, res *common.HttpEventResponse) []*common.Action {
				tc.handler(res)
				return nil
			}), &events.StoreManager{})
			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, httptest.NewRequest("GET", "http://localhost/chat", nil))

			require.Equal(t, tc.status, rr.Code)
			require.Equal(t, tc.body, rr.Body.String())
		})
	}
}

// TestHandler_ResponseRebuild covers response.rebuild(status): the whole response is built again
// from the specification, whatever the handlers set before.
func TestHandler_ResponseRebuild(t *testing.T) {
	config := func() *openapi.Config {
		return openapitest.NewConfig("3.0", openapitest.WithInfo("Test", "", ""),
			openapitest.WithPath("/pets", openapitest.WithOperation(http.MethodGet,
				openapitest.WithResponse(http.StatusOK,
					openapitest.WithContent("application/json", openapitest.WithSchema(schematest.New("string"))),
					openapitest.WithContent("application/xml", openapitest.WithSchema(schematest.New("string"))),
					openapitest.WithContent("text/plain", openapitest.WithSchema(schematest.New("string")))),
				openapitest.WithResponse(http.StatusNotFound,
					openapitest.WithResponseHeader("X-Reason", "", schematest.New("string", schematest.WithEnum([]any{"missing"}))),
					openapitest.WithContent("application/json",
						openapitest.WithSchema(schematest.New("string")),
						openapitest.WithExampleValue("not found"))),
				openapitest.WithResponse(http.StatusBadRequest,
					openapitest.WithContent("application/json",
						openapitest.WithSchema(schematest.New("string")),
						openapitest.WithExampleValue("bad")),
					openapitest.WithContent("application/xml",
						openapitest.WithSchema(schematest.New("string")),
						openapitest.WithExampleValue("bad")),
					openapitest.WithContent("text/plain",
						openapitest.WithSchema(schematest.New("string")),
						openapitest.WithExampleValue("bad"))),
				openapitest.WithResponse(http.StatusGone,
					openapitest.WithContent("text/event-stream",
						openapitest.WithItemSchema(schematest.New("string")))),
			)))
	}
	serveAccepting := func(t *testing.T, accept string, handler func(res *common.HttpEventResponse)) *httptest.ResponseRecorder {
		logrus.SetOutput(io.Discard)
		h := openapi.NewHandler(config(), enginetest.HttpEventHandlerFunc(func(_ *common.HttpEventRequest, res *common.HttpEventResponse) []*common.Action {
			handler(res)
			return nil
		}), &events.StoreManager{})
		rr := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "http://localhost/pets", nil)
		if accept != "" {
			r.Header.Set("Accept", accept)
		}
		h.ServeHTTP(rr, r)
		return rr
	}
	serve := func(t *testing.T, handler func(res *common.HttpEventResponse)) *httptest.ResponseRecorder {
		return serveAccepting(t, "", handler)
	}

	t.Run("status, headers and data come from the specification", func(t *testing.T) {
		rr := serve(t, func(res *common.HttpEventResponse) {
			res.Headers["X-Other"] = "foo"
			res.Rebuild(http.StatusNotFound, "")
		})

		require.Equal(t, http.StatusNotFound, rr.Code)
		require.Equal(t, `"not found"`, rr.Body.String())
		require.Equal(t, "missing", rr.Header().Get("X-Reason"))
		require.Empty(t, rr.Header().Get("X-Other"))
		require.Equal(t, "application/json", rr.Header().Get("Content-Type"))
	})

	t.Run("body set before is reset", func(t *testing.T) {
		rr := serve(t, func(res *common.HttpEventResponse) {
			res.Body = "set by the handler"
			res.Rebuild(http.StatusNotFound, "")
		})

		require.Equal(t, `"not found"`, rr.Body.String())
	})

	t.Run("data set before is reset for a streaming media type", func(t *testing.T) {
		var data any = "unset"
		serve(t, func(res *common.HttpEventResponse) {
			res.Data = "set by the handler"
			res.Rebuild(http.StatusGone, "")
			data = res.Data
		})

		require.Nil(t, data)
	})

	t.Run("status without definition panics with the known message", func(t *testing.T) {
		var recovered any
		serve(t, func(res *common.HttpEventResponse) {
			defer func() { recovered = recover() }()
			res.Rebuild(http.StatusTeapot, "")
		})

		require.Equal(t, "no configuration was found for HTTP status code 418, https://swagger.io/docs/specification/describing-responses", fmt.Sprint(recovered))
	})

	t.Run("content type without definition panics with the known message", func(t *testing.T) {
		var recovered any
		serve(t, func(res *common.HttpEventResponse) {
			defer func() { recovered = recover() }()
			res.Rebuild(http.StatusNotFound, "text/plain")
		})

		require.Equal(t, "content type 'text/plain' is not specified for HTTP status code 404", fmt.Sprint(recovered))
	})

	t.Run("without content type the Accept header of the request chooses", func(t *testing.T) {
		for _, accept := range []string{"application/json", "application/xml", "text/plain"} {
			t.Run(accept, func(t *testing.T) {
				// map order is random, so repeat until a random pick would have shown
				for i := 0; i < 30; i++ {
					rr := serveAccepting(t, accept, func(res *common.HttpEventResponse) {
						res.Rebuild(http.StatusBadRequest, "")
					})

					require.Equal(t, http.StatusBadRequest, rr.Code, rr.Body.String())
					require.Equal(t, accept, rr.Header().Get("Content-Type"), "request %v", i)
					if accept == "application/json" {
						require.Equal(t, `"bad"`, rr.Body.String())
					}
				}
			})
		}
	})
}

// TestHandler_ContentTypeChoice covers how the response and response.rebuild choose the content type
// when the Accept header does not name one of the defined types.
func TestHandler_ContentTypeChoice(t *testing.T) {
	const repeat = 30 // the choice is random, so repeat until a wrong one would have shown

	// the 200 response defines what the request asked for, the 400 response what a rebuild answers with
	config := func(ok string, badRequest ...string) *openapi.Config {
		content := func(contentTypes ...string) []openapitest.ResponseOptions {
			var contents []openapitest.ResponseOptions
			for _, ct := range contentTypes {
				contents = append(contents, openapitest.WithContent(ct,
					openapitest.WithSchema(schematest.New("string")),
					openapitest.WithExampleValue("bad")))
			}
			return contents
		}
		return openapitest.NewConfig("3.0", openapitest.WithInfo("Test", "", ""),
			openapitest.WithPath("/pets", openapitest.WithOperation(http.MethodGet,
				openapitest.WithResponse(http.StatusOK, content(ok)...),
				openapitest.WithResponse(http.StatusBadRequest, content(badRequest...)...))))
	}
	serve := func(cfg *openapi.Config, accept string, handler func(res *common.HttpEventResponse)) *httptest.ResponseRecorder {
		logrus.SetOutput(io.Discard)
		h := openapi.NewHandler(cfg, enginetest.HttpEventHandlerFunc(func(_ *common.HttpEventRequest, res *common.HttpEventResponse) []*common.Action {
			if handler != nil {
				handler(res)
			}
			return nil
		}), &events.StoreManager{})
		rr := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "http://localhost/pets", nil)
		if accept != "" {
			r.Header.Set("Accept", accept)
		}
		h.ServeHTTP(rr, r)
		return rr
	}
	rebuild := func(res *common.HttpEventResponse) { res.Rebuild(http.StatusBadRequest, "") }

	t.Run("rebuild without match in the response uses its only content type", func(t *testing.T) {
		cfg := config("*/*", "application/problem+json")
		for i := 0; i < repeat; i++ {
			rr := serve(cfg, "application/json", rebuild)

			require.Equal(t, http.StatusBadRequest, rr.Code, rr.Body.String())
			require.Equal(t, "application/problem+json", rr.Header().Get("Content-Type"))
		}
	})

	t.Run("rebuild without match in the response uses one of its content types", func(t *testing.T) {
		cfg := config("*/*", "application/json", "application/xml", "text/plain")
		seen := map[string]bool{}
		for i := 0; i < repeat; i++ {
			rr := serve(cfg, "image/png", rebuild)

			require.Equal(t, http.StatusBadRequest, rr.Code, rr.Body.String())
			ct := rr.Header().Get("Content-Type")
			require.Contains(t, []string{"application/json", "application/xml", "text/plain"}, ct)
			seen[ct] = true
		}
		require.Greater(t, len(seen), 1, "random choice among the defined types")
	})

	t.Run("rebuild without Accept uses one of its content types", func(t *testing.T) {
		for _, accept := range []string{"", "*/*"} {
			cfg := config("*/*", "application/json", "application/xml", "text/plain")
			for i := 0; i < repeat; i++ {
				rr := serve(cfg, accept, rebuild)

				require.Equal(t, http.StatusBadRequest, rr.Code, rr.Body.String())
				require.Contains(t, []string{"application/json", "application/xml", "text/plain"},
					rr.Header().Get("Content-Type"), "accept %q", accept)
			}
		}
	})

	t.Run("range in the specification gives a type of that range", func(t *testing.T) {
		testcases := []struct {
			name    string
			handler func(res *common.HttpEventResponse)
		}{
			{name: "response"},
			{name: "rebuild", handler: rebuild},
		}
		for _, tc := range testcases {
			for _, accept := range []string{"", "*/*", "application/json, text/plain, */*", "text/html, image/*, */*;q=0.8"} {
				t.Run(fmt.Sprintf("%v accept %q", tc.name, accept), func(t *testing.T) {
					cfg := config("application/*", "application/*")
					for i := 0; i < repeat; i++ {
						rr := serve(cfg, accept, tc.handler)

						ct := rr.Header().Get("Content-Type")
						require.NotEqual(t, http.StatusInternalServerError, rr.Code, rr.Body.String())
						require.True(t, strings.HasPrefix(ct, "application/"), "content type %q", ct)
						require.NotEqual(t, "application/*", ct)
					}
				})
			}
		}
	})

	t.Run("range without known types is answered", func(t *testing.T) {
		// no MIME type is known for font and the range used to fall back to a random type of any kind
		for _, key := range []string{"font/*", "multipart/*"} {
			for _, accept := range []string{"", "*/*"} {
				cfg := config(key, key)
				for i := 0; i < repeat; i++ {
					rr := serve(cfg, accept, nil)

					require.NotEqual(t, http.StatusInternalServerError, rr.Code, rr.Body.String())
					require.True(t, strings.HasPrefix(rr.Header().Get("Content-Type"), strings.TrimSuffix(key, "*")),
						"key %v accept %q: %q", key, accept, rr.Header().Get("Content-Type"))
				}
			}
		}
	})

	t.Run("explicit content type is used as given", func(t *testing.T) {
		cfg := config("*/*", "application/json", "application/xml", "text/plain")
		for i := 0; i < repeat; i++ {
			rr := serve(cfg, "application/json", func(res *common.HttpEventResponse) {
				res.Rebuild(http.StatusBadRequest, "text/plain")
			})

			require.Equal(t, "text/plain", rr.Header().Get("Content-Type"))
		}
	})
}

// TestHandler_ContentTypeRangeWithStructuredSchema: a range that includes application/json is answered
// as application/json, so an object or an array never ends in 500.
func TestHandler_ContentTypeRangeWithStructuredSchema(t *testing.T) {
	object := schematest.New("object",
		schematest.WithProperty("name", schematest.New("string")),
		schematest.WithRequired("name"))
	array := schematest.New("array", schematest.WithItems("string"))

	serve := func(key string, s *schema.Schema, accept string, handler func(res *common.HttpEventResponse)) *httptest.ResponseRecorder {
		logrus.SetOutput(io.Discard)
		cfg := openapitest.NewConfig("3.0", openapitest.WithInfo("Test", "", ""),
			openapitest.WithPath("/pets", openapitest.WithOperation(http.MethodGet,
				openapitest.WithResponse(http.StatusOK,
					openapitest.WithContent(key, openapitest.WithSchema(s))),
				openapitest.WithResponse(http.StatusBadRequest,
					openapitest.WithContent(key, openapitest.WithSchema(s))))))
		h := openapi.NewHandler(cfg, enginetest.HttpEventHandlerFunc(func(_ *common.HttpEventRequest, res *common.HttpEventResponse) []*common.Action {
			if handler != nil {
				handler(res)
			}
			return nil
		}), &events.StoreManager{})
		rr := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "http://localhost/pets", nil)
		if accept != "" {
			r.Header.Set("Accept", accept)
		}
		h.ServeHTTP(rr, r)
		return rr
	}

	testcases := []struct {
		name    string
		key     string
		accept  string
		handler func(res *common.HttpEventResponse)
		status  int
	}{
		{name: "response, no Accept", key: "application/*", accept: "", status: http.StatusOK},
		{name: "response, Accept */*", key: "application/*", accept: "*/*", status: http.StatusOK},
		{name: "response, Accept application/*", key: "application/*", accept: "application/*", status: http.StatusOK},
		{name: "rebuild, no Accept", key: "application/*", accept: "", status: http.StatusBadRequest,
			handler: func(res *common.HttpEventResponse) { res.Rebuild(http.StatusBadRequest, "") }},
		{name: "rebuild, Accept */*", key: "application/*", accept: "*/*", status: http.StatusBadRequest,
			handler: func(res *common.HttpEventResponse) { res.Rebuild(http.StatusBadRequest, "") }},
		{name: "rebuild, Accept application/*", key: "application/*", accept: "application/*", status: http.StatusBadRequest,
			handler: func(res *common.HttpEventResponse) { res.Rebuild(http.StatusBadRequest, "") }},
		{name: "key */*, Accept application/*", key: "*/*", accept: "application/*", status: http.StatusOK},
	}
	for _, tc := range testcases {
		t.Run("object "+tc.name, func(t *testing.T) {
			rr := serve(tc.key, object, tc.accept, tc.handler)

			ct := rr.Header().Get("Content-Type")
			require.Equal(t, tc.status, rr.Code, "content type %q: %s", ct, rr.Body.String())
			require.Equal(t, "application/json", ct)
			var v map[string]any
			require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &v), rr.Body.String())
			require.Contains(t, v, "name", rr.Body.String())
		})
	}

	t.Run("array response, Accept application/*", func(t *testing.T) {
		rr := serve("application/*", array, "application/*", nil)

		ct := rr.Header().Get("Content-Type")
		require.Equal(t, http.StatusOK, rr.Code, "content type %q: %s", ct, rr.Body.String())
		require.Equal(t, "application/json", ct)
		var v []any
		require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &v), rr.Body.String())
	})
}

// TestHandler_ContentTypeRangeValues: the type of a range that includes application/json depends on
// what the value can be. A string keeps a random type of the range and its body without quotes.
func TestHandler_ContentTypeRangeValues(t *testing.T) {
	const repeat = 30 // the random type of a string is drawn at random

	serve := func(key string, accept string, mt []openapitest.ContentOptions, handler func(res *common.HttpEventResponse)) *httptest.ResponseRecorder {
		logrus.SetOutput(io.Discard)
		cfg := openapitest.NewConfig("3.0", openapitest.WithInfo("Test", "", ""),
			openapitest.WithPath("/pets", openapitest.WithOperation(http.MethodGet,
				openapitest.WithResponse(http.StatusOK, openapitest.WithContent(key, mt...)))))
		h := openapi.NewHandler(cfg, enginetest.HttpEventHandlerFunc(func(_ *common.HttpEventRequest, res *common.HttpEventResponse) []*common.Action {
			if handler != nil {
				handler(res)
			}
			return nil
		}), &events.StoreManager{})
		rr := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "http://localhost/pets", nil)
		if accept != "" {
			r.Header.Set("Accept", accept)
		}
		h.ServeHTTP(rr, r)
		return rr
	}
	data := func(v any) func(res *common.HttpEventResponse) {
		return func(res *common.HttpEventResponse) { res.Data = v }
	}
	schemaTrue := true
	withSchema := func(s *schema.Schema) []openapitest.ContentOptions {
		return []openapitest.ContentOptions{openapitest.WithSchema(s)}
	}

	t.Run("a value that is not a string is sent as JSON", func(t *testing.T) {
		testcases := []struct {
			name    string
			mt      []openapitest.ContentOptions
			handler func(res *common.HttpEventResponse)
			body    string
		}{
			{name: "boolean", mt: withSchema(schematest.New("boolean")), handler: data(true), body: `true`},
			{name: "integer", mt: withSchema(schematest.New("integer")), handler: data(42), body: `42`},
			{name: "no schema, string from a script", handler: data("hello"), body: `"hello"`},
			{name: "no schema, object from a script", handler: data(map[string]any{"id": 1}), body: `{"id":1}`},
			{name: "object from a script", mt: withSchema(schematest.New("object", schematest.WithProperty("id", schematest.New("integer")))),
				handler: data(map[string]any{"id": 1}), body: `{"id":1}`},
			{name: "example object", mt: []openapitest.ContentOptions{
				openapitest.WithSchema(schematest.New("object", schematest.WithProperty("name", schematest.New("string")))),
				openapitest.WithExampleValue(map[string]any{"name": "Gidget"})}, body: `{"name":"Gidget"}`},
			{name: "boolean schema", mt: withSchema(&schema.Schema{Boolean: &schemaTrue}), handler: data(map[string]any{"id": 1}), body: `{"id":1}`},
			{name: "string or object", mt: withSchema(schematest.NewTypes([]string{"string", "object"})), handler: data(map[string]any{"id": 1}), body: `{"id":1}`},
		}
		for _, tc := range testcases {
			for _, accept := range []string{"", "*/*", "application/*"} {
				t.Run(fmt.Sprintf("%v accept %q", tc.name, accept), func(t *testing.T) {
					rr := serve("application/*", accept, tc.mt, tc.handler)

					require.Equal(t, http.StatusOK, rr.Code, rr.Body.String())
					require.Equal(t, "application/json", rr.Header().Get("Content-Type"))
					require.JSONEq(t, tc.body, rr.Body.String())
				})
			}
		}
	})

	t.Run("a string keeps a random type and its body without quotes", func(t *testing.T) {
		testcases := []struct {
			name string
			s    *schema.Schema
		}{
			{name: "string", s: schematest.New("string")},
			{name: "binary string", s: schematest.New("string", schematest.WithFormat("binary"))},
			{name: "nullable string, type list", s: schematest.NewTypes([]string{"string", "null"})},
			{name: "nullable string, nullable", s: schematest.New("string", schematest.IsNullable(true))},
			{name: "binary string in allOf", s: schematest.NewAllOf(schematest.New("string", schematest.WithFormat("binary")))},
		}
		for _, tc := range testcases {
			for _, accept := range []string{"", "*/*", "application/*"} {
				t.Run(fmt.Sprintf("%v accept %q", tc.name, accept), func(t *testing.T) {
					for i := 0; i < repeat; i++ {
						rr := serve("application/*", accept, withSchema(tc.s), data("abc"))

						ct := rr.Header().Get("Content-Type")
						require.Equal(t, http.StatusOK, rr.Code, "content type %q: %s", ct, rr.Body.String())
						require.True(t, strings.HasPrefix(ct, "application/"), "content type %q", ct)
						require.NotEqual(t, "application/json", ct)
						require.NotEqual(t, "application/*", ct)
						// a random XML type wraps the value in an element, but never in JSON quotes
						require.Contains(t, rr.Body.String(), "abc")
						require.NotContains(t, rr.Body.String(), `"abc"`)
					}
				})
			}
		}
	})

	t.Run("key */* without a specific Accept stays application/json, also for a string", func(t *testing.T) {
		for _, accept := range []string{"", "*/*"} {
			rr := serve("*/*", accept, withSchema(schematest.New("string")), data("abc"))

			require.Equal(t, http.StatusOK, rr.Code, rr.Body.String())
			require.Equal(t, "application/json", rr.Header().Get("Content-Type"), "accept %q", accept)
			require.Equal(t, `"abc"`, rr.Body.String())
		}
	})

	t.Run("key */* and Accept application/* gives a random application type for a string", func(t *testing.T) {
		for i := 0; i < repeat; i++ {
			rr := serve("*/*", "application/*", withSchema(schematest.New("string")), data("abc"))

			ct := rr.Header().Get("Content-Type")
			require.True(t, strings.HasPrefix(ct, "application/"), "content type %q", ct)
			require.NotEqual(t, "application/json", ct)
			require.NotContains(t, rr.Body.String(), `"abc"`)
		}
	})

	t.Run("a specific Accept wins over application/json", func(t *testing.T) {
		rr := serve("application/*", "application/xml", withSchema(schematest.New("object",
			schematest.WithProperty("name", schematest.New("string")))), data(map[string]any{"name": "Gidget"}))

		require.Equal(t, http.StatusOK, rr.Code, rr.Body.String())
		require.Equal(t, "application/xml", rr.Header().Get("Content-Type"))
		require.Contains(t, rr.Body.String(), "<name>Gidget</name>")
	})

	t.Run("a range without application/json keeps a random type", func(t *testing.T) {
		for i := 0; i < repeat; i++ {
			rr := serve("text/*", "", withSchema(schematest.New("string")), data("abc"))

			require.Equal(t, http.StatusOK, rr.Code, rr.Body.String())
			require.True(t, strings.HasPrefix(rr.Header().Get("Content-Type"), "text/"), rr.Header().Get("Content-Type"))
		}
	})
}

// A response of a script or an example that doesn't match its schema is a problem of the mock, so it
// is logged at ERROR. The test uses the global logrus hook and therefore does not run in parallel.
func TestHandler_Response_ValidationErrors(t *testing.T) {
	cfg := openapitest.NewConfig("3.0", openapitest.WithInfo("Pets", "", ""),
		openapitest.WithPath("/pets", openapitest.WithOperation(http.MethodGet,
			openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json",
				openapitest.WithSchema(schematest.New("array", schematest.WithItems("integer"))))))))
	hook := test.NewGlobal()
	defer hook.Reset()
	eh := &eventstest.Handler{}
	h := openapi.NewHandler(cfg, enginetest.HttpEventHandlerFunc(func(_ *common.HttpEventRequest, res *common.HttpEventResponse) []*common.Action {
		res.Data = []any{1, "a"}
		return nil
	}), eh)
	rr := httptest.NewRecorder()

	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "http://localhost/pets", nil))

	require.Equal(t, http.StatusInternalServerError, rr.Code)
	require.Contains(t, rr.Body.String(), "HTTP body marshalling failed.")
	path := "/1"
	require.Equal(t, []events.ValidationError{{
		Location: "response.body", Path: &path, Keyword: "type", Message: "invalid type, expected integer but got string",
	}}, eh.Events[0].Data.(*openapi.HttpLog).ValidationErrors)
	require.Equal(t, logrus.ErrorLevel, hook.LastEntry().Level)
}
