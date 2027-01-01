package parser_test

import (
	"encoding/json"
	"mokapi/schema/json/parser"
	"mokapi/schema/json/schema"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// An entry of anyOf, oneOf or allOf is a schema like any other: an object is valid for it only if the type, false, not
// and const of the entry say so.
func TestParser_ObjectForAnEntryOfAComposition(t *testing.T) {
	testcases := []struct {
		name   string
		schema string
		value  string
		// err is part of the error, empty for a valid value
		err string
	}{
		{name: "anyOf: string", schema: `{"anyOf": [{"type": "string"}]}`, value: `{}`, err: "invalid type, expected string but got object"},
		{name: "anyOf: string or null", schema: `{"anyOf": [{"type": ["string", "null"]}]}`, value: `{}`, err: "invalid type"},
		{name: "anyOf: string or object", schema: `{"anyOf": [{"type": ["string", "object"]}]}`, value: `{}`},
		{name: "anyOf: no type", schema: `{"anyOf": [{"minLength": 3}]}`, value: `{}`},
		{name: "anyOf: string and an object that doesn't match", schema: `{"anyOf": [{"type": "string"}, {"type": "object", "required": ["a"]}]}`, value: `{}`, err: "required properties are missing: a"},
		{name: "anyOf: string and an object that matches", schema: `{"anyOf": [{"type": "string"}, {"type": "object", "required": ["a"]}]}`, value: `{"a": 1}`},
		{name: "anyOf: false", schema: `{"anyOf": [false]}`, value: `{}`, err: "schema always fails validation"},
		{name: "anyOf: true", schema: `{"anyOf": [true]}`, value: `{}`},
		{name: "anyOf: not", schema: `{"anyOf": [{"not": {"required": ["a"]}}]}`, value: `{"a": 1}`, err: "is valid against schema"},
		{name: "anyOf: const", schema: `{"anyOf": [{"const": {"a": 1}}]}`, value: `{"a": 2}`, err: "does not match const"},

		{name: "anyOf: const that matches", schema: `{"anyOf": [{"const": {"a": 1}}]}`, value: `{"a": 1}`},
		{name: "anyOf: const with a nested object", schema: `{"anyOf": [{"properties": {"a": {"type": "object"}}, "const": {"a": {"b": [{"c": 1}]}}}]}`, value: `{"a": {"b": [{"c": 1}]}}`},
		{name: "anyOf: const with another nested object", schema: `{"anyOf": [{"properties": {"a": {"type": "object"}}, "const": {"a": {"b": 1}}}]}`, value: `{"a": {"c": 1}}`, err: "does not match const"},
		{name: "anyOf: const with more properties", schema: `{"anyOf": [{"const": {"a": 1, "b": 2}}]}`, value: `{"a": 1}`, err: "does not match const"},
		{name: "anyOf: enum with a nested object", schema: `{"anyOf": [{"properties": {"a": {"type": "object"}}, "enum": [{"a": {"b": 1}}]}]}`, value: `{"a": {"b": 1}}`},
		// a default that one entry adds isn't seen by the next one
		{name: "anyOf: true and an entry with a default", schema: `{"unevaluatedProperties": false, "anyOf": [true, {"properties": {"b": {"default": 1}}}, {"maxProperties": 1, "properties": {"c": {}}}]}`, value: `{"c": 1}`},

		{name: "oneOf: string", schema: `{"oneOf": [{"type": "string"}]}`, value: `{}`, err: "invalid type, expected string but got object"},
		{name: "oneOf: string and object", schema: `{"oneOf": [{"type": "string"}, {"type": "object"}]}`, value: `{"a": 1}`},
		{name: "oneOf: null and object", schema: `{"oneOf": [{"type": "null"}, {"type": "object"}]}`, value: `{}`},
		{name: "oneOf: two objects", schema: `{"oneOf": [{"type": "object"}, {"type": "object"}]}`, value: `{}`, err: "valid against more than one schema"},
		{name: "oneOf: false and object", schema: `{"oneOf": [false, {"type": "object"}]}`, value: `{}`},
		{name: "oneOf: not", schema: `{"oneOf": [{"not": {"required": ["a"]}}, {"required": ["a"]}]}`, value: `{"a": 1}`},

		{name: "allOf: string", schema: `{"allOf": [{"type": "string"}]}`, value: `{}`, err: "invalid type, expected string but got object"},
		{name: "allOf: false", schema: `{"allOf": [false]}`, value: `{}`, err: "schema always fails validation"},
		{name: "allOf: not", schema: `{"allOf": [{"not": {"required": ["a"]}}]}`, value: `{"a": 1}`, err: "is valid against schema"},
		{name: "allOf: const", schema: `{"allOf": [{"const": {"a": 1}}]}`, value: `{"a": 2}`, err: "does not match const"},

		{name: "anyOf in an allOf", schema: `{"allOf": [{"anyOf": [{"type": "string"}]}]}`, value: `{}`, err: "invalid type"},
		{name: "property", schema: `{"properties": {"p": {"oneOf": [{"type": "string"}, {"type": "object"}]}}}`, value: `{"p": {"a": 1}}`},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			var s *schema.Schema
			require.NoError(t, json.Unmarshal([]byte(tc.schema), &s))
			var data any
			require.NoError(t, json.Unmarshal([]byte(tc.value), &data))

			v, err := (&parser.Parser{}).ParseWith(data, s)

			if tc.err != "" {
				require.ErrorContains(t, err, tc.err)
				return
			}
			require.NoError(t, err)
			require.Subset(t, v, data)
		})
	}
}

// An object without the properties of another one is not the same, whatever its number of properties is.
func TestParser_UniqueItemsWithObjects(t *testing.T) {
	testcases := []struct {
		name  string
		value string
		err   string
	}{
		{name: "other property", value: `[{"a": 1}, {"b": 1}]`},
		{name: "fewer properties", value: `[{"a": 1, "b": 1}, {"a": 1}]`},
		{name: "same", value: `[{"a": {"b": 1}}, {"a": {"b": 1}}]`, err: "non-unique array item at index 1"},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			for _, definition := range []string{`{"uniqueItems": true}`, `{"uniqueItems": true, "items": {"type": "object"}}`} {
				var s *schema.Schema
				require.NoError(t, json.Unmarshal([]byte(definition), &s))
				var data any
				require.NoError(t, json.Unmarshal([]byte(tc.value), &data))

				_, err := (&parser.Parser{}).ParseWith(data, s)

				if tc.err != "" {
					require.ErrorContains(t, err, tc.err)
				} else {
					require.NoError(t, err)
				}
			}
		})
	}
}

// A value that isn't an object fails because of its type. not and const of the schema don't get it.
func TestParser_ValueOfAnotherTypeForAnObject(t *testing.T) {
	for _, definition := range []string{
		`{"type": "object", "not": {"required": ["a"]}}`,
		`{"type": "object", "const": {"a": 1}}`,
		`{"anyOf": [{"type": "object", "not": {"required": ["a"]}}]}`,
	} {
		for _, data := range []any{"x", 1.0, true} {
			var s *schema.Schema
			require.NoError(t, json.Unmarshal([]byte(definition), &s))

			_, err := (&parser.Parser{}).ParseWith(data, s)

			require.Error(t, err, "%v for %v", data, definition)
		}
	}
}

// A number in the const is an int if it is read from YAML, the value of a request is a float.
func TestParser_ConstWithANumberFromYaml(t *testing.T) {
	var s *schema.Schema
	require.NoError(t, yaml.Unmarshal([]byte("anyOf: [{const: {a: 1}}]"), &s))

	for _, number := range []any{1, int64(1), 1.0} {
		_, err := (&parser.Parser{}).ParseWith(map[string]any{"a": number}, s)
		require.NoError(t, err, "%T", number)
	}
	for _, other := range []any{2, 1.5, "1", true, nil} {
		_, err := (&parser.Parser{}).ParseWith(map[string]any{"a": other}, s)
		require.Error(t, err, "%T", other)
	}
}

// An entry that doesn't accept the type of a value says so as a reason, next to the reasons of the other entries.
func TestParser_ReasonsOfEntriesOfAnotherKind(t *testing.T) {
	for _, keyword := range []string{"anyOf", "oneOf"} {
		t.Run(keyword, func(t *testing.T) {
			violations := violationsOf(t, `{"`+keyword+`": [false, {"type": "string"}, {"required": ["a"]}]}`, `{}`)

			require.Len(t, violations, 1)
			require.Equal(t, []parser.Violation{
				{Path: at(""), Schema: "#/" + keyword + "/0/valid", Message: "schema always fails validation"},
				{Path: at(""), Keyword: "type", Schema: "#/" + keyword + "/1/type", Message: "invalid type, expected string but got object"},
				{Path: at(""), Keyword: "required", Schema: "#/" + keyword + "/2/required", Message: "required properties are missing: a"},
			}, violations[0].Errors)
		})
	}
}
