package openapi_test

import (
	"errors"
	"fmt"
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

// An empty optional request body has no value and is not parsed, whatever the content type
// says. These tests complete request_body_optional_test.go for every kind of parser.

func contentOf(contentType, schemaType string) openapitest.RequestBodyOptions {
	return openapitest.WithRequestContent(contentType,
		openapitest.WithSchema(schematest.New(schemaType)))
}

// parserCases has one content type per parser. Except for XML, the parser would reject empty
// data with this schema, so the cases fail if an empty body is parsed.
var parserCases = []struct {
	contentType string
	schemaType  string
}{
	{"application/json", "object"},
	{"multipart/form-data", "object"},
	{"text/plain", "object"},
	{"application/octet-stream", "object"},
	{"application/x-www-form-urlencoded", "string"},
	{"application/xml", "object"},
}

func TestBodyFromRequest_OptionalEmptyBodyHasNoValue(t *testing.T) {
	requests := []struct {
		name string
		new  func(contentType string) *http.Request
	}{
		{"no body", requestWithoutBody},
		{"empty chunked body", requestWithEmptyChunkedBody},
	}

	for _, pc := range parserCases {
		for _, rq := range requests {
			for _, variant := range optionalBodyVariants {
				t.Run(pc.contentType+", "+rq.name+", "+variant.name, func(t *testing.T) {
					op := openapitest.NewOperation(optionalBody(variant.explicitFalse, contentOf(pc.contentType, pc.schemaType)))

					body, err := openapi.BodyFromRequest(rq.new(pc.contentType), op)

					require.NoError(t, err)
					require.NotNil(t, body)
					require.Nil(t, body.Value)
					require.Equal(t, "", body.Raw)
				})
			}
		}
	}
}

func TestBodyFromRequest_OptionalBodyWithUndefinedContentType(t *testing.T) {
	t.Run("without a body it is accepted", func(t *testing.T) {
		op := openapitest.NewOperation(optionalBody(true, jsonObjectContent()))

		body, err := openapi.BodyFromRequest(requestWithoutBody("text/csv"), op)

		require.NoError(t, err)
		require.Nil(t, body.Value)
	})
	t.Run("with a body it is rejected", func(t *testing.T) {
		op := openapitest.NewOperation(optionalBody(true, jsonObjectContent()))
		r := httptest.NewRequest(http.MethodPost, "https://foo.bar/foo", strings.NewReader("a,b"))
		r.Header.Set("Content-Type", "text/csv")

		body, err := openapi.BodyFromRequest(r, op)

		require.Error(t, err)
		require.Contains(t, err.Error(), "Unsupported Content-Type: text/csv")
		require.Equal(t, "a,b", body.Raw)
	})
	t.Run("a required body is missing", func(t *testing.T) {
		op := openapitest.NewOperation(openapitest.WithRequestBody("", true, jsonObjectContent()))

		_, err := openapi.BodyFromRequest(requestWithoutBody("text/csv"), op)

		require.EqualError(t, err, "request body is required")
	})
}

func TestBodyFromRequest_RequiredEmptyChunkedBody(t *testing.T) {
	for _, pc := range parserCases {
		t.Run(pc.contentType, func(t *testing.T) {
			op := openapitest.NewOperation(openapitest.WithRequestBody("", true, contentOf(pc.contentType, pc.schemaType)))

			_, err := openapi.BodyFromRequest(requestWithEmptyChunkedBody(pc.contentType), op)

			require.EqualError(t, err, "request body is required")
		})
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("connection reset") }

func TestBodyFromRequest_ReadError(t *testing.T) {
	testcases := []struct {
		name        string
		contentType string
		expected    string
	}{
		{"no Content-Type", "", "read request body failed: connection reset"},
		{"defined Content-Type", "application/json", "read request body 'application/json' failed: connection reset"},
		{"undefined Content-Type", "text/csv", "read request body failed: connection reset"},
	}

	for _, required := range []bool{true, false} {
		for _, tc := range testcases {
			t.Run(fmt.Sprintf("%s, required %v", tc.name, required), func(t *testing.T) {
				op := openapitest.NewOperation(openapitest.WithRequestBody("", required, jsonObjectContent()))
				r := requestWithoutBody(tc.contentType)
				r.Body = io.NopCloser(failingReader{})
				r.ContentLength = -1

				_, err := openapi.BodyFromRequest(r, op)

				require.EqualError(t, err, tc.expected)
			})
		}
	}
}

func TestBodyFromRequest_RawBodyIsKeptOnError(t *testing.T) {
	op := openapitest.NewOperation(optionalBody(true, jsonObjectContent()))
	r := httptest.NewRequest(http.MethodPost, "https://foo.bar/foo", strings.NewReader("{"))
	r.Header.Set("Content-Type", "application/json")

	body, err := openapi.BodyFromRequest(r, op)

	require.Error(t, err)
	require.Equal(t, "{", body.Raw)
}

// A script sees no request.body for an empty optional body, exactly as for an operation
// without a request body.
func TestHandler_ScriptSeesNoBodyForEmptyOptionalBody(t *testing.T) {
	testcases := []struct {
		name string
		op   openapitest.OperationOptions
	}{
		{"optional request body", optionalBody(false, jsonObjectContent())},
		{"no request body", func(*openapi.Operation) {}},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			config := openapitest.NewConfig("3.0.0",
				openapitest.WithServer("http://localhost", ""),
				openapitest.WithPath("/foo",
					openapitest.WithOperation("post", tc.op, openapitest.WithResponse(200))))
			var received *common.HttpEventRequest
			e := enginetest.HttpEventHandlerFunc(func(request *common.HttpEventRequest, response *common.HttpEventResponse) []*common.Action {
				received = request
				return nil
			})
			store := events.NewStoreManager(&index{})
			store.SetStore(10, events.NewTraits().WithNamespace("http"))
			handler := openapi.NewHandler(config, e, store)

			r := httptest.NewRequest(http.MethodPost, "http://localhost/foo", nil)
			r.Header.Set("Content-Type", "application/json")
			rr := httptest.NewRecorder()
			require.Nil(t, handler.ServeHTTP(rr, r))

			require.Equal(t, 200, rr.Code, rr.Body.String())
			require.NotNil(t, received)
			require.Nil(t, received.Body)
		})
	}
}
