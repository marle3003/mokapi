package parser_test

import (
	"mokapi/schema/json/parser"
	"mokapi/schema/json/schema"
	"mokapi/schema/json/schema/schematest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParser_Array(t *testing.T) {
	testcases := []struct {
		name   string
		schema *schema.Schema
		data   interface{}
		test   func(t *testing.T, v interface{}, err error)
	}{
		{
			name:   "array error",
			schema: schematest.New("array"),
			data:   map[string]interface{}{"a": 1, "b": 2, "c": nil},
			test: func(t *testing.T, v interface{}, err error) {
				require.EqualError(t, err, "1 validation error:\n\t- /: invalid type, expected array but got object (type)")
			},
		},
		{
			name:   "array",
			schema: schematest.New("array"),
			data:   []interface{}{1, 2, 3, 4, 5},
			test: func(t *testing.T, v interface{}, err error) {
				require.NoError(t, err)
				require.Equal(t, []interface{}{1, 2, 3, 4, 5}, v)
			},
		},
		{
			name:   "array items error",
			schema: schematest.New("array", schematest.WithItems("integer")),
			data:   []interface{}{1, 2, 3, 4, "foo"},
			test: func(t *testing.T, v interface{}, err error) {
				require.EqualError(t, err, "1 validation error:\n\t- /4: invalid type, expected integer but got string (type)")
			},
		},
		{
			name:   "array items",
			schema: schematest.New("array", schematest.WithItems("integer")),
			data:   []interface{}{1, 2, 3, 4},
			test: func(t *testing.T, v interface{}, err error) {
				require.NoError(t, err)
				require.Equal(t, []interface{}{int64(1), int64(2), int64(3), int64(4)}, v)
			},
		},
		{
			name:   "empty array",
			schema: schematest.New("array", schematest.WithItems("integer")),
			data:   []interface{}{},
			test: func(t *testing.T, v interface{}, err error) {
				require.NoError(t, err)
				require.Equal(t, []interface{}{}, v)
			},
		},
		{
			name: "prefixItems error",
			schema: schematest.New("array", schematest.WithPrefixItems(
				schematest.New("integer"),
				schematest.New("integer"),
			)),
			data: []interface{}{1, "foo"},
			test: func(t *testing.T, v interface{}, err error) {
				require.EqualError(t, err, "1 validation error:\n\t- /1: invalid type, expected integer but got string (type)")
			},
		},
		{
			name: "prefixItems with items error",
			schema: schematest.New("array", schematest.WithPrefixItems(
				schematest.New("integer"),
				schematest.New("integer"),
			), schematest.WithItems("integer")),
			data: []interface{}{1, 2, "foo"},
			test: func(t *testing.T, v interface{}, err error) {
				require.EqualError(t, err, "1 validation error:\n\t- /2: invalid type, expected integer but got string (type)")
			},
		},
		{
			name: "prefixItems",
			schema: schematest.New("array", schematest.WithPrefixItems(
				schematest.New("integer"),
				schematest.New("integer"),
			)),
			data: []interface{}{1, 2},
			test: func(t *testing.T, v interface{}, err error) {
				require.NoError(t, err)
				require.Equal(t, []interface{}{int64(1), int64(2)}, v)
			},
		},
		{
			name: "prefixItems but longer",
			schema: schematest.New("array", schematest.WithPrefixItems(
				schematest.New("integer"),
				schematest.New("integer"),
			)),
			data: []interface{}{1, 2, 4.5},
			test: func(t *testing.T, v interface{}, err error) {
				require.NoError(t, err)
				require.Equal(t, []interface{}{int64(1), int64(2), 4.5}, v)
			},
		},
		{
			name: "prefixItems with items=false",
			schema: schematest.New("array", schematest.WithPrefixItems(
				schematest.New("integer"),
				schematest.New("integer"),
			), schematest.WithItemsNew(schematest.NewBool(false))),
			data: []interface{}{1, 2, "foo"},
			test: func(t *testing.T, v interface{}, err error) {
				require.EqualError(t, err, "1 validation error:\n\t- /2: schema always fails validation")
			},
		},
		{
			name: "prefixItems with unevaluatedItems=false",
			schema: schematest.New("array", schematest.WithPrefixItems(
				schematest.New("integer"),
				schematest.New("integer"),
			), schematest.WithUnevaluatedItems(&schema.Schema{Boolean: toBoolP(false)})),
			data: []interface{}{1, 2, "foo"},
			test: func(t *testing.T, v interface{}, err error) {
				require.EqualError(t, err, "1 validation error:\n\t- /2: item at index 2 has not been successfully evaluated and the schema does not allow unevaluated items (unevaluatedItems)")
			},
		},
		{
			name: "prefixItems with unevaluatedItems=string",
			schema: schematest.New("array", schematest.WithPrefixItems(
				schematest.New("integer"),
				schematest.New("integer"),
			), schematest.WithUnevaluatedItems(schematest.New("string"))),
			data: []interface{}{1, 2, "foo"},
			test: func(t *testing.T, v interface{}, err error) {
				require.NoError(t, err)
				require.Equal(t, []interface{}{int64(1), int64(2), "foo"}, v)
			},
		},
		{
			name:   "contains error",
			schema: schematest.New("array", schematest.WithContains(schematest.New("integer"))),
			data:   []interface{}{"foo"},
			test: func(t *testing.T, v interface{}, err error) {
				require.EqualError(t, err, "1 validation error:\n\t- /: no items match contains (contains)")
			},
		},
		{
			name:   "contains",
			schema: schematest.New("array", schematest.WithContains(schematest.New("integer"))),
			data:   []interface{}{"foo", 1},
			test: func(t *testing.T, v interface{}, err error) {
				require.NoError(t, err)
				require.Equal(t, []interface{}{"foo", 1}, v)
			},
		},
		{
			name: "minContains error",
			schema: schematest.New("array",
				schematest.WithContains(schematest.New("integer")),
				schematest.WithMinContains(2),
			),
			data: []interface{}{1},
			test: func(t *testing.T, v interface{}, err error) {
				require.EqualError(t, err, "1 validation error:\n\t- /: contains match count 1 is less than minimum contains count of 2 (minContains)")
			},
		},
		{
			name: "minContains",
			schema: schematest.New("array",
				schematest.WithContains(schematest.New("integer")),
				schematest.WithMinContains(2),
			),
			data: []interface{}{"foo", 1, 2},
			test: func(t *testing.T, v interface{}, err error) {
				require.NoError(t, err)
				require.Equal(t, []interface{}{"foo", 1, 2}, v)
			},
		},
		{
			name: "maxContains error",
			schema: schematest.New("array",
				schematest.WithContains(schematest.New("integer")),
				schematest.WithMaxContains(1),
			),
			data: []interface{}{1, 2},
			test: func(t *testing.T, v interface{}, err error) {
				require.EqualError(t, err, "1 validation error:\n\t- /: contains match count 2 exceeds maximum contains count of 1 (maxContains)")
			},
		},
		{
			name: "maxContains",
			schema: schematest.New("array",
				schematest.WithContains(schematest.New("integer")),
				schematest.WithMaxContains(2),
			),
			data: []interface{}{"foo", 1, 2},
			test: func(t *testing.T, v interface{}, err error) {
				require.NoError(t, err)
				require.Equal(t, []interface{}{"foo", 1, 2}, v)
			},
		},
		{
			name: "minItems error",
			schema: schematest.New("array",
				schematest.WithMinItems(2),
			),
			data: []interface{}{1},
			test: func(t *testing.T, v interface{}, err error) {
				require.EqualError(t, err, "1 validation error:\n\t- /: item count 1 is less than minimum count of 2 (minItems)")
			},
		},
		{
			name: "minItems",
			schema: schematest.New("array",
				schematest.WithMinItems(2),
			),
			data: []interface{}{"foo", 1, 2},
			test: func(t *testing.T, v interface{}, err error) {
				require.NoError(t, err)
				require.Equal(t, []interface{}{"foo", 1, 2}, v)
			},
		},
		{
			name: "maxItems error",
			schema: schematest.New("array",
				schematest.WithMaxItems(1),
			),
			data: []interface{}{1, 2},
			test: func(t *testing.T, v interface{}, err error) {
				require.EqualError(t, err, "1 validation error:\n\t- /: item count 2 exceeds maximum count of 1 (maxItems)")
			},
		},
		{
			name: "maxContains",
			schema: schematest.New("array",
				schematest.WithMaxContains(2),
			),
			data: []interface{}{"foo", 1, 2},
			test: func(t *testing.T, v interface{}, err error) {
				require.NoError(t, err)
				require.Equal(t, []interface{}{"foo", 1, 2}, v)
			},
		},
		{
			name: "uniqueItems error",
			schema: schematest.New("array",
				schematest.WithUniqueItems(),
			),
			data: []interface{}{1, 2, 2},
			test: func(t *testing.T, v interface{}, err error) {
				require.EqualError(t, err, "1 validation error:\n\t- /: non-unique array item at index 2 (uniqueItems)")
			},
		},
		{
			name: "uniqueItems",
			schema: schematest.New("array",
				schematest.WithUniqueItems(),
			),
			data: []interface{}{"foo", 1, 2},
			test: func(t *testing.T, v interface{}, err error) {
				require.NoError(t, err)
				require.Equal(t, []interface{}{"foo", 1, 2}, v)
			},
		},
		{
			name: "const error",
			schema: schematest.New("array",
				schematest.WithConst([]string{"a", "b", "c"}),
			),
			data: []string{"a", "b"},
			test: func(t *testing.T, v interface{}, err error) {
				require.EqualError(t, err, "1 validation error:\n\t- /: value '[a, b]' does not match const '[a, b, c]' (const)")
			},
		},
		{
			name: "uniqueItems",
			schema: schematest.New("array",
				schematest.WithConst([]string{"a", "b", "c"}),
			),
			data: []string{"a", "b", "c"},
			test: func(t *testing.T, v interface{}, err error) {
				require.NoError(t, err)
				require.Equal(t, []interface{}{"a", "b", "c"}, v)
			},
		},
		{
			name: "numErrors",
			schema: schematest.New("array",
				schematest.WithItems("string"),
			),
			data: []interface{}{"a", 1, 2},
			test: func(t *testing.T, v interface{}, err error) {
				require.EqualError(t, err, "2 validation errors:\n\t- /1: invalid type, expected string but got integer (type)\n\t- /2: invalid type, expected string but got integer (type)")
			},
		},
		{
			name: "numErrors nested",
			schema: schematest.New("array",
				schematest.WithItems("object",
					schematest.WithProperty("foo", schematest.New("string", schematest.WithMinLength(3))),
					schematest.WithProperty("bar", schematest.New("integer", schematest.WithMinimum(5))),
				),
			),
			data: []interface{}{
				map[string]interface{}{"foo": "foo"},
				map[string]interface{}{"foo": "foo", "bar": "bar"},
				map[string]interface{}{"foo": "a", "bar": "bar"},
			},
			test: func(t *testing.T, v interface{}, err error) {
				require.EqualError(t, err, "3 validation errors:\n\t- /1/bar: invalid type, expected integer but got string (type)\n\t- /2/foo: string 'a' is less than minimum of 3 (minLength)\n\t- /2/bar: invalid type, expected integer but got string (type)")
			},
		},
		{
			name: "pointer to array",
			schema: schematest.New("array",
				schematest.WithConst([]string{"a", "b", "c"}),
			),
			data: &[]string{"a", "b", "c"},
			test: func(t *testing.T, v interface{}, err error) {
				require.NoError(t, err)
				require.Equal(t, []interface{}{"a", "b", "c"}, v)
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			p := &parser.Parser{Schema: tc.schema}
			v, err := p.Parse(tc.data)
			tc.test(t, v, err)
		})
	}
}
