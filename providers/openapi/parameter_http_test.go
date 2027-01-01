package openapi

import (
	"mokapi/providers/openapi/schema"
	"mokapi/providers/openapi/schema/schematest"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseParam(t *testing.T) {
	testcases := []struct {
		name    string
		request *http.Request
		route   string
		params  Parameters
		test    func(t *testing.T, p *RequestParameters)
	}{
		{
			name:    "path parameter",
			request: &http.Request{URL: &url.URL{Path: "/api/v1/channels/test/messages/123456743/test"}},
			route:   "/api/v1/channels/{channel}/messages/{id}/test",
			params: Parameters{
				&ParameterRef{Value: &Parameter{
					Name:     "channel",
					Type:     ParameterPath,
					Schema:   schematest.New("string"),
					Required: new(true),
				}},
				&ParameterRef{Value: &Parameter{
					Name:     "id",
					Type:     ParameterPath,
					Schema:   schematest.New("integer", schematest.WithFormat("int64")),
					Required: new(true),
				}},
			},
			test: func(t *testing.T, p *RequestParameters) {
				require.Contains(t, p.Path, "channel")
				require.Equal(t, "test", p.Path["channel"].Value)
				require.Contains(t, p.Path, "id")
				require.Equal(t, int64(123456743), p.Path["id"].Value)
			},
		},
		{
			name:    "query parameter",
			request: &http.Request{URL: &url.URL{Path: "/api/v1/search", RawQuery: "limit=10"}},
			route:   "/api/v1/search",
			params: Parameters{
				&ParameterRef{
					Value: &Parameter{
						Name:   "limit",
						Type:   ParameterQuery,
						Schema: schematest.New("integer"),
					},
				},
			},
			test: func(t *testing.T, p *RequestParameters) {
				require.Contains(t, p.Query, "limit")
				require.Equal(t, int64(10), p.Query["limit"].Value)
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			params, err := FromRequest(tc.params, tc.route, tc.request)
			require.NoError(t, err)
			tc.test(t, params)
		})
	}
}

// All invalid parameters are reported, one block each.
func TestFromRequest_InvalidParameters(t *testing.T) {
	param := func(in Location, name string, s *schema.Schema) *ParameterRef {
		return &ParameterRef{Value: &Parameter{Name: name, Type: in, Schema: s, Required: new(true)}}
	}
	integer := schematest.New("integer")
	notInteger := "1 validation error:\n\t- /: invalid type, expected integer but got string (type)"

	testcases := []struct {
		name   string
		params Parameters
		route  string
		url    string
		header map[string]string
		error  string
	}{
		{
			name:   "one invalid parameter",
			params: Parameters{param(ParameterQuery, "limit", integer), param(ParameterQuery, "page", integer)},
			route:  "/pets", url: "/pets?limit=a&page=1",
			error: "parse query parameter 'limit' failed: " + notInteger,
		},
		{
			name:   "two invalid parameters in the order of the specification",
			params: Parameters{param(ParameterQuery, "limit", integer), param(ParameterQuery, "page", integer)},
			route:  "/pets", url: "/pets?page=b&limit=a",
			error: "parse query parameter 'limit' failed: " + notInteger + "\nparse query parameter 'page' failed: " + notInteger,
		},
		{
			name:   "missing and invalid",
			params: Parameters{param(ParameterHeader, "trace", integer), param(ParameterQuery, "limit", integer)},
			route:  "/pets", url: "/pets?limit=a",
			error: "parse header parameter 'trace' failed: parameter is required\nparse query parameter 'limit' failed: " + notInteger,
		},
		{
			name:   "query and path",
			params: Parameters{param(ParameterPath, "id", integer), param(ParameterQuery, "limit", integer)},
			route:  "/pets/{id}", url: "/pets/x?limit=a",
			error: "parse query parameter 'limit' failed: " + notInteger + "\nparam \"id\": " + notInteger,
		},
		{
			name:   "two path parameters",
			params: Parameters{param(ParameterPath, "id", integer), param(ParameterPath, "tag", integer)},
			route:  "/pets/{id}/{tag}", url: "/pets/x/y",
			error: "param \"id\": " + notInteger + "\nparam \"tag\": " + notInteger,
		},
		{
			name:   "one of two path parameters in the same segment",
			params: Parameters{param(ParameterPath, "x", integer), param(ParameterPath, "y", integer)},
			route:  "/pets/{x},{y}", url: "/pets/a,1",
			error: "param \"x\": " + notInteger,
		},
		{
			name:   "a segment that doesn't match is reported once",
			params: Parameters{param(ParameterPath, "x", integer), param(ParameterPath, "y", integer)},
			route:  "/pets/{x},{y}", url: "/pets/1",
			error: `segment "1" does not match route "{x},{y}"`,
		},
		{
			name: "property of an object in a path",
			params: Parameters{param(ParameterPath, "filter",
				schematest.New("object", schematest.WithProperty("age", integer)))},
			route: "/pets/{filter}", url: "/pets/age,a",
			error: "param \"filter\": parse property 'age' failed: 1 validation error:\n\t- /age: invalid type, expected integer but got string (type)",
		},
		{
			name: "property of an exploded query object",
			params: Parameters{{Value: &Parameter{Name: "filter", Type: ParameterQuery, Style: "form", Explode: new(true),
				Schema: schematest.New("object", schematest.WithProperty("age", integer))}}},
			route: "/pets", url: "/pets?age=a",
			error: "parse query parameter 'filter' failed: 1 validation error:\n\t- /age: invalid type, expected integer but got string (type)",
		},
		{
			name: "item of a property of a deepObject, the first property by name",
			params: Parameters{{Value: &Parameter{Name: "filter", Type: ParameterQuery, Style: "deepObject", Explode: new(true),
				Schema: schematest.New("object",
					schematest.WithProperty("b", integer),
					schematest.WithProperty("a", schematest.New("array", schematest.WithItems("integer"))),
				)}}},
			route: "/pets", url: "/pets?filter[b]=x&filter[a]=1&filter[a]=y",
			error: "parse query parameter 'filter' failed: 1 validation error:\n\t- /a/1: invalid type, expected integer but got string (type)",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, tc.url, nil)
			for k, v := range tc.header {
				r.Header.Set(k, v)
			}

			_, err := FromRequest(tc.params, tc.route, r)

			require.EqualError(t, err, tc.error)
		})
	}
}
