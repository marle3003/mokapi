package parser_test

import (
	"encoding/json"
	"errors"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/schema/json/parser"
	"mokapi/schema/json/schema"
	"mokapi/schema/json/schema/schematest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParser_ParseAny(t *testing.T) {
	testcases := []struct {
		name   string
		data   interface{}
		schema *schema.Schema
		test   func(t *testing.T, i interface{}, err error)
	}{
		{
			name: "any",
			data: 12,
			schema: schematest.NewAny(
				schematest.New("string"),
				schematest.New("integer")),
			test: func(t *testing.T, i interface{}, err error) {
				require.NoError(t, err)
				require.Equal(t, int64(12), i)
			},
		},
		{
			name: "not match any",
			data: 12.6,
			schema: schematest.NewAny(
				schematest.New("string"),
				schematest.New("integer")),
			test: func(t *testing.T, i interface{}, err error) {
				require.EqualError(t, err, "1 validation error:\n\t- /: does not match any schemas (anyOf)\n\t\t- /: invalid type, expected string but got number (type)\n\t\t- /: invalid type, expected integer but got number (type)")
			},
		},
		{
			name: "nil but not nullable",
			data: nil,
			schema: schematest.NewAny(
				schematest.New("string"),
				schematest.New("integer")),
			test: func(t *testing.T, i interface{}, err error) {
				require.EqualError(t, err, "1 validation error:\n\t- /: does not match any schemas (anyOf)\n\t\t- /: invalid type, expected string but got null (type)\n\t\t- /: invalid type, expected integer but got null (type)")
			},
		},
		{
			name: "nil and nullable",
			data: nil,
			schema: schematest.NewAny(
				schematest.NewTypes([]string{"string", "null"}),
				schematest.New("integer")),
			test: func(t *testing.T, i interface{}, err error) {
				require.NoError(t, err)
				require.Nil(t, i)
			},
		},
		{
			name: "any object",
			data: map[string]interface{}{"foo": "bar"},
			schema: schematest.NewAny(
				schematest.New("object",
					schematest.WithProperty("foo", schematest.New("integer"))),
				schematest.New("object",
					schematest.WithProperty("foo", schematest.New("string")))),
			test: func(t *testing.T, i interface{}, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]interface{}{"foo": "bar"}, i)
			},
		},
		{
			name: "missing required property should not error",
			data: map[string]interface{}{"name": "bar"},
			schema: schematest.NewAny(
				schematest.New("object",
					schematest.WithProperty("name", schematest.New("string"))),
				schematest.New("object",
					schematest.WithProperty("name", schematest.New("string")),
					schematest.WithProperty("age", schematest.New("integer")),
					schematest.WithRequired("age"),
				)),
			test: func(t *testing.T, i interface{}, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]interface{}{"name": "bar"}, i)
			},
		},
		{
			name: "merge",
			data: map[string]interface{}{"name": "bar", "age": 12},
			schema: schematest.NewAny(
				schematest.New("object",
					schematest.WithProperty("name", schematest.New("string"))),
				schematest.New("object",
					schematest.WithProperty("age", schematest.New("integer")),
					schematest.WithRequired("age"),
				)),
			test: func(t *testing.T, i interface{}, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]interface{}{"name": "bar", "age": int64(12)}, i)
			},
		},
		{
			name: "anyOf: object containing both properties",
			data: map[string]interface{}{"test": 12, "test2": true},
			schema: schematest.NewAny(
				schematest.New("object", schematest.WithProperty("test", schematest.New("integer"))),
				schematest.New("object", schematest.WithProperty("test2", schematest.New("boolean"))),
			),
			test: func(t *testing.T, i interface{}, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]interface{}{"test": int64(12), "test2": true}, i)
			},
		},
		{
			name: "anyOf",
			data: "hello world",
			schema: schematest.NewAny(
				schematest.New("object", schematest.WithProperty("test", schematest.New("integer"))),
				schematest.New("string"),
			),
			test: func(t *testing.T, i interface{}, err error) {
				require.NoError(t, err)
				require.Equal(t, "hello world", i)
			},
		},
		{
			name: "free-form but not override",
			data: map[string]interface{}{"foo": 12, "bar": 12},
			schema: schematest.NewAny(
				schematest.New("object", schematest.WithFreeForm(true)),
				schematest.New("object", schematest.WithProperty("bar", schematest.New("integer"))),
			),
			test: func(t *testing.T, i interface{}, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]interface{}{"foo": 12, "bar": int64(12)}, i)
			},
		},
		{
			name: "free-form overriding value",
			data: map[string]interface{}{"foo": 12},
			schema: schematest.NewAny(
				schematest.New("object", schematest.WithFreeForm(true)),
				schematest.New("object", schematest.WithProperty("foo", schematest.New("integer"))),
			),
			test: func(t *testing.T, i interface{}, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]interface{}{"foo": int64(12)}, i)
			},
		},
		{
			name: "free-form and second object defines no property",
			data: map[string]interface{}{"foo": 12},
			schema: schematest.NewAny(
				schematest.New("object", schematest.WithFreeForm(true)),
				schematest.New("object"),
			),
			test: func(t *testing.T, i interface{}, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]interface{}{"foo": 12}, i)
			},
		},
		{
			name: "first is not free-form",
			data: map[string]interface{}{"foo": "12", "bar": 12},
			schema: schematest.NewAny(
				schematest.New("object", schematest.WithProperty("foo", schematest.New("integer")), schematest.WithFreeForm(false)),
				schematest.New("object"),
			),
			test: func(t *testing.T, i interface{}, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]interface{}{"foo": "12", "bar": 12}, i)
			},
		},
		{
			name: "one with error",
			data: map[string]interface{}{"foo": 12},
			schema: schematest.NewAny(
				schematest.New("object", schematest.WithProperty("foo", schematest.New("string"))),
				schematest.New("object", schematest.WithProperty("foo", schematest.New("integer"))),
			),
			test: func(t *testing.T, i interface{}, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]interface{}{"foo": int64(12)}, i)
			},
		},
		{
			name: "unevaluatedProperties error",
			data: map[string]interface{}{"foo": "bar", "yuh": "abc"},
			schema: schematest.NewAny(
				schematest.New("object",
					schematest.WithProperty("foo", schematest.New("string")),
					schematest.WithUnevaluatedProperties(schematest.New("boolean")),
				),
			),
			test: func(t *testing.T, i interface{}, err error) {
				require.EqualError(t, err, "1 validation error:\n\t- /: does not match any schemas (anyOf)\n\t\t- /yuh: invalid type, expected boolean but got string (type)")
			},
		},
		{
			name: "unevaluatedProperties should only considered on valid ones",
			data: map[string]interface{}{"foo": 12, "bar": 123},
			schema: schematest.NewTypes(nil,
				schematest.Any(
					schematest.New("object",
						schematest.WithProperty("foo", schematest.New("string")),
					),
					schematest.New("object",
						schematest.WithProperty("foo", schematest.New("integer")),
						schematest.WithProperty("bar", schematest.New("integer")),
					),
				),
				schematest.WithUnevaluatedProperties(schematest.New("boolean")),
			),
			test: func(t *testing.T, i interface{}, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]interface{}{"foo": int64(12), "bar": int64(123)}, i)
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			p := &parser.Parser{Schema: tc.schema}
			r, err := p.Parse(tc.data)

			tc.test(t, r, err)
		})
	}
}

func TestParser_AnyOfHasTheReasonsOfAllBranches(t *testing.T) {
	testcases := []struct {
		name   string
		schema string
		value  string
		exp    []parser.Violation
	}{
		{
			name:   "scalar",
			schema: `{"anyOf": [{"type": "string"}, {"type": "boolean"}]}`, value: `1`,
			exp: []parser.Violation{{Path: at(""), Keyword: "anyOf", Schema: "#/anyOf", Message: "does not match any schemas", Errors: []parser.Violation{
				{Path: at(""), Keyword: "type", Schema: "#/anyOf/0/type", Message: "invalid type, expected string but got number"},
				{Path: at(""), Keyword: "type", Schema: "#/anyOf/1/type", Message: "invalid type, expected boolean but got number"},
			}}},
		},
		{
			name:   "array below a property",
			schema: `{"properties": {"a": {"anyOf": [{"minItems": 2}, {"items": {"type": "string"}}]}}}`, value: `{"a": [1]}`,
			exp: []parser.Violation{{Path: at("/a"), Keyword: "anyOf", Schema: "#/a/anyOf", Message: "does not match any schemas", Errors: []parser.Violation{
				{Path: at("/a"), Keyword: "minItems", Schema: "#/a/anyOf/0/minItems", Message: "item count 1 is less than minimum count of 2"},
				{Path: at("/a/0"), Keyword: "type", Schema: "#/a/anyOf/1/items/0/type", Message: "invalid type, expected string but got number"},
			}}},
		},
		{
			name:   "object",
			schema: `{"anyOf": [{"required": ["a"]}, {"properties": {"b": {"type": "string"}}}]}`, value: `{"b": 1}`,
			exp: []parser.Violation{{Path: at(""), Keyword: "anyOf", Schema: "#/anyOf", Message: "does not match any schemas", Errors: []parser.Violation{
				{Path: at(""), Keyword: "required", Schema: "#/anyOf/0/required", Message: "required properties are missing: a"},
				{Path: at("/b"), Keyword: "type", Schema: "#/anyOf/1/b/type", Message: "invalid type, expected string but got number"},
			}}},
		},
		{
			name:   "object with unevaluated properties in a branch",
			schema: `{"anyOf": [{"unevaluatedProperties": false}, {"required": ["a"]}]}`, value: `{"b": 1}`,
			exp: []parser.Violation{{Path: at(""), Keyword: "anyOf", Schema: "#/anyOf", Message: "does not match any schemas", Errors: []parser.Violation{
				{Path: at("/b"), Keyword: "unevaluatedProperties", Schema: "#/anyOf/0/unevaluatedProperties", Message: "property b not successfully evaluated and schema does not allow unevaluated properties"},
				{Path: at(""), Keyword: "required", Schema: "#/anyOf/1/required", Message: "required properties are missing: a"},
			}}},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.exp, violationsOf(t, tc.schema, tc.value))
		})
	}
}

// A branch that leads back to a schema that is already applied to the value is left out, it has no reason.
func TestParser_AnyOfSkippedBranchHasNoReason(t *testing.T) {
	for _, data := range []any{1, map[string]any{"b": 1}} {
		var s *schema.Schema
		require.NoError(t, json.Unmarshal([]byte(`{"$defs": {"a": {"anyOf": [{"$ref": "#/$defs/a"}, {"required": ["x"], "type": "object"}]}}, "$ref": "#/$defs/a"}`), &s))
		require.NoError(t, s.Parse(dynamictest.NewConfig(s), &dynamictest.Reader{}))

		_, err := (&parser.Parser{}).ParseWith(data, s)

		var parseErr *parser.Error
		require.True(t, errors.As(err, &parseErr))
		violations := parseErr.Violations()
		require.Len(t, violations, 1)
		require.Len(t, violations[0].Errors, 1, "%v", data)
		require.Equal(t, "#/anyOf/1/", violations[0].Errors[0].Schema[:len("#/anyOf/1/")])
	}
}
