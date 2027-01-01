package parser_test

import (
	"encoding/json"
	"errors"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/schema/json/parser"
	"mokapi/schema/json/schema"
	"testing"

	"github.com/stretchr/testify/require"
)

func at(path string) *string { return &path }

func violationsOf(t *testing.T, definition, value string) []parser.Violation {
	var s *schema.Schema
	require.NoError(t, json.Unmarshal([]byte(definition), &s))
	var data any
	require.NoError(t, json.Unmarshal([]byte(value), &data))

	_, err := (&parser.Parser{ValidateAdditionalProperties: true}).ParseWith(data, s)

	var parseErr *parser.Error
	require.True(t, errors.As(err, &parseErr), "no validation error: %v", err)
	return parseErr.Violations()
}

func TestError_Violations(t *testing.T) {
	testcases := []struct {
		name   string
		schema string
		value  string
		exp    []parser.Violation
	}{
		{
			name:   "required points to the object, root is the empty path",
			schema: `{"required": ["a"]}`, value: `{}`,
			exp: []parser.Violation{{Path: at(""), Keyword: "required", Schema: "#/required", Message: "required properties are missing: a"}},
		},
		{
			name:   "required of a nested object",
			schema: `{"properties": {"a": {"required": ["b"]}}}`, value: `{"a": {}}`,
			exp: []parser.Violation{{Path: at("/a"), Keyword: "required", Schema: "#/a/required", Message: "required properties are missing: b"}},
		},
		{
			name:   "dependentRequired points to the object",
			schema: `{"properties": {"o": {"dependentRequired": {"a": ["b"]}}}}`, value: `{"o": {"a": 1}}`,
			exp: []parser.Violation{{Path: at("/o"), Keyword: "dependentRequired", Schema: "#/o/dependentRequired", Message: "dependencies for property 'a' failed: missing required keys: b."}},
		},
		{
			name:   "additionalProperties points to the property, ~ and / are escaped in the path only",
			schema: `{"additionalProperties": false, "properties": {"a": {}}}`, value: `{"x/y~z": 1}`,
			exp: []parser.Violation{{Path: at("/x~1y~0z"), Keyword: "additionalProperties", Schema: "#/additionalProperties", Message: "property 'x/y~z' not defined and the schema does not allow additional properties"}},
		},
		{
			name:   "additionalProperties with a schema",
			schema: `{"additionalProperties": {"type": "string"}}`, value: `{"x/y": 1}`,
			exp: []parser.Violation{{Path: at("/x~1y"), Keyword: "type", Schema: "#/additionalProperties/x/y/type", Message: "invalid type, expected string but got number"}},
		},
		{
			name:   "unevaluatedProperties points to the property",
			schema: `{"unevaluatedProperties": false}`, value: `{"x": 1}`,
			exp: []parser.Violation{{Path: at("/x"), Keyword: "unevaluatedProperties", Schema: "#/unevaluatedProperties", Message: "property x not successfully evaluated and schema does not allow unevaluated properties"}},
		},
		{
			name:   "unevaluatedProperties with a schema",
			schema: `{"unevaluatedProperties": {"type": "string"}}`, value: `{"x": 1}`,
			exp: []parser.Violation{{Path: at("/x"), Keyword: "type", Schema: "#/unevaluatedProperties/type", Message: "invalid type, expected string but got number"}},
		},
		{
			name:   "propertyNames points to the property",
			schema: `{"propertyNames": {"pattern": "^a"}}`, value: `{"x": 1}`,
			exp: []parser.Violation{{Path: at("/x"), Keyword: "pattern", Schema: "#/propertyNames/pattern", Message: "string 'x' does not match regex pattern '^a'"}},
		},
		{
			name:   "a propertyNames message names the property",
			schema: `{"propertyNames": {"not": {"const": "x"}}}`, value: `{"x": 1}`,
			exp: []parser.Violation{{Path: at("/x"), Keyword: "not", Schema: "#/propertyNames/not", Message: "property name 'x': is valid against schema"}},
		},
		{
			name:   "unevaluatedItems points to the item",
			schema: `{"unevaluatedItems": false, "prefixItems": [{}]}`, value: `[1, 2]`,
			exp: []parser.Violation{{Path: at("/1"), Keyword: "unevaluatedItems", Schema: "#/unevaluatedItems", Message: "item at index 1 has not been successfully evaluated and the schema does not allow unevaluated items"}},
		},
		{
			name:   "unevaluatedItems with a schema",
			schema: `{"unevaluatedItems": {"type": "string"}}`, value: `[1]`,
			exp: []parser.Violation{{Path: at("/0"), Keyword: "type", Schema: "#/unevaluatedItems/type", Message: "item at index 0 has not been successfully evaluated and the schema does not allow unevaluated items: invalid type, expected string but got number"}},
		},
		{
			name:   "property of an array item",
			schema: `{"properties": {"items": {"items": {"properties": {"price": {"type": "number"}}}}}}`, value: `{"items": [{}, {}, {"price": "x"}]}`,
			exp: []parser.Violation{{Path: at("/items/2/price"), Keyword: "type", Schema: "#/items/items/2/price/type", Message: "invalid type, expected number but got string"}},
		},
		{
			name:   "prefixItems",
			schema: `{"prefixItems": [{"type": "string"}]}`, value: `[1]`,
			exp: []parser.Violation{{Path: at("/0"), Keyword: "type", Schema: "#/items/0/type", Message: "invalid type, expected string but got number"}},
		},
		{
			name:   "patternProperties points to the property",
			schema: `{"patternProperties": {"^a": {"type": "string"}}}`, value: `{"ab": 1}`,
			exp: []parser.Violation{{Path: at("/ab"), Keyword: "type", Schema: "#/patternProperties/^a/type", Message: "invalid type, expected string but got number"}},
		},
		{
			name:   "invalid regex of patternProperties",
			schema: `{"patternProperties": {"(": {}}}`, value: `{"a": 1}`,
			exp: []parser.Violation{{Path: at(""), Keyword: "patternProperties", Schema: "#/patternProperties/(", Message: `validate string "a" with regex pattern '(' failed: error parsing regex: missing closing )`}},
		},
		{
			name:   "property with an empty name",
			schema: `{"properties": {"": {"type": "string"}}}`, value: `{"": 1}`,
			exp: []parser.Violation{{Path: at("/"), Keyword: "type", Schema: "#/type", Message: "invalid type, expected string but got number"}},
		},
		{
			name:   "schema false has no keyword",
			schema: `{"properties": {"a": false}}`, value: `{"a": 1}`,
			exp: []parser.Violation{{Path: at("/a"), Schema: "#/a/valid", Message: "schema always fails validation"}},
		},
		{
			name:   "dependentSchemas has no segment of its own",
			schema: `{"dependentSchemas": {"a": {"required": ["b"]}}}`, value: `{"a": 1}`,
			exp: []parser.Violation{{Path: at(""), Keyword: "required", Schema: "#/dependentSchemas/a/required", Message: "required properties are missing: b"}},
		},
		{
			name:   "then has no segment of its own",
			schema: `{"if": {"required": ["a"]}, "then": {"properties": {"a": {"type": "string"}}}}`, value: `{"a": 1}`,
			exp: []parser.Violation{{Path: at("/a"), Keyword: "type", Schema: "#/then/a/type", Message: "does not match schema: invalid type, expected string but got number"}},
		},
		{
			name:   "else has no segment of its own",
			schema: `{"if": {"required": ["a"]}, "else": {"required": ["b"]}}`, value: `{}`,
			exp: []parser.Violation{{Path: at(""), Keyword: "required", Schema: "#/else/required", Message: "does not match schema: required properties are missing: b"}},
		},
		{
			name:   "allOf below a property has its nested reasons with paths from the root",
			schema: `{"properties": {"p": {"allOf": [{"properties": {"a/b": {"type": "string"}}}]}}}`, value: `{"p": {"a/b": 1}}`,
			exp: []parser.Violation{{Path: at("/p"), Keyword: "allOf", Schema: "#/p/allOf", Message: "does not match all schema", Errors: []parser.Violation{
				{Path: at("/p/a~1b"), Keyword: "type", Schema: "#/p/allOf/0/a/b/type", Message: "invalid type, expected string but got number"},
			}}},
		},
		{
			name:   "const that does not match its schema",
			schema: `{"properties": {"p": {"const": {"a": 1}, "properties": {"a": {"type": "string"}}}}}`, value: `{"p": {"a": 1}}`,
			exp: []parser.Violation{{Path: at("/p"), Keyword: "const", Schema: "#/p/const", Message: "const value does not match schema", Errors: []parser.Violation{
				{Path: at("/p/a"), Keyword: "type", Schema: "#/p/const/a/type", Message: "invalid type, expected string but got number"},
			}}},
		},
		{
			name:   "a value that is not an array violates type",
			schema: `{"properties": {"a": {"type": "array"}}}`, value: `{"a": "x"}`,
			exp: []parser.Violation{{Path: at("/a"), Keyword: "type", Schema: "#/a", Message: "expected array but got: x"}},
		},
		{
			name:   "a root value that is not an array violates type",
			schema: `{"type": "array"}`, value: `"x"`,
			exp: []parser.Violation{{Path: at(""), Keyword: "type", Schema: "#", Message: "expected array but got: x"}},
		},
		{
			name:   "an item that is not an array violates type",
			schema: `{"items": {"type": "array"}}`, value: `["x"]`,
			exp: []parser.Violation{{Path: at("/0"), Keyword: "type", Schema: "#/items/0", Message: "expected array but got: x"}},
		},
	}

	for _, keyword := range []struct{ name, schema, value, message string }{
		{"type", `{"type": "integer"}`, `"x"`, "invalid type, expected integer but got string"},
		{"enum", `{"enum": [1]}`, `2`, "value '2' does not match one in the enumeration [1]"},
		{"const", `{"const": 1}`, `2`, "value '2' does not match const '1'"},
		{"not", `{"not": {"type": "integer"}}`, `2`, "is valid against schema"},
		{"contains", `{"contains": {"type": "string"}}`, `[1]`, "no items match contains"},
		{"uniqueItems", `{"uniqueItems": true}`, `[1, 1]`, "non-unique array item at index 1"},
		{"minItems", `{"minItems": 2}`, `[1]`, "item count 1 is less than minimum count of 2"},
		{"minProperties", `{"minProperties": 2}`, `{}`, "property count 0 is less than minimum count of 2"},
	} {
		testcases = append(testcases, struct {
			name   string
			schema string
			value  string
			exp    []parser.Violation
		}{
			name:   keyword.name + " points to the value",
			schema: `{"properties": {"v": ` + keyword.schema + `}}`,
			value:  `{"v": ` + keyword.value + `}`,
			exp:    []parser.Violation{{Path: at("/v"), Keyword: keyword.name, Schema: "#/v/" + keyword.name, Message: keyword.message}},
		})
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.exp, violationsOf(t, tc.schema, tc.value))
		})
	}
}

// Keys of the data and of the schema are walked in sorted order, so the first violation stays the same.
func TestError_ViolationsHaveTheSameOrderInEveryRun(t *testing.T) {
	testcases := []struct {
		name   string
		schema string
		value  string
	}{
		{name: "patternProperties of the data", schema: `{"patternProperties": {"^x": {"type": "string"}}}`, value: `{"x5": 1, "x4": 1, "x3": 1, "x2": 1, "x1": 1}`},
		{name: "patternProperties of the schema", schema: `{"patternProperties": {"a": {"type": "string"}, "b": {"type": "boolean"}, "c": {"type": "array"}}}`, value: `{"abc": 1}`},
		{name: "additionalProperties", schema: `{"additionalProperties": {"type": "string"}}`, value: `{"e": 1, "d": 1, "c": 1, "b": 1, "a": 1}`},
		{name: "propertyNames of a free-form object", schema: `{"propertyNames": {"pattern": "^x"}}`, value: `{"e": 1, "d": 1, "c": 1, "b": 1, "a": 1}`},
		{name: "dependentRequired", schema: `{"dependentRequired": {"a": ["x"], "b": ["x"], "c": ["x"], "d": ["x"], "e": ["x"]}}`, value: `{"a": 1, "b": 1, "c": 1, "d": 1, "e": 1}`},
		{name: "dependentSchemas", schema: `{"dependentSchemas": {"a": {"required": ["x"]}, "b": {"required": ["y"]}, "c": {"required": ["z"]}, "d": {"required": ["w"]}}}`, value: `{"a": 1, "b": 1, "c": 1, "d": 1}`},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			first := violationsOf(t, tc.schema, tc.value)
			for range 50 {
				require.Equal(t, first, violationsOf(t, tc.schema, tc.value))
			}
		})
	}
}

func TestError_ViolationsBelowARef(t *testing.T) {
	var s *schema.Schema
	require.NoError(t, json.Unmarshal([]byte(`{"properties": {"a": {"$ref": "#/$defs/s"}}, "$defs": {"s": {"type": "string"}}}`), &s))
	require.NoError(t, s.Parse(dynamictest.NewConfig(s), &dynamictest.Reader{}))

	_, err := (&parser.Parser{}).ParseWith(map[string]any{"a": 1}, s)

	var parseErr *parser.Error
	require.True(t, errors.As(err, &parseErr))
	require.Equal(t, []parser.Violation{{Path: at("/a"), Keyword: "type", Schema: "#/a/type", Message: "invalid type, expected string but got integer"}}, parseErr.Violations())
}

// A struct, e.g. of a script, is validated property by property like a map.
func TestError_ViolationsOfAStruct(t *testing.T) {
	var s *schema.Schema
	require.NoError(t, json.Unmarshal([]byte(`{"properties": {"name": {"type": "string"}}}`), &s))

	_, err := (&parser.Parser{}).ParseWith(struct{ Name int }{Name: 1}, s)

	var parseErr *parser.Error
	require.True(t, errors.As(err, &parseErr))
	require.Equal(t, []parser.Violation{{Path: at("/name"), Keyword: "type", Schema: "#/type", Message: "invalid type, expected string but got integer"}}, parseErr.Violations())
}

func TestError_ViolationsOfATypedMap(t *testing.T) {
	testcases := []struct {
		name   string
		schema string
		exp    parser.Violation
	}{
		{
			name:   "property",
			schema: `{"properties": {"a": {"type": "string"}}}`,
			exp:    parser.Violation{Path: at("/a"), Keyword: "type", Schema: "#/a/type", Message: "invalid type, expected string but got integer"},
		},
		{
			name:   "patternProperties",
			schema: `{"patternProperties": {"^a": {"type": "string"}}}`,
			exp:    parser.Violation{Path: at("/a"), Keyword: "type", Schema: "#/patternProperties/^a/type", Message: "invalid type, expected string but got integer"},
		},
		{
			name:   "value of additionalProperties",
			schema: `{"additionalProperties": {"type": "string"}}`,
			exp:    parser.Violation{Path: at("/a"), Keyword: "type", Schema: "#/additionalProperties/a/type", Message: "invalid type, expected string but got integer"},
		},
		{
			name:   "property that isn't allowed",
			schema: `{"additionalProperties": false}`,
			exp:    parser.Violation{Path: at("/a"), Keyword: "additionalProperties", Schema: "#/additionalProperties", Message: "property 'a' not defined and the schema does not allow additional properties"},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			var s *schema.Schema
			require.NoError(t, json.Unmarshal([]byte(tc.schema), &s))

			_, err := (&parser.Parser{ValidateAdditionalProperties: true}).ParseWith(map[string]int{"a": 1}, s)

			require.Equal(t, []parser.Violation{tc.exp}, parser.ViolationsOf(err))
		})
	}
}

// A caller like the generator finds the violated keyword with errors.As, also if the error has a position.
func TestError_ViolatedKeywordOfAProperty(t *testing.T) {
	var s *schema.Schema
	require.NoError(t, json.Unmarshal([]byte(`{"properties": {"name": {"type": "string"}}}`), &s))

	_, err := (&parser.Parser{}).ParseWith(struct{ Name int }{Name: 1}, s)

	var detail *parser.ErrorDetail
	require.True(t, errors.As(err, &detail))
	require.Equal(t, "type", detail.Field)
}

func TestErrorAt(t *testing.T) {
	var s *schema.Schema
	require.NoError(t, json.Unmarshal([]byte(`{"properties": {"id": {"type": "integer"}}}`), &s))
	_, schemaErr := (&parser.Parser{}).ParseWith(map[string]any{"id": "a"}, s)

	t.Run("puts the part in front of the path", func(t *testing.T) {
		err := parser.ErrorAt(schemaErr, "a/b", "1")

		require.EqualError(t, err, "1 validation error:\n\t- /a~1b/1/id: invalid type, expected integer but got string (type)")
		require.Equal(t, "#/id/type", parser.ViolationsOf(err)[0].Schema)
	})

	t.Run("an error without a position stays as it is", func(t *testing.T) {
		plain := errors.New("invalid json format")

		require.Same(t, plain, parser.ErrorAt(plain, "a"))
	})
}
