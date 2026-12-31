package openapi_test

import (
	"mokapi/providers/openapi"
	"mokapi/providers/openapi/schema/schematest"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseQuery(t *testing.T) {
	testcases := []struct {
		name    string
		params  openapi.Parameters
		request func() *http.Request
		test    func(t *testing.T, result *openapi.RequestParameters, err error)
	}{
		{
			name: "integer",
			params: openapi.Parameters{
				{Value: &openapi.Parameter{
					Name:   "id",
					Type:   openapi.ParameterQuery,
					Schema: schematest.New("integer"),
					Style:  "form",
				}},
			},
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "https://foo.bar?id=5", nil)
			},
			test: func(t *testing.T, result *openapi.RequestParameters, err error) {
				require.NoError(t, err)
				require.Equal(t, int64(5), result.Query["id"].Value)
				require.Equal(t, "5", *result.Query["id"].Raw)
			},
		},
		{
			name: "boolean with enum",
			params: openapi.Parameters{
				{Value: &openapi.Parameter{
					Name:   "debug",
					Type:   openapi.ParameterQuery,
					Schema: schematest.New("boolean", schematest.WithEnumValues(true)),
					Style:  "form",
				}},
			},
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "https://foo.bar?debug=true", nil)
			},
			test: func(t *testing.T, result *openapi.RequestParameters, err error) {
				require.NoError(t, err)
				require.Equal(t, true, result.Query["debug"].Value)
			},
		},
		{
			name: "string with whitespace",
			params: openapi.Parameters{
				{Value: &openapi.Parameter{
					Name:   "foo",
					Type:   openapi.ParameterQuery,
					Schema: schematest.New("string"),
					Style:  "form",
				}},
			},
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "https://foo.bar?foo=Hello%20World", nil)
			},
			test: func(t *testing.T, result *openapi.RequestParameters, err error) {
				require.NoError(t, err)
				require.Equal(t, "Hello World", result.Query["foo"].Value)
			},
		},
		{
			name: "no query parameter",
			params: openapi.Parameters{
				{Value: &openapi.Parameter{
					Name:    "id",
					Type:    openapi.ParameterQuery,
					Schema:  schematest.New("integer"),
					Style:   "form",
					Explode: new(false),
				}},
			},
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "https://foo.bar", nil)
			},
			test: func(t *testing.T, result *openapi.RequestParameters, err error) {
				require.NoError(t, err)
				require.Len(t, result.Query, 1)
				require.Nil(t, result.Query["id"].Value)
				require.Nil(t, result.Query["id"].Raw)
			},
		},
		{
			name: "no query parameter but required",
			params: openapi.Parameters{
				{Value: &openapi.Parameter{
					Name:     "id",
					Type:     openapi.ParameterQuery,
					Schema:   schematest.New("integer"),
					Required: new(true),
					Style:    "form",
				}},
			},
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "https://foo.bar", nil)
			},
			test: func(t *testing.T, result *openapi.RequestParameters, err error) {
				require.EqualError(t, err, "parse query parameter 'id' failed: parameter is required")
			},
		},
		{
			name: "no query parameter with default",
			params: openapi.Parameters{
				{Value: &openapi.Parameter{
					Name:    "id",
					Type:    openapi.ParameterQuery,
					Schema:  schematest.New("integer", schematest.WithDefault(10)),
					Style:   "form",
					Explode: new(false),
				}},
			},
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "https://foo.bar", nil)
			},
			test: func(t *testing.T, result *openapi.RequestParameters, err error) {
				require.NoError(t, err)
				require.Len(t, result.Query, 1)
				require.Equal(t, 10, result.Query["id"].Value)
				require.Nil(t, result.Query["id"].Raw)
			},
		},
		{
			name: "integer array as form and explode",
			params: openapi.Parameters{
				{Value: &openapi.Parameter{
					Name:    "id",
					Type:    openapi.ParameterQuery,
					Schema:  schematest.New("array", schematest.WithItems("integer")),
					Style:   "form",
					Explode: new(true),
				}},
			},
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "https://foo.bar?id=3&id=4&id=5", nil)
			},
			test: func(t *testing.T, result *openapi.RequestParameters, err error) {
				require.NoError(t, err)
				require.Equal(t, []interface{}{int64(3), int64(4), int64(5)}, result.Query["id"].Value)
				require.Equal(t, "3,4,5", *result.Query["id"].Raw)
			},
		},
		{
			name: "integer array as form and not explode",
			params: openapi.Parameters{
				{Value: &openapi.Parameter{
					Name:    "id",
					Type:    openapi.ParameterQuery,
					Schema:  schematest.New("array", schematest.WithItems("integer")),
					Style:   "form",
					Explode: new(false),
				}},
			},
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "https://foo.bar?id=3,4,5", nil)
			},
			test: func(t *testing.T, result *openapi.RequestParameters, err error) {
				require.NoError(t, err)
				require.Equal(t, []interface{}{int64(3), int64(4), int64(5)}, result.Query["id"].Value)
			},
		},
		{
			name: "integer array space delimited and explode",
			params: openapi.Parameters{
				{Value: &openapi.Parameter{
					Name:    "id",
					Type:    openapi.ParameterQuery,
					Schema:  schematest.New("array", schematest.WithItems("integer")),
					Style:   "spaceDelimited",
					Explode: new(true),
				}},
			},
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "https://foo.bar?id=3&id=4&id=5", nil)
			},
			test: func(t *testing.T, result *openapi.RequestParameters, err error) {
				require.NoError(t, err)
				require.Equal(t, []interface{}{int64(3), int64(4), int64(5)}, result.Query["id"].Value)
			},
		},
		{
			name: "integer array space delimited and not explode",
			params: openapi.Parameters{
				{Value: &openapi.Parameter{
					Name:    "id",
					Type:    openapi.ParameterQuery,
					Schema:  schematest.New("array", schematest.WithItems("integer")),
					Style:   "spaceDelimited",
					Explode: new(false),
				}},
			},
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "https://foo.bar?id=3%204%205", nil)
			},
			test: func(t *testing.T, result *openapi.RequestParameters, err error) {
				require.NoError(t, err)
				require.Equal(t, []interface{}{int64(3), int64(4), int64(5)}, result.Query["id"].Value)
			},
		},
		{
			name: "integer array pipe delimited and explode",
			params: openapi.Parameters{
				{Value: &openapi.Parameter{
					Name:    "id",
					Type:    openapi.ParameterQuery,
					Schema:  schematest.New("array", schematest.WithItems("integer")),
					Style:   "pipeDelimited",
					Explode: new(true),
				}},
			},
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "https://foo.bar?id=3&id=4&id=5", nil)
			},
			test: func(t *testing.T, result *openapi.RequestParameters, err error) {
				require.NoError(t, err)
				require.Equal(t, []interface{}{int64(3), int64(4), int64(5)}, result.Query["id"].Value)
			},
		},
		{
			name: "integer array pipe delimited and not explode",
			params: openapi.Parameters{
				{Value: &openapi.Parameter{
					Name:    "id",
					Type:    openapi.ParameterQuery,
					Schema:  schematest.New("array", schematest.WithItems("integer")),
					Style:   "pipeDelimited",
					Explode: new(false),
				}},
			},
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "https://foo.bar?id=3|4|5", nil)
			},
			test: func(t *testing.T, result *openapi.RequestParameters, err error) {
				require.NoError(t, err)
				require.Equal(t, []interface{}{int64(3), int64(4), int64(5)}, result.Query["id"].Value)
			},
		},
		{
			name: "array with default",
			params: openapi.Parameters{
				{Value: &openapi.Parameter{
					Name:    "id",
					Type:    openapi.ParameterQuery,
					Schema:  schematest.New("array", schematest.WithDefault([]any{1, 2, 3})),
					Style:   "pipeDelimited",
					Explode: new(false),
				}},
			},
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "https://foo.bar", nil)
			},
			test: func(t *testing.T, result *openapi.RequestParameters, err error) {
				require.NoError(t, err)
				require.Equal(t, []any{1, 2, 3}, result.Query["id"].Value)
			},
		},
		{
			name: "object explode",
			params: openapi.Parameters{
				{Value: &openapi.Parameter{
					Name: "id",
					Type: openapi.ParameterQuery,
					Schema: schematest.New("object",
						schematest.WithProperty("role", schematest.New("string")),
						schematest.WithProperty("firstName", schematest.New("string")),
						schematest.WithProperty("msg", schematest.New("string")),
						schematest.WithProperty("foo", schematest.New("string")),
					),
					Style:   "form",
					Explode: new(true),
				}},
			},
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "https://foo.bar?role=admin&firstName=Alex&msg=Hello%20World&foo=foo%26bar", nil)
			},
			test: func(t *testing.T, result *openapi.RequestParameters, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]interface{}{"role": "admin", "firstName": "Alex", "msg": "Hello World", "foo": "foo&bar"}, result.Query["id"].Value)
				require.Equal(t, "role=admin&firstName=Alex&msg=Hello%20World&foo=foo%26bar", *result.Query["id"].Raw)
			},
		},
		{
			name: "object explode and required but no query",
			params: openapi.Parameters{
				{Value: &openapi.Parameter{
					Name: "id",
					Type: openapi.ParameterQuery,
					Schema: schematest.New("object",
						schematest.WithProperty("role", schematest.New("string")),
						schematest.WithProperty("firstName", schematest.New("string")),
					),
					Required: new(true),
					Style:    "form",
					Explode:  new(true),
				}},
			},
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "https://foo.bar", nil)
			},
			test: func(t *testing.T, result *openapi.RequestParameters, err error) {
				require.EqualError(t, err, "parse query parameter 'id' failed: parameter is required")
			},
		},
		{
			name: "object not explode and required but no query",
			params: openapi.Parameters{
				{Value: &openapi.Parameter{
					Name: "id",
					Type: openapi.ParameterQuery,
					Schema: schematest.New("object",
						schematest.WithProperty("role", schematest.New("string")),
						schematest.WithProperty("firstName", schematest.New("string")),
					),
					Required: new(true),
					Style:    "form",
					Explode:  new(false),
				}},
			},
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "https://foo.bar", nil)
			},
			test: func(t *testing.T, result *openapi.RequestParameters, err error) {
				require.EqualError(t, err, "parse query parameter 'id' failed: parameter is required")
			},
		},
		{
			name: "free form object explode",
			params: openapi.Parameters{
				{Value: &openapi.Parameter{
					Name: "id",
					Type: openapi.ParameterQuery,
					Schema: schematest.New("object",
						schematest.WithProperty("role", schematest.New("string")),
					),
					Style:   "form",
					Explode: new(true),
				}},
			},
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "https://foo.bar?role=admin&firstName=Alex", nil)
			},
			test: func(t *testing.T, result *openapi.RequestParameters, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]interface{}{"role": "admin", "firstName": "Alex"}, result.Query["id"].Value)
			},
		},
		{
			name: "not free form object explode but with extra property",
			params: openapi.Parameters{
				{Value: &openapi.Parameter{
					Name: "id",
					Type: openapi.ParameterQuery,
					Schema: schematest.New("object",
						schematest.WithProperty("role", schematest.New("string")),
						schematest.WithFreeForm(false),
					),
					Style:   "form",
					Explode: new(true),
				}},
			},
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "https://foo.bar?role=admin&firstName=Alex", nil)
			},
			test: func(t *testing.T, result *openapi.RequestParameters, err error) {
				require.EqualError(t, err, "parse query parameter 'id' failed: property 'firstName' not defined in schema: schema type=object properties=[role] free-form=false")
			},
		},
		{
			name: "dictionary explode",
			params: openapi.Parameters{
				{Value: &openapi.Parameter{
					Name:    "id",
					Type:    openapi.ParameterQuery,
					Schema:  schematest.New("object", schematest.WithAdditionalProperties(schematest.New("string"))),
					Style:   "form",
					Explode: new(true),
				}},
			},
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "https://foo.bar?role=admin&firstName=Alex", nil)
			},
			test: func(t *testing.T, result *openapi.RequestParameters, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]interface{}{"role": "admin", "firstName": "Alex"}, result.Query["id"].Value)
			},
		},
		{
			name: "object",
			params: openapi.Parameters{
				{Value: &openapi.Parameter{
					Name: "id",
					Type: openapi.ParameterQuery,
					Schema: schematest.New("object",
						schematest.WithProperty("role", schematest.New("string")),
						schematest.WithProperty("firstName", schematest.New("string")),
					),
					Style:   "form",
					Explode: new(false),
				}},
			},
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "https://foo.bar?id=role,admin,firstName,Alex", nil)
			},
			test: func(t *testing.T, result *openapi.RequestParameters, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]interface{}{"role": "admin", "firstName": "Alex"}, result.Query["id"].Value)
			},
		},
		{
			name: "deepObject",
			params: openapi.Parameters{
				{Value: &openapi.Parameter{
					Name: "id",
					Type: openapi.ParameterQuery,
					Schema: schematest.New("object",
						schematest.WithProperty("role", schematest.New("string")),
						schematest.WithProperty("firstName", schematest.New("string")),
					),
					Style:   "deepObject",
					Explode: new(true),
				}},
			},
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "https://foo.bar?id[role]=admin&id[firstName]=Alex&id[lastName]=Smith", nil)
			},
			test: func(t *testing.T, result *openapi.RequestParameters, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]interface{}{"role": "admin", "firstName": "Alex", "lastName": "Smith"}, result.Query["id"].Value)
			},
		},
		{
			name: "deepObject but not free-form",
			params: openapi.Parameters{
				{Value: &openapi.Parameter{
					Name: "id",
					Type: openapi.ParameterQuery,
					Schema: schematest.New("object",
						schematest.WithProperty("role", schematest.New("string")),
						schematest.WithProperty("firstName", schematest.New("string")),
						schematest.WithFreeForm(false),
					),
					Style:   "deepObject",
					Explode: new(true),
				}},
			},
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "https://foo.bar?id[role]=admin&id[firstName]=Alex&id[lastName]=Smith", nil)
			},
			test: func(t *testing.T, result *openapi.RequestParameters, err error) {
				require.EqualError(t, err, "parse query parameter 'id' failed: property 'lastName' not defined in schema: schema type=object properties=[role, firstName] free-form=false")
			},
		},
		{
			name: "deepObject invalid format",
			params: openapi.Parameters{
				{Value: &openapi.Parameter{
					Name: "id",
					Type: openapi.ParameterQuery,
					Schema: schematest.New("object",
						schematest.WithProperty("role", schematest.New("string")),
						schematest.WithProperty("age", schematest.New("integer")),
					),
					Style:   "deepObject",
					Explode: new(true),
				}},
			},
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "https://foo.bar?id[role]=admin&id[age]=foo&id[lastName]=Smith", nil)
			},
			test: func(t *testing.T, result *openapi.RequestParameters, err error) {
				require.EqualError(t, err, "parse query parameter 'id' failed: Validation error count 1:\n\t- #/type: invalid type, expected integer but got string")
			},
		},
		{
			name: "deepObject required but no query",
			params: openapi.Parameters{
				{Value: &openapi.Parameter{
					Name: "id",
					Type: openapi.ParameterQuery,
					Schema: schematest.New("object",
						schematest.WithProperty("role", schematest.New("string")),
						schematest.WithProperty("firstName", schematest.New("string")),
					),
					Required: new(true),
					Style:    "deepObject",
					Explode:  new(true),
				}},
			},
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "https://foo.bar", nil)
			},
			test: func(t *testing.T, result *openapi.RequestParameters, err error) {
				require.EqualError(t, err, "parse query parameter 'id' failed: parameter is required")
			},
		},
		{
			name: "object with default",
			params: openapi.Parameters{
				{Value: &openapi.Parameter{
					Name: "id",
					Type: openapi.ParameterQuery,
					Schema: schematest.New("object",
						schematest.WithProperty("role", schematest.New("string")),
						schematest.WithProperty("firstName", schematest.New("string")),
						schematest.WithDefault(map[string]any{"role": "admin", "firstName": "Alex"}),
					),
					Style: "form",
				}},
			},
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "https://foo.bar", nil)
			},
			test: func(t *testing.T, result *openapi.RequestParameters, err error) {
				require.Equal(t, map[string]any{"role": "admin", "firstName": "Alex"}, result.Query["id"].Value)
			},
		},
		{
			name: "boolean value true",
			params: openapi.Parameters{
				{Value: &openapi.Parameter{
					Name:     "enabled",
					Type:     openapi.ParameterQuery,
					Schema:   schematest.New("boolean"),
					Required: new(true),
				}},
			},
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "https://foo.bar?enabled=true", nil)
			},
			test: func(t *testing.T, result *openapi.RequestParameters, err error) {
				require.NoError(t, err)
				require.Equal(t, true, result.Query["enabled"].Value)
				require.Equal(t, "true", *(result.Query["enabled"].Raw))
			},
		},
	}

	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			r, err := openapi.FromRequest(tc.params, "", tc.request())
			tc.test(t, r, err)
		})

	}
}

func TestParseQueryDeepObjectOtherParameters(t *testing.T) {
	objectParameter := func(name string) *openapi.Parameter {
		return &openapi.Parameter{
			Name: name,
			Type: openapi.ParameterQuery,
			Schema: schematest.New("object",
				schematest.WithProperty("role", schematest.New("string")),
				schematest.WithFreeForm(false),
			),
			Style:   "deepObject",
			Explode: new(true),
		}
	}
	defaultParameter := objectParameter("filter")
	defaultParameter.Schema.Default = map[string]any{"role": "guest"}
	requiredParameter := objectParameter("filter")
	requiredParameter.Required = new(true)

	testcases := []struct {
		name    string
		params  openapi.Parameters
		query   url.Values
		want    map[string]any
		wantErr string
	}{
		{
			name:   "undeclared scalar pagination",
			params: openapi.Parameters{{Value: objectParameter("filter")}},
			query:  url.Values{"filter[role]": {"admin"}, "page": {"2"}},
			want:   map[string]any{"filter": map[string]any{"role": "admin"}},
		},
		{
			name: "declared scalar pagination",
			params: openapi.Parameters{
				{Value: objectParameter("filter")},
				{Value: &openapi.Parameter{
					Name:   "page",
					Type:   openapi.ParameterQuery,
					Schema: schematest.New("integer"),
					Style:  "form",
				}},
			},
			query: url.Values{"filter[role]": {"admin"}, "page": {"2"}},
			want:  map[string]any{"filter": map[string]any{"role": "admin"}, "page": int64(2)},
		},
		{
			name: "multiple object parameters",
			params: openapi.Parameters{
				{Value: objectParameter("filter")},
				{Value: objectParameter("selection")},
			},
			query: url.Values{"filter[role]": {"admin"}, "selection[role]": {"guest"}},
			want: map[string]any{
				"filter":    map[string]any{"role": "admin"},
				"selection": map[string]any{"role": "guest"},
			},
		},
		{
			name:   "optional object absent beside scalar",
			params: openapi.Parameters{{Value: objectParameter("filter")}},
			query:  url.Values{"page": {"2"}},
			want:   map[string]any{"filter": nil},
		},
		{
			name:   "default object absent beside scalar",
			params: openapi.Parameters{{Value: defaultParameter}},
			query:  url.Values{"page": {"2"}},
			want:   map[string]any{"filter": map[string]any{"role": "guest"}},
		},
		{
			name:    "required object absent beside scalar",
			params:  openapi.Parameters{{Value: requiredParameter}},
			query:   url.Values{"page": {"2"}},
			wantErr: "parse query parameter 'filter' failed: parameter is required",
		},
		{
			name:   "parameter name prefix lookalike",
			params: openapi.Parameters{{Value: objectParameter("filter")}},
			query:  url.Values{"otherfilter[role]": {"guest"}},
			want:   map[string]any{"filter": nil},
		},
		{
			name:   "parameter name suffix lookalike",
			params: openapi.Parameters{{Value: objectParameter("filter")}},
			query:  url.Values{"filter[role]other": {"guest"}},
			want:   map[string]any{"filter": nil},
		},
		{
			name:   "regexp punctuation is literal",
			params: openapi.Parameters{{Value: objectParameter("filter.name")}},
			query:  url.Values{"filterXname[role]": {"guest"}},
			want:   map[string]any{"filter.name": nil},
		},
		{
			name:   "lookalikes beside matching object",
			params: openapi.Parameters{{Value: objectParameter("filter")}},
			query: url.Values{
				"filter[role]":       {"admin"},
				"otherfilter[other]": {"guest"},
				"filter[other]tail":  {"guest"},
			},
			want: map[string]any{"filter": map[string]any{"role": "admin"}},
		},
		{
			name:    "matching unknown property is rejected",
			params:  openapi.Parameters{{Value: objectParameter("filter")}},
			query:   url.Values{"filter[unknown]": {"guest"}},
			wantErr: "parse query parameter 'filter' failed: property 'unknown' not defined in schema: schema type=object properties=[role] free-form=false",
		},
		{
			name: "property is array using multiple values",
			params: openapi.Parameters{{Value: &openapi.Parameter{
				Name: "filter",
				Type: openapi.ParameterQuery,
				Schema: schematest.New("object",
					schematest.WithProperty("role", schematest.New("array", schematest.WithItems("string"))),
				),
				Style:   "deepObject",
				Explode: new(true),
			}}},
			query: url.Values{
				"filter[role]": {"admin", "user"},
			},
			want: map[string]any{"filter": map[string]any{"role": []any{"admin", "user"}}},
		},
		{
			name: "property is array using comma separated values",
			params: openapi.Parameters{{Value: &openapi.Parameter{
				Name: "filter",
				Type: openapi.ParameterQuery,
				Schema: schematest.New("object",
					schematest.WithProperty("role", schematest.New("array", schematest.WithItems("string"))),
				),
				Style:   "deepObject",
				Explode: new(true),
			}}},
			query: url.Values{
				"filter[role]": {"admin,user"},
			},
			want: map[string]any{"filter": map[string]any{"role": []any{"admin,user"}}},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "https://foo.bar?"+tc.query.Encode(), nil)
			var result *openapi.RequestParameters
			var err error
			require.NotPanics(t, func() {
				result, err = openapi.FromRequest(tc.params, "", request)
			})
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			require.Len(t, result.Query, len(tc.want))
			for name, value := range tc.want {
				require.NotNil(t, result.Query[name])
				require.Equal(t, value, result.Query[name].Value)
			}
		})
	}
}

func TestParseQueryDeepObjectParameterNames(t *testing.T) {
	for _, name := range []string{
		"filter.name", "filter+name", "filter(name", "filter)name",
		"filter{name", "filter}name",
		"filter|name", "filter*name", "filter?name", "filter^name",
		"filter$name", `filter\name`,
	} {
		t.Run(name, func(t *testing.T) {
			params := openapi.Parameters{{Value: &openapi.Parameter{
				Name: name,
				Type: openapi.ParameterQuery,
				Schema: schematest.New("object",
					schematest.WithProperty("role", schematest.New("string")),
					schematest.WithFreeForm(false),
				),
				Style:   "deepObject",
				Explode: new(true),
			}}}
			query := url.Values{name + "[role]": {"admin"}}
			request := httptest.NewRequest(http.MethodGet, "https://foo.bar?"+query.Encode(), nil)
			var result *openapi.RequestParameters
			var err error
			require.NotPanics(t, func() {
				result, err = openapi.FromRequest(params, "", request)
			})
			require.NoError(t, err)
			require.Equal(t, map[string]any{"role": "admin"}, result.Query[name].Value)
			require.Equal(t, name+"[role]=admin", *result.Query[name].Raw)
		})
	}
}
