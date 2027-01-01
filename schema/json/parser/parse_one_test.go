package parser_test

import (
	"encoding/json"
	"errors"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/schema/json/parser"
	"mokapi/schema/json/schema"
	"mokapi/schema/json/schema/schematest"
	"mokapi/sortedmap"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParser_ParseOne(t *testing.T) {
	testcases := []struct {
		name string
		s    *schema.Schema
		data interface{}
		test func(t *testing.T, v interface{}, err error)
	}{
		{
			name: "oneOf integer valid first",
			s: schematest.NewOneOf(
				schematest.New("integer", schematest.WithMultipleOf(5)),
				schematest.New("integer", schematest.WithMultipleOf(3)),
			),
			data: 10,
			test: func(t *testing.T, v interface{}, err error) {
				require.NoError(t, err)
				require.Equal(t, int64(10), v)
			},
		},
		{
			name: "oneOf integer valid second",
			s: schematest.NewOneOf(
				schematest.New("integer", schematest.WithMultipleOf(5)),
				schematest.New("integer", schematest.WithMultipleOf(3)),
			),
			data: 9,
			test: func(t *testing.T, v interface{}, err error) {
				require.NoError(t, err)
				require.Equal(t, int64(9), v)
			},
		},
		{
			name: "oneOf integer valid both",
			s: schematest.NewOneOf(
				schematest.New("integer", schematest.WithMultipleOf(5)),
				schematest.New("integer", schematest.WithMultipleOf(3)),
			),
			data: 15,
			test: func(t *testing.T, v interface{}, err error) {
				require.EqualError(t, err, "1 validation error:\n\t- /: valid against more than one schema: valid schema indexes: 0, 1 (oneOf)")
			},
		},
		{
			name: "oneOf is null",
			s: schematest.NewOneOf(
				schematest.New("integer"),
				nil,
			),
			data: 15,
			test: func(t *testing.T, v interface{}, err error) {
				require.EqualError(t, err, "1 validation error:\n\t- /: valid against more than one schema: valid schema indexes: 0, 1 (oneOf)")
			},
		},
		{
			name: "oneOf is empty",
			s: schematest.NewOneOf(
				schematest.New("integer"),
				&schema.Schema{},
			),
			data: 15,
			test: func(t *testing.T, v interface{}, err error) {
				require.EqualError(t, err, "1 validation error:\n\t- /: valid against more than one schema: valid schema indexes: 0, 1 (oneOf)")
			},
		},
		{
			name: "not valid against one schema",
			s: schematest.NewOneOf(
				schematest.New("integer"),
				schematest.New("boolean"),
			),
			data: "foo",
			test: func(t *testing.T, v interface{}, err error) {
				require.EqualError(t, err, "1 validation error:\n\t- /: valid against no schemas (oneOf)\n\t\t- /: invalid type, expected integer but got string (type)\n\t\t- /: invalid type, expected boolean but got string (type)")
			},
		},
		{
			name: "empty object match both",
			s: schematest.NewOneOf(
				schematest.New("object", schematest.WithProperty("foo", schematest.New("string"))),
				schematest.New("object", schematest.WithProperty("bar", schematest.New("string"))),
			),
			data: map[string]interface{}{},
			test: func(t *testing.T, v interface{}, err error) {
				require.EqualError(t, err, "1 validation error:\n\t- /: valid against more than one schema: valid schema indexes: 0, 1 (oneOf)")
			},
		},
		{
			name: "example from swagger.io but cat does not allow additional properties",
			s: schematest.NewOneOf(
				schematest.New("object",
					schematest.WithProperty("bark", schematest.New("boolean")),
					schematest.WithProperty("breed", schematest.New("string",
						schematest.WithEnum([]interface{}{"Dingo", "Husky", "Retriever", "Shepherd"})),
					),
				),
				schematest.New("object",
					schematest.WithProperty("hunts", schematest.New("boolean")),
					schematest.WithProperty("age", schematest.New("integer")),
					schematest.WithFreeForm(false),
				),
			),
			data: map[string]interface{}{"bark": true, "breed": "Dingo"},
			test: func(t *testing.T, result interface{}, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]interface{}{"bark": true, "breed": "Dingo"}, result)
			},
		},
		{
			name: "unevaluatedProperty",
			s: schematest.NewOneOf(
				schematest.New("object", schematest.WithUnevaluatedProperties(&schema.Schema{Boolean: toBoolP(false)})),
			),
			data: map[string]interface{}{"foo": "bar"},
			test: func(t *testing.T, v interface{}, err error) {
				require.EqualError(t, err, "1 validation error:\n\t- /: valid against no schemas (oneOf)\n\t\t- /foo: property foo not successfully evaluated and schema does not allow unevaluated properties (unevaluatedProperties)")
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			p := parser.Parser{Schema: tc.s, ValidateAdditionalProperties: true}
			v, err := p.Parse(tc.data)
			tc.test(t, v, err)
		})
	}
}

func TestParser_ParseOne_PartialObjects(t *testing.T) {
	dogOrCat := schematest.NewOneOf(
		schematest.New("object", schematest.WithProperty("bark", schematest.New("string")), schematest.WithRequired("bark"), schematest.WithFreeForm(false)),
		schematest.New("object", schematest.WithProperty("meow", schematest.New("string")), schematest.WithRequired("meow"), schematest.WithFreeForm(false)),
	)
	multipleOf := schematest.NewOneOf(
		schematest.New("integer", schematest.WithMultipleOf(5)),
		schematest.New("integer", schematest.WithMultipleOf(3)),
	)

	testcases := []struct {
		name    string
		partial bool
		s       *schema.Schema
		data    any
		err     string
		result  any
	}{
		{
			name:    "several object matches, first wins",
			partial: true,
			s:       dogOrCat,
			data:    map[string]any{},
			result:  map[string]any{},
		},
		{
			name: "strict mode: object matches none because required is missing",
			s:    dogOrCat,
			data: map[string]any{},
			err:  "required properties are missing: meow",
		},
		{
			name:    "no object match is still an error",
			partial: true,
			s:       dogOrCat,
			data:    map[string]any{"bark": 1},
			err:     "/bark: property 'bark' not defined and the schema does not allow additional properties (additionalProperties)",
		},
		{
			name:    "null subschema and object subschema, first wins",
			partial: true,
			s:       schematest.NewOneOf(nil, schematest.New("object")),
			data:    map[string]any{"a": 1},
			result:  map[string]any{"a": 1},
		},
		{
			name:    "object subschema before null subschema",
			partial: true,
			s:       schematest.NewOneOf(schematest.New("object"), nil),
			data:    map[string]any{"a": 1},
			result:  map[string]any{"a": 1},
		},
		{
			name:    "several primitive matches, first wins",
			partial: true,
			s:       multipleOf,
			data:    15,
			result:  int64(15),
		},
		{
			name: "strict mode: several primitive matches",
			s:    multipleOf,
			data: 15,
			err:  "valid against more than one schema: valid schema indexes: 0, 1",
		},
		{
			name:    "no primitive match is still an error",
			partial: true,
			s:       multipleOf,
			data:    7,
			err:     "valid against no schemas",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			p := parser.Parser{Schema: tc.s, ValidateAdditionalProperties: true, PartialObjects: tc.partial}
			v, err := p.Parse(tc.data)
			if tc.err != "" {
				require.Error(t, err)
				require.Contains(t, err.Error(), tc.err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.result, toMap(v))
		})
	}
}

func toMap(v any) any {
	if m, ok := v.(*sortedmap.LinkedHashMap[string, any]); ok {
		return m.ToMap()
	}
	return v
}

func TestParser_OneOfHasTheReasonsOfAllBranches(t *testing.T) {
	testcases := []struct {
		name   string
		schema string
		value  string
		exp    []parser.Violation
	}{
		{
			name:   "scalar",
			schema: `{"oneOf": [{"type": "string"}, {"type": "boolean"}]}`, value: `1`,
			exp: []parser.Violation{{Path: at(""), Keyword: "oneOf", Schema: "#/oneOf", Message: "valid against no schemas", Errors: []parser.Violation{
				{Path: at(""), Keyword: "type", Schema: "#/oneOf/0/type", Message: "invalid type, expected string but got number"},
				{Path: at(""), Keyword: "type", Schema: "#/oneOf/1/type", Message: "invalid type, expected boolean but got number"},
			}}},
		},
		{
			name:   "array",
			schema: `{"oneOf": [{"minItems": 2}, {"maxItems": 0}]}`, value: `[1]`,
			exp: []parser.Violation{{Path: at(""), Keyword: "oneOf", Schema: "#/oneOf", Message: "valid against no schemas", Errors: []parser.Violation{
				{Path: at(""), Keyword: "minItems", Schema: "#/oneOf/0/minItems", Message: "item count 1 is less than minimum count of 2"},
				{Path: at(""), Keyword: "maxItems", Schema: "#/oneOf/1/maxItems", Message: "item count 1 exceeds maximum count of 0"},
			}}},
		},
		{
			name:   "object below a property",
			schema: `{"properties": {"p": {"oneOf": [{"required": ["a"]}, {"required": ["b"]}]}}}`, value: `{"p": {}}`,
			exp: []parser.Violation{{Path: at("/p"), Keyword: "oneOf", Schema: "#/p/oneOf", Message: "valid against no schemas", Errors: []parser.Violation{
				{Path: at("/p"), Keyword: "required", Schema: "#/p/oneOf/0/required", Message: "required properties are missing: a"},
				{Path: at("/p"), Keyword: "required", Schema: "#/p/oneOf/1/required", Message: "required properties are missing: b"},
			}}},
		},
		{
			name:   "more than one schema has no reasons, for a scalar",
			schema: `{"oneOf": [{"type": "integer"}, {"minimum": 1}, {"type": "string"}]}`, value: `2`,
			exp: []parser.Violation{{Path: at(""), Keyword: "oneOf", Schema: "#/oneOf", Message: "valid against more than one schema: valid schema indexes: 0, 1"}},
		},
		{
			name:   "more than one schema has no reasons, for an object",
			schema: `{"oneOf": [{"required": ["x"]}, {}, {}]}`, value: `{}`,
			exp: []parser.Violation{{Path: at(""), Keyword: "oneOf", Schema: "#/oneOf", Message: "valid against more than one schema: valid schema indexes: 1, 2"}},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.exp, violationsOf(t, tc.schema, tc.value))
		})
	}
}

// A branch that leads back to a schema that is already applied to the value is left out, it has no reason.
func TestParser_OneOfSkippedBranchHasNoReason(t *testing.T) {
	for _, data := range []any{1, map[string]any{"b": 1}} {
		var s *schema.Schema
		require.NoError(t, json.Unmarshal([]byte(`{"$defs": {"a": {"oneOf": [{"$ref": "#/$defs/a"}, {"required": ["x"], "type": "object"}]}}, "$ref": "#/$defs/a"}`), &s))
		require.NoError(t, s.Parse(dynamictest.NewConfig(s), &dynamictest.Reader{}))

		_, err := (&parser.Parser{}).ParseWith(data, s)

		var parseErr *parser.Error
		require.True(t, errors.As(err, &parseErr))
		violations := parseErr.Violations()
		require.Len(t, violations, 1)
		require.Len(t, violations[0].Errors, 1, "%v", data)
		require.Equal(t, "#/oneOf/1/", violations[0].Errors[0].Schema[:len("#/oneOf/1/")])
	}
}
