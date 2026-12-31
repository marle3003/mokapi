package openapi_test

import (
	"io"
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"mokapi/providers/openapi"
	"mokapi/providers/openapi/openapitest"
	"mokapi/providers/openapi/schema/schematest"
	"mokapi/runtime/events"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// A request body is optional if `required` is false or omitted. A request without a body
// must then be accepted, whatever the Content-Type header and the contents say.

// optionalBody defines an optional request body. The flag selects `required: false`
// over an omitted `required`.
func optionalBody(explicitFalse bool, opts ...openapitest.RequestBodyOptions) openapitest.OperationOptions {
	body := openapitest.WithRequestBody("", false, opts...)
	return func(o *openapi.Operation) {
		body(o)
		if !explicitFalse {
			o.RequestBody.Value.Required = nil
		}
	}
}

var optionalBodyVariants = []struct {
	name          string
	explicitFalse bool
}{
	{name: "required omitted", explicitFalse: false},
	{name: "required false", explicitFalse: true},
}

func jsonObjectContent() openapitest.RequestBodyOptions {
	return openapitest.WithRequestContent("application/json",
		openapitest.WithSchema(schematest.New("object", schematest.WithProperty("name", schematest.New("string")))))
}

// vendorJsonObjectContent is a second content that rejects an empty body. An XML content
// would accept it and make the result depend on the iteration order of the contents.
func vendorJsonObjectContent() openapitest.RequestBodyOptions {
	return openapitest.WithRequestContent("application/vnd.foo+json",
		openapitest.WithSchema(schematest.New("object", schematest.WithProperty("name", schematest.New("string")))))
}

// requestWithoutBody has no body and a known length of 0, like a POST without payload.
func requestWithoutBody(contentType string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "https://foo.bar/foo", nil)
	if contentType != "" {
		r.Header.Set("Content-Type", contentType)
	}
	return r
}

// requestWithEmptyChunkedBody has an empty body of unknown length (ContentLength -1),
// like a request sent with Transfer-Encoding: chunked.
func requestWithEmptyChunkedBody(contentType string) *http.Request {
	r := requestWithoutBody(contentType)
	r.Body = io.NopCloser(strings.NewReader(""))
	r.ContentLength = -1
	return r
}

func TestBodyFromRequest_OptionalBodyWithoutBody(t *testing.T) {
	testcases := []struct {
		name     string
		contents []openapitest.RequestBodyOptions
		request  func() *http.Request
	}{
		{
			name:     "no Content-Type, one content",
			contents: []openapitest.RequestBodyOptions{jsonObjectContent()},
			request:  func() *http.Request { return requestWithoutBody("") },
		},
		{
			name:     "Content-Type application/json",
			contents: []openapitest.RequestBodyOptions{jsonObjectContent()},
			request:  func() *http.Request { return requestWithoutBody("application/json") },
		},
		{
			name:     "no Content-Type, several contents",
			contents: []openapitest.RequestBodyOptions{jsonObjectContent(), vendorJsonObjectContent()},
			request:  func() *http.Request { return requestWithoutBody("") },
		},
		{
			name:     "Content-Type application/json, several contents",
			contents: []openapitest.RequestBodyOptions{jsonObjectContent(), vendorJsonObjectContent()},
			request:  func() *http.Request { return requestWithoutBody("application/json") },
		},
		{
			name:     "empty chunked body, no Content-Type",
			contents: []openapitest.RequestBodyOptions{jsonObjectContent()},
			request:  func() *http.Request { return requestWithEmptyChunkedBody("") },
		},
		{
			name:     "empty chunked body, Content-Type application/json",
			contents: []openapitest.RequestBodyOptions{jsonObjectContent()},
			request:  func() *http.Request { return requestWithEmptyChunkedBody("application/json") },
		},
	}

	for _, variant := range optionalBodyVariants {
		for _, tc := range testcases {
			t.Run(variant.name+", "+tc.name, func(t *testing.T) {
				op := openapitest.NewOperation(optionalBody(variant.explicitFalse, tc.contents...))

				_, err := openapi.BodyFromRequest(tc.request(), op)

				require.NoError(t, err)
			})
		}
	}
}

func TestBodyFromRequest_RequiredBodyWithoutBody(t *testing.T) {
	testcases := []struct {
		name    string
		request func() *http.Request
	}{
		{
			name:    "no Content-Type",
			request: func() *http.Request { return requestWithoutBody("") },
		},
		{
			name:    "Content-Type application/json",
			request: func() *http.Request { return requestWithoutBody("application/json") },
		},
		{
			name:    "empty chunked body, no Content-Type",
			request: func() *http.Request { return requestWithEmptyChunkedBody("") },
		},
		{
			name:    "empty chunked body, Content-Type application/json",
			request: func() *http.Request { return requestWithEmptyChunkedBody("application/json") },
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			op := openapitest.NewOperation(
				openapitest.WithRequestBody("", true, jsonObjectContent()))

			_, err := openapi.BodyFromRequest(tc.request(), op)

			require.EqualError(t, err, "request body is required")
		})
	}
}

func TestBodyFromRequest_OptionalBodyStillValidated(t *testing.T) {
	testcases := []struct {
		name     string
		body     string
		expected string
	}{
		{name: "invalid JSON", body: "{", expected: "invalid json format"},
		{name: "only whitespace", body: " ", expected: "invalid json format"},
		{name: "body does not match the schema", body: `{"name": 1}`, expected: "invalid type, expected string but got"},
	}

	for _, variant := range optionalBodyVariants {
		for _, tc := range testcases {
			t.Run(variant.name+", "+tc.name, func(t *testing.T) {
				op := openapitest.NewOperation(optionalBody(variant.explicitFalse, jsonObjectContent()))
				r := httptest.NewRequest(http.MethodPost, "https://foo.bar/foo", strings.NewReader(tc.body))
				r.Header.Set("Content-Type", "application/json")

				_, err := openapi.BodyFromRequest(r, op)

				require.ErrorContains(t, err, tc.expected)
			})
		}
	}
}

func TestHandler_OptionalRequestBodyWithoutBody(t *testing.T) {
	testcases := []struct {
		name    string
		request func() *http.Request
	}{
		{name: "no Content-Type", request: func() *http.Request { return requestWithoutBody("") }},
		{name: "Content-Type application/json", request: func() *http.Request { return requestWithoutBody("application/json") }},
		{name: "empty chunked body", request: func() *http.Request { return requestWithEmptyChunkedBody("application/json") }},
	}

	for _, variant := range optionalBodyVariants {
		for _, tc := range testcases {
			t.Run(variant.name+", "+tc.name, func(t *testing.T) {
				config := openapitest.NewConfig("3.0.0",
					openapitest.WithServer("http://localhost", ""),
					openapitest.WithPath("/foo",
						openapitest.WithOperation("post",
							optionalBody(variant.explicitFalse, jsonObjectContent()),
							openapitest.WithResponse(200),
						),
					),
				)
				var received *common.HttpEventRequest
				e := enginetest.HttpEventHandlerFunc(func(request *common.HttpEventRequest, response *common.HttpEventResponse) []*common.Action {
					received = request
					return nil
				})
				store := events.NewStoreManager(&index{})
				store.SetStore(10, events.NewTraits().WithNamespace("http"))
				handler := openapi.NewHandler(config, e, store)

				r := tc.request()
				r.URL.Host = "localhost"
				r.URL.Scheme = "http"
				rr := httptest.NewRecorder()
				err := handler.ServeHTTP(rr, r)

				require.Nil(t, err)
				require.Equal(t, 200, rr.Code, rr.Body.String())
				require.NotNil(t, received, "the script handler is called")
			})
		}
	}
}

func TestHandler_RequiredRequestBodyWithoutBody(t *testing.T) {
	config := openapitest.NewConfig("3.0.0",
		openapitest.WithServer("http://localhost", ""),
		openapitest.WithPath("/foo",
			openapitest.WithOperation("post",
				openapitest.WithRequestBody("", true, jsonObjectContent()),
				openapitest.WithResponse(200),
			),
		),
	)
	store := events.NewStoreManager(&index{})
	store.SetStore(10, events.NewTraits().WithNamespace("http"))
	handler := openapi.NewHandler(config, enginetest.NewEngine(), store)

	r := httptest.NewRequest(http.MethodPost, "http://localhost/foo", nil)
	r.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	err := handler.ServeHTTP(rr, r)

	require.Nil(t, err)
	require.Equal(t, 500, rr.Code)
	require.Contains(t, rr.Body.String(), "request body is required")
}

func TestOperationMatch_ValidateRequest_OptionalBodyWithoutBody(t *testing.T) {
	testcases := []struct {
		name    string
		headers map[string]string
	}{
		{name: "no Content-Type", headers: nil},
		{name: "Content-Type application/json", headers: map[string]string{"Content-Type": "application/json"}},
	}

	for _, variant := range optionalBodyVariants {
		for _, tc := range testcases {
			t.Run(variant.name+", "+tc.name, func(t *testing.T) {
				config := openapitest.NewConfig("3.0",
					openapitest.WithPath("/foo",
						openapitest.WithOperation("post",
							optionalBody(variant.explicitFalse, jsonObjectContent()),
							openapitest.WithResponse(200))))
				match, err := config.ResolveOperation("POST", "/foo")
				require.NoError(t, err)

				errs := match.ValidateRequest(tc.headers, "")

				require.Empty(t, errs)
			})
		}
	}
}
