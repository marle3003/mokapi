package openapi

import (
	"mokapi/providers/openapi/schema/schematest"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
)

// The encoder is the reverse of the parsers. Every test encodes a value, puts it into a request
// and expects the parser to return the same value.
func TestEncodeQuery_RoundTrip(t *testing.T) {
	objectSchema := schematest.New("object",
		schematest.WithProperty("id", schematest.New("integer")),
		schematest.WithProperty("name", schematest.New("string")),
	)
	intArray := schematest.New("array", schematest.WithItems("integer"))

	testcases := []struct {
		name  string
		param *Parameter
		value any
		query string
	}{
		{
			name:  "string",
			param: &Parameter{Name: "q", Schema: schematest.New("string")},
			value: "a b&c",
			query: "q=a+b%26c",
		},
		{
			name:  "integer",
			param: &Parameter{Name: "q", Schema: schematest.New("integer")},
			value: int64(12),
			query: "q=12",
		},
		{
			name:  "default style is form",
			param: &Parameter{Name: "q", Schema: intArray},
			value: []any{int64(1), int64(2)},
			query: "q=1&q=2",
		},
		{
			name:  "array form explode",
			param: &Parameter{Name: "q", Style: "form", Explode: new(true), Schema: intArray},
			value: []any{int64(1), int64(2)},
			query: "q=1&q=2",
		},
		{
			name:  "array form without explode",
			param: &Parameter{Name: "q", Style: "form", Explode: new(false), Schema: intArray},
			value: []any{int64(1), int64(2)},
			query: "q=1%2C2",
		},
		{
			name:  "array spaceDelimited",
			param: &Parameter{Name: "q", Style: "spaceDelimited", Explode: new(false), Schema: intArray},
			value: []any{int64(1), int64(2)},
			query: "q=1+2",
		},
		{
			name:  "array pipeDelimited",
			param: &Parameter{Name: "q", Style: "pipeDelimited", Explode: new(false), Schema: intArray},
			value: []any{int64(1), int64(2)},
			query: "q=1%7C2",
		},
		{
			name:  "object form explode",
			param: &Parameter{Name: "q", Style: "form", Explode: new(true), Schema: objectSchema},
			value: map[string]any{"id": int64(1), "name": "foo"},
			query: "id=1&name=foo",
		},
		{
			name:  "object form without explode",
			param: &Parameter{Name: "q", Style: "form", Explode: new(false), Schema: objectSchema},
			value: map[string]any{"id": int64(1), "name": "foo"},
			query: "q=id%2C1%2Cname%2Cfoo",
		},
		{
			name:  "object deepObject",
			param: &Parameter{Name: "q", Style: "deepObject", Explode: new(true), Schema: objectSchema},
			value: map[string]any{"id": int64(1), "name": "foo"},
			query: "q%5Bid%5D=1&q%5Bname%5D=foo",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			tc.param.Type = ParameterQuery
			values, err := encodeQuery(tc.param, tc.value)
			require.NoError(t, err)
			require.Equal(t, tc.query, values.Encode())

			r := &http.Request{URL: &url.URL{RawQuery: values.Encode()}}
			parsed, err := parseQuery(withDefaultStyle(tc.param), r.URL)
			require.NoError(t, err)
			require.Equal(t, tc.value, parsed.Value)
		})
	}
}

func TestEncodeQuery_Errors(t *testing.T) {
	testcases := []struct {
		name  string
		param *Parameter
		value any
		err   string
	}{
		{
			name:  "nested array in array",
			param: &Parameter{Name: "q"},
			value: []any{[]any{"a"}},
			err:   "nested arrays and objects are not supported",
		},
		{
			name:  "nested object in object",
			param: &Parameter{Name: "q", Style: "form", Explode: new(true)},
			value: map[string]any{"a": map[string]any{}},
			err:   "nested arrays and objects are not supported",
		},
		{
			name:  "nested array in non-exploded array",
			param: &Parameter{Name: "q", Style: "form", Explode: new(false)},
			value: []any{[]any{"a"}},
			err:   "nested arrays and objects are not supported",
		},
		{
			name:  "nested object in deepObject",
			param: &Parameter{Name: "q", Style: "deepObject", Explode: new(true)},
			value: map[string]any{"a": map[string]any{}},
			err:   "nested arrays and objects are not supported",
		},
		{
			name:  "nested object in non-exploded object",
			param: &Parameter{Name: "q", Style: "form", Explode: new(false)},
			value: map[string]any{"a": []any{}},
			err:   "nested arrays and objects are not supported",
		},
		{
			name:  "nested array in deepObject array",
			param: &Parameter{Name: "q", Style: "deepObject", Explode: new(true)},
			value: map[string]any{"a": []any{[]any{}}},
			err:   "nested arrays and objects are not supported",
		},
		{
			name:  "object with unsupported style",
			param: &Parameter{Name: "q", Style: "pipeDelimited", Explode: new(false)},
			value: map[string]any{"a": "b"},
			err:   "unsupported style 'pipeDelimited', explode 'false' for an object",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			tc.param.Type = ParameterQuery
			_, err := encodeQuery(tc.param, tc.value)
			require.EqualError(t, err, tc.err)
		})
	}
}

func TestEncodeCookie_RoundTrip(t *testing.T) {
	objectSchema := schematest.New("object",
		schematest.WithProperty("id", schematest.New("integer")),
		schematest.WithProperty("name", schematest.New("string")),
	)

	testcases := []struct {
		name   string
		param  *Parameter
		value  any
		cookie string
	}{
		{
			name:   "string",
			param:  &Parameter{Name: "c", Schema: schematest.New("string")},
			value:  "abc",
			cookie: "abc",
		},
		{
			name:   "integer",
			param:  &Parameter{Name: "c", Schema: schematest.New("integer")},
			value:  int64(7),
			cookie: "7",
		},
		{
			name:   "array",
			param:  &Parameter{Name: "c", Schema: schematest.New("array", schematest.WithItems("integer"))},
			value:  []any{int64(1), int64(2)},
			cookie: "1,2",
		},
		{
			name:   "object explode",
			param:  &Parameter{Name: "c", Style: "form", Explode: new(true), Schema: objectSchema},
			value:  map[string]any{"id": int64(1), "name": "foo"},
			cookie: "id=1,name=foo",
		},
		{
			name:   "object without explode",
			param:  &Parameter{Name: "c", Style: "form", Explode: new(false), Schema: objectSchema},
			value:  map[string]any{"id": int64(1), "name": "foo"},
			cookie: "id,1,name,foo",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			tc.param.Type = ParameterCookie
			cookie, err := encodeCookie(tc.param, tc.value)
			require.NoError(t, err)
			require.Equal(t, tc.cookie, cookie)

			r := httptest.NewRequest(http.MethodGet, "http://localhost", nil)
			r.Header.Set("Cookie", (&http.Cookie{Name: tc.param.Name, Value: cookie}).String())
			parsed, err := parseCookie(withDefaultStyle(tc.param), r)
			require.NoError(t, err)
			require.Equal(t, tc.value, parsed.Value)
		})
	}
}

func TestEncodeCookie_NestedValueIsNotSupported(t *testing.T) {
	param := &Parameter{Name: "c", Type: ParameterCookie}
	for _, value := range []any{
		[]any{[]any{"a"}},
		map[string]any{"a": []any{"b"}},
	} {
		_, err := encodeCookie(param, value)
		require.ErrorContains(t, err, "nested arrays and objects are not supported")
	}
}
