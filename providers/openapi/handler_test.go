package openapi_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"mokapi/providers/openapi"
	"mokapi/providers/openapi/openapitest"
	"mokapi/providers/openapi/schema"
	"mokapi/providers/openapi/schema/schematest"
	"mokapi/runtime/events"
	"mokapi/runtime/events/eventstest"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	log "github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/require"
)

func TestResolveEndpoint(t *testing.T) {
	testdata := []struct {
		name string
		test func(t *testing.T, h http.HandlerFunc, c *openapi.Config)
	}{
		{
			name: "wrong hostname",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				r := httptest.NewRequest("GET", "https://foo", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 404, rr.Code)
				require.Equal(t, "no matching endpoint found: GET https://foo\n", rr.Body.String())
			},
		},
		{
			name: "base path",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				c.Servers[0].Url = "http://localhost/root"
				op := openapitest.NewOperation(openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/root/foo", nil)
				r = r.WithContext(context.WithValue(r.Context(), "servicePath", "/root"))
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 200, rr.Code)
				require.Equal(t, "application/json", rr.Header().Get("Content-Type"))
			},
		},
		{
			name: "base path single slash",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				c.Servers[0].Url = "http://localhost/root"
				op := openapitest.NewOperation(openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")))
				openapitest.AppendPath("/", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/root", nil)
				r = r.WithContext(context.WithValue(r.Context(), "servicePath", "/root"))
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 200, rr.Code)
				require.Equal(t, "application/json", rr.Header().Get("Content-Type"))
			},
		},
		{
			name: "server url with slash suffix",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				c.Servers[0].Url = "http://localhost/root/"
				op := openapitest.NewOperation(openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/root/foo", nil)
				r = r.WithContext(context.WithValue(r.Context(), "servicePath", "/root/"))
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 200, rr.Code)
				require.Equal(t, "application/json", rr.Header().Get("Content-Type"))
			},
		},
		{
			name: "base path with parameters",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				c.Servers[0].Url = "http://localhost/root"
				op := openapitest.NewOperation(
					openapitest.WithOperationParam("bar", true),
					openapitest.WithResponse(http.StatusOK,
						openapitest.WithContent("application/json"),
					),
				)
				openapitest.AppendPath("/foo/{bar}", c, openapitest.UseOperation("get", op))

				r := httptest.NewRequest("get", "http://localhost/root/foo/bar", nil)
				r = r.WithContext(context.WithValue(r.Context(), "servicePath", "/root"))
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, http.StatusOK, rr.Code)
			},
		},
		{
			// there is no official specification for trailing slash. For ease of use, mokapi considers it equivalent
			name: "spec define suffix / but request does not",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				c.Servers[0].Url = "http://localhost"
				op := openapitest.NewOperation(openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")))
				openapitest.AppendPath("/foo/", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/foo", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 200, rr.Code)
				require.Equal(t, "application/json", rr.Header().Get("Content-Type"))
			},
		},
		{
			// there is no official specification for trailing slash. For ease of use, mokapi considers it equivalent
			name: "spec define suffix no / but request does",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				c.Servers[0].Url = "http://localhost"
				op := openapitest.NewOperation(openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/foo/", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 200, rr.Code)
				require.Equal(t, "application/json", rr.Header().Get("Content-Type"))
			},
		},
		{
			// there is no official specification for trailing slash. For ease of use, mokapi considers it equivalent
			name: "both uses trailing slash",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				c.Servers[0].Url = "http://localhost"
				op := openapitest.NewOperation(openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")))
				openapitest.AppendPath("/foo/", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/foo/", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 200, rr.Code)
				require.Equal(t, "application/json", rr.Header().Get("Content-Type"))
			},
		},
		//
		// GET
		//
		{
			name: "no endpoint",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				r := httptest.NewRequest("GET", "http://localhost/foo", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 404, rr.Code)
				require.Equal(t, "no matching endpoint found: GET http://localhost/foo\n", rr.Body.String())
			},
		},
		//
		{
			name: "HTTP method does not match",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				op := openapitest.NewOperation(openapitest.WithResponse(http.StatusNotFound, openapitest.WithContent("application/json")))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("POST", "http://localhost/foo", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, http.StatusMethodNotAllowed, rr.Code)
				require.Equal(t, "GET", rr.Header().Get("Allow"))
				require.Equal(t, "Method POST not defined for path /foo\n", rr.Body.String())
			},
		},
		{
			name: "no success response specified",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				op := openapitest.NewOperation(openapitest.WithResponse(http.StatusNotFound, openapitest.WithContent("application/json")))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("GET", "http://localhost/foo", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 500, rr.Code)
				require.Equal(t, "resolve success response failed for 'GET /foo': neither success response (HTTP 2xx) nor 'default' response found\n", rr.Body.String())
			},
		},
		{
			name: "no response specified",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				op := openapitest.NewOperation()
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("GET", "http://localhost/foo", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 500, rr.Code)
				require.Equal(t, "resolve success response failed for 'GET /foo': neither success response (HTTP 2xx) nor 'default' response found\n", rr.Body.String())
			},
		},
		{
			name: "no success response specified but default",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				// 0 = default
				op := openapitest.NewOperation(openapitest.WithResponse(0, openapitest.WithContent("application/json")))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("GET", "http://localhost/foo", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 200, rr.Code)
			},
		},
		{
			name: "with endpoint",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				op := openapitest.NewOperation(openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/foo", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 200, rr.Code)
				require.Equal(t, "application/json", rr.Header().Get("Content-Type"))
			},
		},
		{
			name: "with multiple success response 1/2",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				op := openapitest.NewOperation(openapitest.WithResponse(http.StatusNoContent, openapitest.WithContent("application/json")),
					openapitest.WithResponse(http.StatusAccepted, openapitest.WithContent("application/json")))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/foo", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 204, rr.Code)
			},
		},
		{
			name: "with multiple success response 2/2",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				op := openapitest.NewOperation(openapitest.WithResponse(http.StatusAccepted, openapitest.WithContent("application/json")),
					openapitest.WithResponse(http.StatusNoContent, openapitest.WithContent("application/json")))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/foo", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 202, rr.Code)
			},
		},
		{
			name: "empty response body",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				op := openapitest.NewOperation(openapitest.WithResponse(http.StatusNoContent))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/foo", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 204, rr.Code)
			},
		},
		//
		// POST
		//
		{
			name: "POST request",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				op := openapitest.NewOperation(openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("POST", op))
				r := httptest.NewRequest("POST", "http://localhost/foo", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 200, rr.Code)
			},
		},
		{
			name: "POST request invalid data",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				op := openapitest.NewOperation(openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")),
					openapitest.WithRequestBody("", true,
						openapitest.UseRequestContent("application/json",
							openapitest.NewContent(openapitest.WithSchema(schematest.New("string", schematest.WithMinLength(4)))))))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("POST", op))
				r := httptest.NewRequest("POST", "http://localhost/foo", strings.NewReader(`"foo"`))
				r.Header.Set("Content-Type", "application/json")
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 500, rr.Code)
				require.Equal(t, "read request body 'application/json' failed: 1 validation error:\n\t- /: string 'foo' is less than minimum of 4 (minLength)\n", rr.Body.String())
			},
		},
		//
		// PUT
		//
		{
			name: "PUT request",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				op := openapitest.NewOperation(openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("PUT", op))
				r := httptest.NewRequest("PUT", "http://localhost/foo", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 200, rr.Code)
			},
		},
		//
		// PATCH
		//
		{
			name: "PATCH request",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				op := openapitest.NewOperation(openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("PATCH", op))
				r := httptest.NewRequest("PATCH", "http://localhost/foo", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 200, rr.Code)
			},
		},
		//
		// DELETE
		//
		{
			name: "DELETE request",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				op := openapitest.NewOperation(openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("DELETE", op))
				r := httptest.NewRequest("DELETE", "http://localhost/foo", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 200, rr.Code)
			},
		},
		//
		// HEAD
		//
		{
			name: "HEAD request",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				op := openapitest.NewOperation(openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("HEAD", op))
				r := httptest.NewRequest("HEAD", "http://localhost/foo", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 200, rr.Code)
			},
		},
		//
		// OPTIONS
		//
		{
			name: "OPTIONS request",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				op := openapitest.NewOperation(openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("OPTIONS", op))
				r := httptest.NewRequest("OPTIONS", "http://localhost/foo", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 200, rr.Code)
			},
		},
		//
		// TRACE
		//
		{
			name: "TRACE request",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				op := openapitest.NewOperation(openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("TRACE", op))
				r := httptest.NewRequest("TRACE", "http://localhost/foo", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 200, rr.Code)
			},
		},
		//
		// QUERY
		//
		{
			name: "QUERY request",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				op := openapitest.NewOperation(openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("QUERY", op))
				r := httptest.NewRequest("QUERY", "http://localhost/foo", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 200, rr.Code)
			},
		},
		//
		// LINK
		//
		{
			name: "custom request method",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				op := openapitest.NewOperation(openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("LINK", op))
				r := httptest.NewRequest("LINK", "http://localhost/foo", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 200, rr.Code)
			},
		},
		//
		// Path parameter
		//
		{
			name: "path parameter is always required",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK),
					openapitest.WithOperationParam("id", false))
				openapitest.AppendPath("/foo/{id}", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/foo", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 404, rr.Code)
				require.Equal(t, "no matching endpoint found: GET http://localhost/foo\n", rr.Body.String())
			},
		},
		{
			name: "segment of path not match",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK),
					openapitest.WithOperationParam("id", false))
				openapitest.AppendPath("/foo/{id}/bar", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/foo", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 404, rr.Code)
				require.Equal(t, "no matching endpoint found: GET http://localhost/foo\n", rr.Body.String())
			},
		},
		{
			name: "with path parameter present",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")),
					openapitest.WithOperationParam("id", false))
				openapitest.AppendPath("/foo/{id}", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/foo/42", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 200, rr.Code)
			},
		},
		{
			name: "path parameter not present in endpoint path",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK),
					openapitest.WithOperationParam("id", false))
				openapitest.AppendPath("/foo/bar", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/foo/bar", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 500, rr.Code)
				require.Equal(t, "parse path parameter 'id' failed: path parameter id not found in route /foo/bar\n", rr.Body.String())
			},
		},
		//
		// Query parameter
		//
		{
			name: "with optional query parameter and not present",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")),
					openapitest.WithQueryParam("id", false))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/foo", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 200, rr.Code)
			},
		},
		{
			name: "with required query parameter and not present",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK),
					openapitest.WithQueryParam("id", true))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/foo", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 500, rr.Code)
				require.Equal(t, "parse query parameter 'id' failed: parameter is required\n", rr.Body.String())
			},
		},
		{
			name: "with required query parameter and present",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")),
					openapitest.WithQueryParam("id", true))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/foo?id=42", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 200, rr.Code)
			},
		},
		//
		// Cookie parameter
		//
		{
			name: "with optional query parameter and not present",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")),
					openapitest.WithCookieParam("id", false))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/foo", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 200, rr.Code)
			},
		},
		{
			name: "with required query parameter and not present",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK),
					openapitest.WithCookieParam("id", true))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/foo", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 500, rr.Code)
				require.Equal(t, "parse cookie parameter 'id' failed: parameter is required\n", rr.Body.String())
			},
		},
		{
			name: "with required query parameter and present",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")),
					openapitest.WithCookieParam("id", true))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/foo", nil)
				r.AddCookie(&http.Cookie{Name: "id", Value: "42"})
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 200, rr.Code)
			},
		},
		//
		// Header parameter
		//
		{
			name: "with optional query parameter and not present",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")),
					openapitest.WithHeaderParam("id", false))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/foo", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 200, rr.Code)
			},
		},
		{
			name: "with required query parameter and not present",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK),
					openapitest.WithHeaderParam("id", true))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/foo", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 500, rr.Code)
				require.Equal(t, "parse header parameter 'id' failed: parameter is required\n", rr.Body.String())
			},
		},
		{
			name: "with required query parameter and present",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")),
					openapitest.WithHeaderParam("id", true))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/foo", nil)
				r.Header.Set("id", "42")
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 200, rr.Code)
			},
		},
		//
		// content-type
		//
		{
			name: "with content-type",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")),
					openapitest.WithHeaderParam("id", true))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/foo", nil)
				r.Header.Set("id", "42")
				r.Header.Set("accept", "application/json")
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 200, rr.Code)
				require.Equal(t, "application/json", rr.Header().Get("content-type"))
			},
		},
		{
			name: "with content-type extensions",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json;odata=verbose")),
					openapitest.WithHeaderParam("id", true))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/foo", nil)
				r.Header.Set("id", "42")
				r.Header.Set("accept", "application/json;odata=verbose")
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 200, rr.Code)
				require.Equal(t, "application/json;odata=verbose", rr.Header().Get("content-type"))
			},
		},
		{
			name: "with content-type extensions",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")),
					openapitest.WithHeaderParam("id", true))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/foo", nil)
				r.Header.Set("id", "42")
				r.Header.Set("accept", "application/json;odata=verbose")
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 200, rr.Code)
				require.Equal(t, "application/json", rr.Header().Get("content-type"))
			},
		},
		{
			name: "with content-type extensions exactly",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json;odata=verbose")),
					openapitest.WithHeaderParam("id", true))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/foo", nil)
				r.Header.Set("id", "42")
				r.Header.Set("accept", "application/json;odata=verbose")
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 200, rr.Code)
				require.Equal(t, "application/json;odata=verbose", rr.Header().Get("content-type"))
			},
		},
		{
			name: "with content-type multiple accepted",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")),
					openapitest.WithHeaderParam("id", true))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/foo", nil)
				r.Header.Set("id", "42")
				r.Header.Set("accept", "text/plain,application/json")
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 200, rr.Code)
				require.Equal(t, "application/json", rr.Header().Get("content-type"))
			},
		},
		{
			name: "with content-type not supported",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK, openapitest.WithContent("text/plain")),
					openapitest.WithHeaderParam("id", true))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/foo", nil)
				r.Header.Set("id", "42")
				r.Header.Set("accept", "application/json")
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 500, rr.Code)
				require.Equal(t, "none of requests content type(s) are supported: \"application/json\"\n", rr.Body.String())
			},
		},
		{
			// endpoint /pet/{petId} and /pet/findByStatus overlaps in segments but is different by type
			// /pet/1
			// /pet/findByStatus
			name: "endpoints overlap",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				byId := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK),
					openapitest.WithOperationParam("petId", true, openapitest.WithParamSchema(schematest.New("integer"))))
				find := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK),
					openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")))
				openapitest.AppendPath("/pet/{petId}", c, openapitest.UseOperation("get", byId))
				openapitest.AppendPath("/pet/findByStatus", c, openapitest.UseOperation("get", find))
				r := httptest.NewRequest("get", "http://localhost/pet/findByStatus", nil)
				r.Header.Set("accept", "application/json")
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 200, rr.Code)
			},
		},
		{
			// Literal/static paths have higher priority than parameterized paths.
			// /pet/{name}
			// /pet/findByStatus
			name: "endpoints overlap",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				byName := openapitest.NewOperation(
					openapitest.WithOperationParam("name", true, openapitest.WithParamSchema(schematest.New("string"))),
					openapitest.WithResponse(http.StatusOK,
						openapitest.WithContent("application/json",
							openapitest.WithSchema(schematest.New("string", schematest.WithConst("Name"))),
						),
					),
				)
				find := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")),
					openapitest.WithResponse(http.StatusOK,
						openapitest.WithContent("application/json",
							openapitest.WithSchema(schematest.New("string", schematest.WithConst("findByStatus"))),
						),
					),
				)
				openapitest.AppendPath("/pet/{name}", c, openapitest.UseOperation("get", byName))
				openapitest.AppendPath("/pet/findByStatus", c, openapitest.UseOperation("get", find))
				r := httptest.NewRequest("get", "http://localhost/pet/findByStatus", nil)
				r.Header.Set("accept", "application/json")
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 200, rr.Code)
				b, err := io.ReadAll(rr.Body)
				require.NoError(t, err)
				require.Equal(t, `"findByStatus"`, string(b))
			},
		},
		{
			name: "parse error",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				c.Servers[0].Url = "http://localhost/root"
				op := openapitest.NewOperation(
					openapitest.WithResponse(
						http.StatusOK,
						openapitest.WithContent(
							"application/json",
							openapitest.WithSchemaRef("#/invalid"),
						),
					),
				)
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("get", op))
				err := c.Parse(dynamictest.NewConfig(c), &dynamictest.Reader{})
				require.NoError(t, err)

				r := httptest.NewRequest("get", "http://localhost/root/foo", nil)
				r = r.WithContext(context.WithValue(r.Context(), "servicePath", "/root"))
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, 500, rr.Code)
				require.Equal(t, "operation could not be executed due to parsing errors: parse response '200' failed: parse content 'application/json' failed: parse schema failed: resolve reference '#/invalid' failed: path element 'invalid' not found\n", rr.Body.String())
			},
		},
	}

	for _, data := range testdata {
		t.Run(data.name, func(t *testing.T) {
			log.SetOutput(io.Discard)

			e := &events.StoreManager{}
			e.SetStore(10, events.NewTraits().WithNamespace("http"))

			config := &openapi.Config{
				Info:       openapi.Info{Name: "Testing"},
				Servers:    []*openapi.Server{{Url: "http://localhost"}},
				Components: openapi.Components{},
			}

			data.test(t, func(rw http.ResponseWriter, r *http.Request) {
				f := enginetest.HttpEventHandlerFunc(func(request *common.HttpEventRequest, response *common.HttpEventResponse) []*common.Action {
					return nil
				})
				h := openapi.NewHandler(config, f, e)
				err := h.ServeHTTP(rw, r)
				if err != nil {
					maps.Copy(rw.Header(), err.Header)
					http.Error(rw, err.Message, err.StatusCode)
				}
			}, config)
		})

	}
}

func TestHandler_Event(t *testing.T) {
	testcases := []struct {
		name  string
		test  func(t *testing.T, f http.HandlerFunc, c *openapi.Config, sm *events.StoreManager)
		event func(request *common.HttpEventRequest, response *common.HttpEventResponse) []*common.Action
	}{
		{
			name: "no response found",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config, sm *events.StoreManager) {
				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/foo", nil)
				r.Header.Set("accept", "application/json")
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, http.StatusInternalServerError, rr.Code)
				require.Equal(t, "no configuration was found for HTTP status code 415, https://swagger.io/docs/specification/describing-responses\n", rr.Body.String())
			},
			event: func(request *common.HttpEventRequest, response *common.HttpEventResponse) []*common.Action {
				response.StatusCode = http.StatusUnsupportedMediaType
				return nil
			},
		},
		{
			name: "event sets unknown status code",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config, sm *events.StoreManager) {
				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/foo", nil)
				r.Header.Set("accept", "application/json")
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, http.StatusInternalServerError, rr.Code)
				require.Equal(t, "no configuration was found for HTTP status code 415, https://swagger.io/docs/specification/describing-responses\n", rr.Body.String())
			},
			event: func(request *common.HttpEventRequest, response *common.HttpEventResponse) []*common.Action {
				response.StatusCode = http.StatusUnsupportedMediaType
				return nil
			},
		},
		{
			name: "event changes content type",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config, sm *events.StoreManager) {
				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK,
						openapitest.WithContent("application/json"),
						openapitest.WithContent("text/plain")))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/foo", nil)
				r.Header.Set("accept", "application/json")
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, http.StatusOK, rr.Code)
				require.Equal(t, "text/plain", rr.Header().Get("Content-Type"))
			},
			event: func(request *common.HttpEventRequest, response *common.HttpEventResponse) []*common.Action {
				response.Headers["Content-Type"] = "text/plain"
				response.Body = "Hello"
				return nil
			},
		},
		{
			name: "post request using body in event function",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config, sm *events.StoreManager) {
				op := openapitest.NewOperation(
					openapitest.WithRequestBody("", true, openapitest.UseRequestContent("application/json",
						openapitest.NewContent())),
					openapitest.WithResponse(http.StatusOK,
						openapitest.WithContent("application/json"),
					))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation(http.MethodPost, op))
				r := httptest.NewRequest("post", "http://localhost/foo", strings.NewReader(`{ "foo": "bar" }`))
				r.Header.Set("Content-Type", "application/json")
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, http.StatusOK, rr.Code)
				require.Equal(t, `{"foo":"bar"}`, rr.Body.String())
			},
			event: func(request *common.HttpEventRequest, response *common.HttpEventResponse) []*common.Action {
				response.Data = request.Body
				return nil
			},
		},
		{
			name: "post request without defining requestBody, body should not be available in event",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config, sm *events.StoreManager) {
				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK,
						openapitest.WithContent("application/json"),
					))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation(http.MethodPost, op))
				r := httptest.NewRequest("post", "http://localhost/foo", strings.NewReader(`{ "foo": "bar" }`))
				r.Header.Set("Content-Type", "application/json")
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, http.StatusOK, rr.Code)
				require.Equal(t, "", rr.Body.String())
			},
			event: func(request *common.HttpEventRequest, response *common.HttpEventResponse) []*common.Action {
				response.Data = request.Body
				return nil
			},
		},
		{
			name: "path parameter",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config, sm *events.StoreManager) {
				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK,
						openapitest.WithContent("application/json"),
					))
				openapitest.AppendPath("/foo/{id}", c,
					openapitest.UseOperation(http.MethodPost, op),
					openapitest.WithPathParam("id", openapitest.WithParamSchema(schematest.New("string"))),
				)
				r := httptest.NewRequest("post", "http://localhost/foo/123", strings.NewReader(`{ "foo": "bar" }`))
				r.Header.Set("Content-Type", "application/json")
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, http.StatusOK, rr.Code)
				require.Equal(t, `"123"`, rr.Body.String())
			},
			event: func(request *common.HttpEventRequest, response *common.HttpEventResponse) []*common.Action {
				response.Data = request.Path["id"]
				return nil
			},
		},
		{
			name: "path parameter with trailing slash in route",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config, sm *events.StoreManager) {
				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK,
						openapitest.WithContent("application/json"),
					))
				openapitest.AppendPath("/foo/{id}/", c,
					openapitest.UseOperation(http.MethodPost, op),
					openapitest.WithPathParam("id", openapitest.WithParamSchema(schematest.New("string"))),
				)
				r := httptest.NewRequest("post", "http://localhost/foo/123", strings.NewReader(`{ "foo": "bar" }`))
				r.Header.Set("Content-Type", "application/json")
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, http.StatusOK, rr.Code)
				require.Equal(t, `"123"`, rr.Body.String())
			},
			event: func(request *common.HttpEventRequest, response *common.HttpEventResponse) []*common.Action {
				response.Data = request.Path["id"]
				return nil
			},
		},
		{
			name: "set response header",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config, sm *events.StoreManager) {
				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK,
						openapitest.WithContent("application/json"),
					))
				openapitest.AppendPath("/foo/{id}/", c,
					openapitest.UseOperation(http.MethodPost, op),
					openapitest.WithPathParam("id", openapitest.WithParamSchema(schematest.New("string"))),
				)
				r := httptest.NewRequest("post", "http://localhost/foo/123", strings.NewReader(`{ "foo": "bar" }`))
				r.Header.Set("Content-Type", "application/json")
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, "12345", rr.Header().Get("foo"))
				require.Equal(t, http.Header{"Content-Type": []string{"application/json"}, "Foo": []string{"12345"}}, rr.Header())
			},
			event: func(request *common.HttpEventRequest, response *common.HttpEventResponse) []*common.Action {
				response.Headers["foo"] = "12345"
				return nil
			},
		},
		{
			name: "set response header with cases",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config, sm *events.StoreManager) {
				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK,
						openapitest.WithContent("application/json"),
					))
				openapitest.AppendPath("/foo/{id}/", c,
					openapitest.UseOperation(http.MethodPost, op),
					openapitest.WithPathParam("id", openapitest.WithParamSchema(schematest.New("string"))),
				)
				r := httptest.NewRequest("post", "http://localhost/foo/123", strings.NewReader(`{ "foo": "bar" }`))
				r.Header.Set("Content-Type", "application/json")
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, "12345", rr.Header().Get("FooBarYuh"))
				// Go canonicalizes header names automatically.
				require.Equal(t, http.Header{"Content-Type": []string{"application/json"}, "Foobaryuh": []string{"12345"}}, rr.Header())

				e := sm.GetEvents(events.NewTraits())
				require.Len(t, e, 1)
				log := e[0].Data.(*openapi.HttpLog)
				require.Equal(t, map[string]string{"Content-Type": "application/json", "Foobaryuh": "12345"}, log.Response.Headers)
			},
			event: func(request *common.HttpEventRequest, response *common.HttpEventResponse) []*common.Action {
				response.Headers["FooBarYuh"] = "12345"
				return nil
			},
		},
		{
			name: "test request parameter",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config, sm *events.StoreManager) {
				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK,
						openapitest.WithContent("application/json"),
					),
					openapitest.WithOperationParam("id", true,
						openapitest.WithParamSchema(schematest.New("integer"))),
					openapitest.WithOperationId("foo-operation"),
				)
				openapitest.AppendPath("/foo/{id}", c,
					openapitest.UseOperation(http.MethodGet, op),
				)
				r := httptest.NewRequest(http.MethodGet, "http://localhost/foo/123", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				var er *common.HttpEventRequest
				b := rr.Body.Bytes()
				err := json.Unmarshal(b, &er)
				require.NoError(t, err)

				require.Equal(t, http.MethodGet, er.Method)
				require.Equal(t, common.Url{Scheme: "http", Host: "localhost", Port: 80, Path: "/foo/123", Query: ""}, er.Url)
				require.Nil(t, er.Body)
				require.Equal(t, map[string]any{"id": float64(123)}, er.Path)
				require.Equal(t, map[string]any{}, er.Query)
				require.Equal(t, map[string]any{"Accept": "application/json"}, er.Header)
				require.Equal(t, map[string]any{}, er.Cookie)
				require.Nil(t, er.QueryString)
				require.Equal(t, "Testing", er.Api)
				require.Equal(t, "/foo/{id}", er.Key)
				require.Equal(t, "foo-operation", er.OperationId)
			},
			event: func(request *common.HttpEventRequest, response *common.HttpEventResponse) []*common.Action {
				response.Data = request
				return nil
			},
		},
		{
			name: "request url scheme is https for TLS request",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config, sm *events.StoreManager) {
				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")),
				)
				openapitest.AppendPath("/foo", c, openapitest.UseOperation(http.MethodGet, op))
				r := httptest.NewRequest(http.MethodGet, "https://localhost/foo", nil)
				r.TLS = &tls.ConnectionState{}
				rr := httptest.NewRecorder()
				h(rr, r)
				var er *common.HttpEventRequest
				err := json.Unmarshal(rr.Body.Bytes(), &er)
				require.NoError(t, err)

				require.Equal(t, common.Url{Scheme: "https", Host: "localhost", Port: 443, Path: "/foo"}, er.Url)
			},
			event: func(request *common.HttpEventRequest, response *common.HttpEventResponse) []*common.Action {
				response.Data = request
				return nil
			},
		},
		{
			name: "set response Content-Type",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config, sm *events.StoreManager) {
				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK,
						openapitest.WithContent("application/json"),
						openapitest.WithContent("text/plain"),
					),
				)
				openapitest.AppendPath("/foo", c,
					openapitest.UseOperation(http.MethodGet, op),
				)
				r := httptest.NewRequest(http.MethodGet, "http://localhost/foo", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, http.StatusOK, rr.Code, rr.Body.String())
			},
			event: func(request *common.HttpEventRequest, response *common.HttpEventResponse) []*common.Action {
				response.Headers["Content-Type"] = "text/plain"
				response.Body = "hello world"
				return nil
			},
		},
		{
			name: "set response Content-Type not specified",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config, sm *events.StoreManager) {
				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK,
						openapitest.WithContent("application/json"),
					),
				)
				openapitest.AppendPath("/foo", c,
					openapitest.UseOperation(http.MethodGet, op),
				)
				r := httptest.NewRequest(http.MethodGet, "http://localhost/foo", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, http.StatusInternalServerError, rr.Code)
				require.Equal(t, "response has no definition for content type: text/plain\n", rr.Body.String())
			},
			event: func(request *common.HttpEventRequest, response *common.HttpEventResponse) []*common.Action {
				response.Headers["Content-Type"] = "text/plain"
				return nil
			},
		},
		{
			name: "set response Content-Type but wrong type",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config, sm *events.StoreManager) {
				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK,
						openapitest.WithContent("application/json"),
					),
				)
				openapitest.AppendPath("/foo", c,
					openapitest.UseOperation(http.MethodGet, op),
				)
				r := httptest.NewRequest(http.MethodGet, "http://localhost/foo", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, http.StatusInternalServerError, rr.Code)
				require.Equal(t, "invalid header 'Content-Type': expected a string or array of strings, but received Integer\n", rr.Body.String())
			},
			event: func(request *common.HttpEventRequest, response *common.HttpEventResponse) []*common.Action {
				response.Headers["Content-Type"] = 123
				return nil
			},
		},
		{
			name: "set response header array value",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config, sm *events.StoreManager) {
				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK,
						openapitest.WithContent("application/json"),
						openapitest.WithResponseHeader("foo", "", schematest.New("array")),
					),
				)
				openapitest.AppendPath("/foo", c,
					openapitest.UseOperation(http.MethodGet, op),
				)
				r := httptest.NewRequest(http.MethodGet, "http://localhost/foo", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, http.StatusOK, rr.Code)
				require.Equal(t, []string{"1", "2"}, rr.Header()["Foo"])
			},
			event: func(request *common.HttpEventRequest, response *common.HttpEventResponse) []*common.Action {
				response.Headers["foo"] = []any{"1", "2"}
				return nil
			},
		},
		{
			name: "set response header invalid",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config, sm *events.StoreManager) {
				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK,
						openapitest.WithContent("application/json"),
						openapitest.WithResponseHeader("foo", "", schematest.New("array", schematest.WithItems("integer"))),
					),
				)
				openapitest.AppendPath("/foo", c,
					openapitest.UseOperation(http.MethodGet, op),
				)
				r := httptest.NewRequest(http.MethodGet, "http://localhost/foo", nil)
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, http.StatusInternalServerError, rr.Code)
				require.Equal(t, "invalid header 'foo': 1 validation error:\n\t- /: expected array but got: bar (type)\n", rr.Body.String())
			},
			event: func(request *common.HttpEventRequest, response *common.HttpEventResponse) []*common.Action {
				response.Headers["foo"] = "bar"
				return nil
			},
		},
		{
			name: "header is not specified",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config, sm *events.StoreManager) {
				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK,
						openapitest.WithContent("application/json"),
					),
				)
				openapitest.AppendPath("/foo", c,
					openapitest.UseOperation(http.MethodGet, op),
				)
				r := httptest.NewRequest(http.MethodGet, "http://localhost/foo", nil)
				r.Header.Set("foo", "bar")
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, http.StatusOK, rr.Code)
				require.Equal(t, `{"Accept":"application/json"}`, rr.Body.String())
			},
			event: func(request *common.HttpEventRequest, response *common.HttpEventResponse) []*common.Action {
				response.Data = request.Header
				return nil
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			test.NewNullLogger()

			config := &openapi.Config{
				Info:       openapi.Info{Name: "Testing"},
				Servers:    []*openapi.Server{{Url: "http://localhost"}},
				Components: openapi.Components{},
			}
			sm := events.NewStoreManager(&index{})
			sm.SetStore(1, events.NewTraits().WithNamespace("http"))
			eh := enginetest.HttpEventHandlerFunc(tc.event)

			tc.test(t, func(rw http.ResponseWriter, r *http.Request) {
				h := openapi.NewHandler(config, eh, sm)
				ctx, err := openapi.NewLogEventContext(r, false, events.NewTraits())
				require.NoError(t, err)
				r = r.WithContext(ctx)
				httpErr := h.ServeHTTP(rw, r)
				if httpErr != nil {
					maps.Copy(rw.Header(), httpErr.Header)
					http.Error(rw, httpErr.Message, httpErr.StatusCode)
				}
			}, config, sm)
		})

	}
}

func TestHandler_Log(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T, h http.HandlerFunc, c *openapi.Config, eh events.Handler)
	}{
		{
			name: "simple",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config, eh events.Handler) {
				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")))
				openapitest.AppendPath("/foo", c, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("GET", "http://localhost/foo", nil)
				r.Header.Set("accept", "application/json")
				rr := httptest.NewRecorder()
				h(rr, r)

				logs := eh.GetEvents(events.NewTraits().WithNamespace("http"))
				require.Len(t, logs, 1)
				log := logs[0]
				require.NotEmpty(t, log.Id)
				httpLog := log.Data.(*openapi.HttpLog)
				require.Equal(t, "GET", httpLog.Request.Method)
				require.Equal(t, "http://localhost/foo", httpLog.Request.Url)
				require.Equal(t, "application/json", httpLog.Response.Headers["Content-Type"])
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			test.NewNullLogger()

			m := &events.StoreManager{}
			m.SetStore(10, events.NewTraits().WithNamespace("http"))

			config := &openapi.Config{
				Info:       openapi.Info{Name: "Testing"},
				Servers:    []*openapi.Server{{Url: "http://localhost"}},
				Components: openapi.Components{},
			}

			tc.test(t, func(rw http.ResponseWriter, r *http.Request) {
				f := enginetest.HttpEventHandlerFunc(func(_ *common.HttpEventRequest, response *common.HttpEventResponse) []*common.Action {
					return nil
				})
				h := openapi.NewHandler(config, f, m)
				err := h.ServeHTTP(rw, r)
				if err != nil {
					maps.Copy(rw.Header(), err.Header)
					http.Error(rw, err.Message, err.StatusCode)
				}
			}, config, m)
		})

	}
}

func TestHandler_Event_TypeScript(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T)
	}{
		{
			name: "async event handler",
			test: func(t *testing.T) {
				e := enginetest.NewEngine()
				err := e.AddScript(newScript(fmt.Sprintf("%s.ts", t.Name()), `
					import {on, sleep} from 'mokapi'
					export default function() {
						on('http', async (request, response) => {
							response.data = await getData()
						});
					}
					let getData = async () => {
						return new Promise(async (resolve, reject) => {
						  setTimeout(() => {
							resolve('foo');
						  }, 800);
						});
					}
				`))
				require.NoError(t, err)

				config := &openapi.Config{
					Info:       openapi.Info{Name: "Testing"},
					Servers:    []*openapi.Server{{Url: "http://localhost"}},
					Components: openapi.Components{},
				}

				h := func(rw http.ResponseWriter, r *http.Request) {
					sm := &events.StoreManager{}
					sm.SetStore(10, events.NewTraits().WithNamespace("http"))
					h := openapi.NewHandler(config, e, sm)
					err = h.ServeHTTP(rw, r)
					require.Nil(t, err)
				}

				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")))
				openapitest.AppendPath("/foo", config, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/foo", nil)
				r.Header.Set("accept", "application/json")
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, http.StatusOK, rr.Code)
				require.Equal(t, `"foo"`, rr.Body.String())
			},
		},
		{
			name: "send request body as response",
			test: func(t *testing.T) {
				e := enginetest.NewEngine()
				err := e.AddScript(newScript(fmt.Sprintf("%s.ts", t.Name()), `
					import {on, sleep} from 'mokapi'
					export default function() {
						on('http', async (request, response) => {
							response.data = {
								foo: request.body.foo,
                                bar: request.body.bar,
							}
						});
					}
				`))
				require.NoError(t, err)

				config := &openapi.Config{
					Info:       openapi.Info{Name: "Testing"},
					Servers:    []*openapi.Server{{Url: "http://localhost"}},
					Components: openapi.Components{},
				}

				h := func(rw http.ResponseWriter, r *http.Request) {
					sm := &events.StoreManager{}
					sm.SetStore(10, events.NewTraits().WithNamespace("http"))
					h := openapi.NewHandler(config, e, sm)
					err = h.ServeHTTP(rw, r)
					require.Nil(t, err)
				}

				op := openapitest.NewOperation(
					openapitest.WithRequestBody("", true, openapitest.UseRequestContent("application/json", openapitest.NewContent(openapitest.WithSchema(schematest.New("object"))))),
					openapitest.WithResponse(http.StatusOK,
						openapitest.WithContent("application/json",
							openapitest.WithSchema(schematest.New("object",
								schematest.WithProperty("foo", schematest.New("integer")),
								schematest.WithProperty("bar", schematest.New("integer")),
							)),
						),
					))
				openapitest.AppendPath("/foo", config, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/foo", bytes.NewReader([]byte(`{"foo":123,"bar":789}`)))
				r.Header.Set("accept", "application/json")
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, http.StatusOK, rr.Code)
				require.Equal(t, `{"foo":123,"bar":789}`, rr.Body.String())
			},
		},
		{
			name: "rebuild different status code",
			test: func(t *testing.T) {
				e := enginetest.NewEngine()
				err := e.AddScript(newScript(fmt.Sprintf("%s.ts", t.Name()), `
					import {on, sleep} from 'mokapi'
					export default function() {
						on('http', async (request, response) => {
							response.rebuild(404);
						});
					}
				`))
				require.NoError(t, err)

				config := &openapi.Config{
					Info:    openapi.Info{Name: "Testing"},
					Servers: []*openapi.Server{{Url: "http://localhost"}},
				}

				h := func(rw http.ResponseWriter, r *http.Request) {
					sm := &events.StoreManager{}
					sm.SetStore(10, events.NewTraits().WithNamespace("http"))
					h := openapi.NewHandler(config, e, sm)
					err = h.ServeHTTP(rw, r)
					require.Nil(t, err)
				}

				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json",
						openapitest.WithSchema(
							schematest.New(
								"object",
								schematest.WithProperty("foo", schematest.New("string")),
								schematest.WithRequired("foo"),
							),
						),
					)),
					openapitest.WithResponse(http.StatusNotFound, openapitest.WithContent("application/json",
						openapitest.WithSchema(
							schematest.New(
								"object",
								schematest.WithProperty("message", schematest.New("string")),
								schematest.WithRequired("message"),
							),
						),
					)),
				)
				openapitest.AppendPath("/foo", config, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/foo", nil)
				r.Header.Set("accept", "application/json")
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, http.StatusNotFound, rr.Code)
				require.Contains(t, rr.Body.String(), `{"message":`)
			},
		},
		{
			name: "rebuild status code not in specification",
			test: func(t *testing.T) {
				e := enginetest.NewEngine()
				err := e.AddScript(newScript(fmt.Sprintf("%s.ts", t.Name()), `
					import {on, sleep} from 'mokapi'
					export default function() {
						on('http', async (request, response) => {
							response.rebuild(404);
						});
					}
				`))
				require.NoError(t, err)

				config := &openapi.Config{
					Info:    openapi.Info{Name: "Testing"},
					Servers: []*openapi.Server{{Url: "http://localhost"}},
				}

				sm := &events.StoreManager{}
				sm.SetStore(10, events.NewTraits().WithNamespace("http"))
				h := func(rw http.ResponseWriter, r *http.Request) {
					h := openapi.NewHandler(config, e, sm)
					err = h.ServeHTTP(rw, r)
					require.Nil(t, err)
				}

				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json",
						openapitest.WithSchema(
							schematest.New(
								"object",
								schematest.WithProperty("foo", schematest.New("string")),
								schematest.WithRequired("foo"),
							),
						),
					)),
				)
				openapitest.AppendPath("/foo", config, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/foo", nil)
				r.Header.Set("accept", "application/json")
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, http.StatusOK, rr.Code)
				require.Contains(t, rr.Body.String(), `{"foo":`)

				result := sm.GetEvents(events.NewTraits().WithNamespace("http"))
				hl := result[0].Data.(*openapi.HttpLog)
				require.Equal(t, "no configuration was found for HTTP status code 404, https://swagger.io/docs/specification/describing-responses", hl.Actions[0].Error.Message)
			},
		},
		{
			name: "rebuild different content-type",
			test: func(t *testing.T) {
				e := enginetest.NewEngine()
				err := e.AddScript(newScript(fmt.Sprintf("%s.ts", t.Name()), `
					import {on, sleep} from 'mokapi'
					export default function() {
						on('http', async (request, response) => {
							response.rebuild(200, 'application/xml');
						});
					}
				`))
				require.NoError(t, err)

				config := &openapi.Config{
					Info:    openapi.Info{Name: "Testing"},
					Servers: []*openapi.Server{{Url: "http://localhost"}},
				}

				h := func(rw http.ResponseWriter, r *http.Request) {
					sm := &events.StoreManager{}
					sm.SetStore(10, events.NewTraits().WithNamespace("http"))
					h := openapi.NewHandler(config, e, sm)
					err = h.ServeHTTP(rw, r)
					require.Nil(t, err)
				}

				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK,
						openapitest.WithContent("application/json",
							openapitest.WithSchema(
								schematest.New(
									"object",
									schematest.WithProperty("foo", schematest.New("string")),
									schematest.WithRequired("foo"),
								),
							),
						),
						openapitest.WithContent("application/xml",
							openapitest.WithSchema(
								schematest.New(
									"object",
									schematest.WithProperty("foo", schematest.New("string")),
									schematest.WithRequired("foo"),
								),
							),
						),
					),
				)
				openapitest.AppendPath("/foo", config, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/foo", nil)
				r.Header.Set("accept", "application/json")
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, http.StatusOK, rr.Code)
				require.Contains(t, rr.Body.String(), `<data><foo>`)
			},
		},
		{
			name: "rebuild content type not in specification",
			test: func(t *testing.T) {
				e := enginetest.NewEngine()
				err := e.AddScript(newScript(fmt.Sprintf("%s.ts", t.Name()), `
					import {on, sleep} from 'mokapi'
					export default function() {
						on('http', async (request, response) => {
							response.rebuild(404, 'text/plain');
						});
					}
				`))
				require.NoError(t, err)

				config := &openapi.Config{
					Info:    openapi.Info{Name: "Testing"},
					Servers: []*openapi.Server{{Url: "http://localhost"}},
				}

				sm := &events.StoreManager{}
				sm.SetStore(10, events.NewTraits().WithNamespace("http"))
				h := func(rw http.ResponseWriter, r *http.Request) {
					h := openapi.NewHandler(config, e, sm)
					err = h.ServeHTTP(rw, r)
					require.Nil(t, err)
				}

				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json",
						openapitest.WithSchema(
							schematest.New(
								"object",
								schematest.WithProperty("foo", schematest.New("string")),
								schematest.WithRequired("foo"),
							),
						),
					)),
					openapitest.WithResponse(http.StatusNotFound, openapitest.WithContent("application/json",
						openapitest.WithSchema(
							schematest.New(
								"object",
								schematest.WithProperty("message", schematest.New("string")),
								schematest.WithRequired("message"),
							),
						),
					)),
				)
				openapitest.AppendPath("/foo", config, openapitest.UseOperation("get", op))
				r := httptest.NewRequest("get", "http://localhost/foo", nil)
				r.Header.Set("accept", "application/json")
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, http.StatusOK, rr.Code)
				require.Contains(t, rr.Body.String(), `{"foo":`)

				result := sm.GetEvents(events.NewTraits().WithNamespace("http"))
				hl := result[0].Data.(*openapi.HttpLog)
				require.Equal(t, "content type 'text/plain' is not specified for HTTP status code 404", hl.Actions[0].Error.Message)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			tc.test(t)
		})
	}
}

func TestHandler_Parameter(t *testing.T) {
	testcases := []struct {
		name  string
		test  func(t *testing.T, f http.HandlerFunc, c *openapi.Config)
		event func(request *common.HttpEventRequest, response *common.HttpEventResponse) []*common.Action
	}{
		{
			name: "path parameter missing",
			test: func(t *testing.T, h http.HandlerFunc, c *openapi.Config) {
				log.SetLevel(log.WarnLevel)
				hook := test.NewGlobal()

				op := openapitest.NewOperation(
					openapitest.WithResponse(http.StatusOK,
						openapitest.WithContent("application/json"),
					))
				openapitest.AppendPath("/foo/{id}", c,
					openapitest.UseOperation(http.MethodPost, op),
				)
				r := httptest.NewRequest("post", "http://localhost/foo/123", strings.NewReader(`{ "foo": "bar" }`))
				r.Header.Set("Content-Type", "application/json")
				rr := httptest.NewRecorder()
				h(rr, r)
				require.Equal(t, http.StatusOK, rr.Code)

				require.Len(t, hook.Entries, 2)
				require.Equal(t, "missing parameter definition for route /foo/{id}: invalid path parameter 'id'", hook.Entries[0].Message)
				require.False(t, events.IsLogOnly(&hook.Entries[0]), "a warning is a log entry of its own")
			},
			event: func(request *common.HttpEventRequest, response *common.HttpEventResponse) []*common.Action {
				require.NotContains(t, request.Path, "id")
				require.Len(t, request.Path, 0)
				return nil
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			log.SetOutput(io.Discard)

			config := &openapi.Config{
				Info:       openapi.Info{Name: "Testing"},
				Servers:    []*openapi.Server{{Url: "http://localhost"}},
				Components: openapi.Components{},
			}

			tc.test(t, func(rw http.ResponseWriter, r *http.Request) {
				f := enginetest.HttpEventHandlerFunc(tc.event)
				h := openapi.NewHandler(config, f, events.NewStoreManager(&index{}))
				_ = h.ServeHTTP(rw, r)
			}, config)
		})
	}
}

type testEngine struct {
	emit func(event string, args ...any) []*common.Action
}

func (e *testEngine) Emit(event string, args ...any) []*common.Action {
	if e.emit != nil {
		return e.emit(event, args...)
	}
	return nil
}

func newScript(path, src string) dynamic.ConfigEvent {
	return dynamic.ConfigEvent{Config: dynamictest.NewConfig(src, dynamictest.WithInfo(dynamic.ConfigInfo{Url: mustParse(path)}), dynamictest.WithRaw([]byte(src)))}
}

func mustParse(s string) *url.URL {
	u, err := url.Parse(s)
	if err != nil {
		panic(err)
	}
	return u
}

// idRecordingEmitter records the id of the event the handlers run for.
type idRecordingEmitter struct{ ids []string }

func (e *idRecordingEmitter) EmitHttp(id string, _ *common.HttpEventRequest, _ *common.HttpEventResponse, _ ...common.HandlerObserver) []*common.Action {
	e.ids = append(e.ids, id)
	return nil
}

func TestHandler_Event_IsReservedWhenTheRequestStarts(t *testing.T) {
	m := &events.StoreManager{}
	m.SetStore(10, events.NewTraits().WithNamespace("http"))
	config := &openapi.Config{
		Info:    openapi.Info{Name: "Testing"},
		Servers: []*openapi.Server{{Url: "http://localhost"}},
	}
	openapitest.AppendPath("/foo", config, openapitest.UseOperation("get", openapitest.NewOperation(
		openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")))))
	emitter := &idRecordingEmitter{}
	h := openapi.NewHandler(config, emitter, m)

	start := time.Now().Add(-time.Hour)
	r := httptest.NewRequest("GET", "http://localhost/foo", nil)
	r.Header.Set("accept", "application/json")
	r = r.WithContext(context.WithValue(r.Context(), "time", start))
	require.Nil(t, h.ServeHTTP(httptest.NewRecorder(), r))

	logs := m.GetEvents(events.NewTraits().WithNamespace("http"))
	require.Len(t, logs, 1)
	require.Equal(t, []string{logs[0].Id}, emitter.ids, "handlers get the id the log is stored with")
	require.Equal(t, start, logs[0].Time, "the event starts with the request")
	require.Empty(t, logs[0].CausedBy)
}

// withPathItemParam defines a parameter on the path item, shared by all its operations.
func withPathItemParam(in openapi.Location, name string, required bool, s *schema.Schema) openapitest.PathOptions {
	return func(p *openapi.Path) {
		p.Parameters = append(p.Parameters, &openapi.ParameterRef{Value: &openapi.Parameter{
			Name: name, Type: in, Required: &required, Schema: s,
		}})
	}
}

// A parameter of an operation overrides the parameter of the path item with the same name and
// location: the definition of the path item is not checked and not passed to the script.
func TestHandler_ParameterOverride(t *testing.T) {
	integer := schematest.New("integer")
	str := schematest.New("string")
	request := func(target string, headers ...string) func() *http.Request {
		return func() *http.Request {
			r := httptest.NewRequest(http.MethodGet, "http://localhost"+target, nil)
			for i := 0; i < len(headers); i += 2 {
				r.Header.Add(headers[i], headers[i+1])
			}
			return r
		}
	}

	testcases := []struct {
		name     string
		pathItem openapitest.PathOptions
		op       openapitest.OperationOptions
		request  func() *http.Request
		status   int
		test     func(t *testing.T, r *common.HttpEventRequest)
	}{
		{
			name:     "query: operation relaxes path item, invalid value",
			pathItem: withPathItemParam(openapi.ParameterQuery, "limit", true, integer),
			op:       openapitest.WithQueryParam("limit", false, openapitest.WithParamSchema(str)),
			request:  request("/pets?limit=abc"),
			status:   http.StatusOK,
			test: func(t *testing.T, r *common.HttpEventRequest) {
				require.Equal(t, map[string]any{"limit": "abc"}, r.Query)
			},
		},
		{
			name:     "query: operation relaxes path item, no value",
			pathItem: withPathItemParam(openapi.ParameterQuery, "limit", true, integer),
			op:       openapitest.WithQueryParam("limit", false, openapitest.WithParamSchema(str)),
			request:  request("/pets"),
			status:   http.StatusOK,
			test: func(t *testing.T, r *common.HttpEventRequest) {
				// like any optional query parameter without a value: the key is there, the value is nil
				require.Equal(t, map[string]any{"limit": nil}, r.Query)
			},
		},
		{
			name:     "header: operation relaxes path item, invalid value",
			pathItem: withPathItemParam(openapi.ParameterHeader, "X-Limit", true, integer),
			op:       openapitest.WithHeaderParam("X-Limit", false, openapitest.WithParamSchema(str)),
			request:  request("/pets", "X-Limit", "abc"),
			status:   http.StatusOK,
			test: func(t *testing.T, r *common.HttpEventRequest) {
				require.Equal(t, "abc", r.Header["X-Limit"])
			},
		},
		{
			name:     "header: operation relaxes path item, no value",
			pathItem: withPathItemParam(openapi.ParameterHeader, "X-Limit", true, integer),
			op:       openapitest.WithHeaderParam("X-Limit", false, openapitest.WithParamSchema(str)),
			request:  request("/pets"),
			status:   http.StatusOK,
			test: func(t *testing.T, r *common.HttpEventRequest) {
				require.NotContains(t, r.Header, "X-Limit")
			},
		},
		{
			name:     "header: names differ in case, invalid value",
			pathItem: withPathItemParam(openapi.ParameterHeader, "X-Trace", true, integer),
			op:       openapitest.WithHeaderParam("x-trace", false, openapitest.WithParamSchema(str)),
			request:  request("/pets", "X-Trace", "abc"),
			status:   http.StatusOK,
			test: func(t *testing.T, r *common.HttpEventRequest) {
				require.Equal(t, "abc", r.Header["x-trace"])
				require.NotContains(t, r.Header, "X-Trace")
			},
		},
		{
			name:     "header: names differ in case, no value",
			pathItem: withPathItemParam(openapi.ParameterHeader, "X-Trace", true, integer),
			op:       openapitest.WithHeaderParam("x-trace", false, openapitest.WithParamSchema(str)),
			request:  request("/pets"),
			status:   http.StatusOK,
			test: func(t *testing.T, r *common.HttpEventRequest) {
				require.NotContains(t, r.Header, "X-Trace")
				require.NotContains(t, r.Header, "x-trace")
			},
		},
		{
			name:     "cookie: operation relaxes path item, invalid value",
			pathItem: withPathItemParam(openapi.ParameterCookie, "limit", true, integer),
			op:       openapitest.WithCookieParam("limit", false, openapitest.WithParamSchema(str)),
			request:  request("/pets", "Cookie", "limit=abc"),
			status:   http.StatusOK,
			test: func(t *testing.T, r *common.HttpEventRequest) {
				require.Equal(t, map[string]any{"limit": "abc"}, r.Cookie)
			},
		},
		{
			name:     "cookie: operation relaxes path item, no value",
			pathItem: withPathItemParam(openapi.ParameterCookie, "limit", true, integer),
			op:       openapitest.WithCookieParam("limit", false, openapitest.WithParamSchema(str)),
			request:  request("/pets"),
			status:   http.StatusOK,
			test: func(t *testing.T, r *common.HttpEventRequest) {
				require.Empty(t, r.Cookie)
			},
		},
		{
			name:     "query: operation stricter than path item, invalid value",
			pathItem: withPathItemParam(openapi.ParameterQuery, "limit", false, str),
			op:       openapitest.WithQueryParam("limit", true, openapitest.WithParamSchema(integer)),
			request:  request("/pets?limit=abc"),
			status:   http.StatusInternalServerError,
		},
		{
			name:     "query: operation stricter than path item, no value",
			pathItem: withPathItemParam(openapi.ParameterQuery, "limit", false, str),
			op:       openapitest.WithQueryParam("limit", true, openapitest.WithParamSchema(integer)),
			request:  request("/pets"),
			status:   http.StatusInternalServerError,
		},
		{
			name:     "same name in another location is another parameter",
			pathItem: withPathItemParam(openapi.ParameterQuery, "limit", true, integer),
			op:       openapitest.WithHeaderParam("limit", false, openapitest.WithParamSchema(str)),
			request:  request("/pets", "limit", "abc"),
			status:   http.StatusInternalServerError,
		},
		{
			name:     "same name in another location, both given",
			pathItem: withPathItemParam(openapi.ParameterQuery, "limit", true, integer),
			op:       openapitest.WithHeaderParam("limit", false, openapitest.WithParamSchema(str)),
			request:  request("/pets?limit=5", "limit", "abc"),
			status:   http.StatusOK,
			test: func(t *testing.T, r *common.HttpEventRequest) {
				require.Equal(t, map[string]any{"limit": int64(5)}, r.Query)
				require.Equal(t, "abc", r.Header["limit"])
			},
		},
		{
			name:     "path item parameter without override still applies",
			pathItem: withPathItemParam(openapi.ParameterQuery, "limit", true, integer),
			op:       openapitest.WithQueryParam("offset", false, openapitest.WithParamSchema(integer)),
			request:  request("/pets?offset=1"),
			status:   http.StatusInternalServerError,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			log.SetOutput(io.Discard)
			config := openapitest.NewConfig("3.0",
				openapitest.WithInfo("Testing", "", ""),
				openapitest.WithServer("http://localhost", ""),
				openapitest.WithPath("/pets",
					openapitest.WithOperation(http.MethodGet, tc.op,
						openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json"))),
					tc.pathItem))

			var seen *common.HttpEventRequest
			f := enginetest.HttpEventHandlerFunc(func(request *common.HttpEventRequest, _ *common.HttpEventResponse) []*common.Action {
				seen = request
				return nil
			})
			h := openapi.NewHandler(config, f, events.NewStoreManager(&index{}))
			rr := httptest.NewRecorder()
			status := http.StatusOK
			if err := h.ServeHTTP(rr, tc.request()); err != nil {
				status = err.StatusCode
			}

			require.Equal(t, tc.status, status)
			if tc.test != nil {
				require.NotNil(t, seen, "script was not called")
				tc.test(t, seen)
			}
		})
	}
}

// Path parameters are matched by name, so the operation's definition has to win here, too.
func TestHandler_ParameterOverride_PathParameter(t *testing.T) {
	log.SetOutput(io.Discard)
	config := openapitest.NewConfig("3.0",
		openapitest.WithInfo("Testing", "", ""),
		openapitest.WithServer("http://localhost", ""),
		openapitest.WithPath("/pets/{id}",
			openapitest.WithOperation(http.MethodGet,
				openapitest.WithOperationParam("id", true, openapitest.WithParamSchema(schematest.New("string"))),
				openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json"))),
			openapitest.WithPathParam("id", openapitest.WithParamSchema(schematest.New("integer")))))

	var seen *common.HttpEventRequest
	f := enginetest.HttpEventHandlerFunc(func(request *common.HttpEventRequest, _ *common.HttpEventResponse) []*common.Action {
		seen = request
		return nil
	})
	h := openapi.NewHandler(config, f, events.NewStoreManager(&index{}))

	err := h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "http://localhost/pets/abc", nil))

	require.Nil(t, err)
	require.Equal(t, map[string]any{"id": "abc"}, seen.Path)
}

// A request must not write into the parameters of the published config: a config merged
// from several files can have spare capacity in the parameters of a path item, and requests
// to other operations of the path item run at the same time.
func TestHandler_DoesNotModifyPathItemParameters(t *testing.T) {
	log.SetOutput(io.Discard)
	str := schematest.New("string")
	first := openapitest.NewConfig("3.0",
		openapitest.WithInfo("Testing", "", ""),
		openapitest.WithServer("http://localhost", ""),
		openapitest.WithPath("/pets",
			withPathItemParam(openapi.ParameterQuery, "a", false, str),
			withPathItemParam(openapi.ParameterQuery, "b", false, str),
			withPathItemParam(openapi.ParameterQuery, "c", false, str),
			openapitest.WithOperation(http.MethodGet,
				openapitest.WithQueryParam("get", false, openapitest.WithParamSchema(str)),
				openapitest.WithResponse(http.StatusOK, openapitest.WithContent("application/json")))))
	patch := openapitest.NewConfig("3.0",
		openapitest.WithInfo("Testing", "", ""),
		openapitest.WithPath("/pets",
			withPathItemParam(openapi.ParameterQuery, "d", false, str)))
	config := &openapi.Config{}
	config.Patch(first)
	config.Patch(patch)
	pathItem := config.Paths.Lookup("/pets").Value
	require.Greater(t, cap(pathItem.Parameters), len(pathItem.Parameters), "test needs spare capacity")

	f := enginetest.HttpEventHandlerFunc(func(*common.HttpEventRequest, *common.HttpEventResponse) []*common.Action {
		return nil
	})
	h := openapi.NewHandler(config, f, events.NewStoreManager(&index{}))
	err := h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "http://localhost/pets?get=x", nil))
	require.Nil(t, err)

	spare := pathItem.Parameters[len(pathItem.Parameters):cap(pathItem.Parameters)]
	for _, p := range spare {
		require.Nil(t, p, "the request wrote into the parameters of the path item")
	}
}

func TestHandler_ValidationErrors(t *testing.T) {
	jsonResponse := openapitest.WithResponse(http.StatusOK,
		openapitest.WithContent("application/json", openapitest.WithSchema(schematest.New("string"))))
	cfg := openapitest.NewConfig("3.0", openapitest.WithInfo("Pets", "", ""),
		openapitest.WithPath("/pets", openapitest.WithOperation(http.MethodPost,
			openapitest.WithQueryParam("limit", false, openapitest.WithParamSchema(schematest.New("integer"))),
			openapitest.WithRequestBody("", true, openapitest.WithRequestContent("application/json",
				openapitest.WithSchema(schematest.New("object",
					schematest.WithProperty("name", schematest.New("string")),
					schematest.WithProperty("tags", schematest.New("array", schematest.WithItems("string"))),
				)))),
			jsonResponse)))
	post := func(contentType, body string) *http.Request {
		r := httptest.NewRequest(http.MethodPost, "http://localhost/pets", strings.NewReader(body))
		r.Header.Set("Content-Type", contentType)
		return r
	}
	serve := func(t *testing.T, r *http.Request, emit enginetest.HttpEventHandlerFunc) (*openapi.HttpLog, *openapi.HttpError) {
		eh := &eventstest.Handler{}
		err := openapi.NewHandler(cfg, emit, eh).ServeHTTP(httptest.NewRecorder(), r)
		if len(eh.Events) == 0 {
			return nil, err
		}
		return eh.Events[0].Data.(*openapi.HttpLog), err
	}
	at := func(path string) *string { return &path }

	testcases := []struct {
		name string
		test func(t *testing.T)
	}{
		{
			name: "invalid body",
			test: func(t *testing.T) {
				l, _ := serve(t, post("application/json", `{"tags": ["a", 1]}`), nil)

				require.Equal(t, []events.ValidationError{{
					Location: "request.body", Path: at("/tags/1"), Keyword: "type", Message: "invalid type, expected string but got number",
				}}, l.ValidationErrors)
				require.Equal(t, 0, l.ValidationErrorCount)
				require.Equal(t, "read request body 'application/json' failed: 1 validation error:\n\t- /tags/1: invalid type, expected string but got number (type)", l.Error)
			},
		},
		{
			name: "more violations than an event keeps",
			test: func(t *testing.T) {
				body := `{"tags": [` + strings.TrimSuffix(strings.Repeat("1,", 21), ",") + `]}`

				l, _ := serve(t, post("application/json", body), nil)

				require.Len(t, l.ValidationErrors, 20)
				require.Equal(t, 21, l.ValidationErrorCount)
			},
		},
		{
			name: "malformed body",
			test: func(t *testing.T) {
				l, _ := serve(t, post("application/json", `{`), nil)

				require.Equal(t, []events.ValidationError{{
					Location: "request.body", Message: "read request body 'application/json' failed: invalid json format: unexpected end of JSON input",
				}}, l.ValidationErrors)
			},
		},
		{
			name: "missing body",
			test: func(t *testing.T) {
				l, _ := serve(t, post("application/json", ``), nil)

				require.Equal(t, []events.ValidationError{{Location: "request.body", Message: "request body is required"}}, l.ValidationErrors)
			},
		},
		{
			name: "unsupported Content-Type",
			test: func(t *testing.T) {
				l, _ := serve(t, post("text/plain", `a`), nil)

				require.Len(t, l.ValidationErrors, 1)
				require.Equal(t, "request.body", l.ValidationErrors[0].Location)
				require.Contains(t, l.ValidationErrors[0].Message, "Unsupported Content-Type")
			},
		},
		{
			name: "unsupported Accept has none",
			test: func(t *testing.T) {
				r := post("application/json", `{}`)
				r.Header.Set("Accept", "text/csv")

				l, _ := serve(t, r, nil)

				require.NotEmpty(t, l.Error)
				require.Empty(t, l.ValidationErrors)
			},
		},
		{
			name: "script error has none",
			test: func(t *testing.T) {
				l, _ := serve(t, post("application/json", `{}`), func(*common.HttpEventRequest, *common.HttpEventResponse) []*common.Action {
					return []*common.Action{{Error: &common.Error{Message: "boom"}}}
				})

				require.NotNil(t, l.Failure())
				require.Empty(t, l.ValidationErrors)
			},
		},
		{
			name: "an invalid parameter is the only one checked",
			test: func(t *testing.T) {
				r := httptest.NewRequest(http.MethodPost, "http://localhost/pets?limit=a", strings.NewReader(`{"tags": [1]}`))
				r.Header.Set("Content-Type", "application/json")

				_, err := serve(t, r, nil)

				require.Equal(t, http.StatusInternalServerError, err.StatusCode)
				require.Equal(t, "parse query parameter 'limit' failed: 1 validation error:\n\t- /: invalid type, expected integer but got string (type)", err.Message)
				require.Equal(t, []events.ValidationError{{
					Location: "request.query.limit", Path: at(""), Keyword: "type", Message: "invalid type, expected integer but got string",
				}}, err.ValidationErrors)
				require.Equal(t, err.Message, err.Trace[1].Error)
			},
		},
		{
			name: "no matching endpoint has none",
			test: func(t *testing.T) {
				_, err := serve(t, httptest.NewRequest(http.MethodGet, "http://localhost/unknown", nil), nil)

				require.Equal(t, http.StatusNotFound, err.StatusCode)
				require.Empty(t, err.ValidationErrors)
			},
		},
		{
			name: "method not allowed has none",
			test: func(t *testing.T) {
				_, err := serve(t, httptest.NewRequest(http.MethodDelete, "http://localhost/pets", nil), nil)

				require.Equal(t, http.StatusMethodNotAllowed, err.StatusCode)
				require.Empty(t, err.ValidationErrors)
			},
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) { tc.test(t) })
	}
}
