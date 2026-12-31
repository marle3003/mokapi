package parser_test

import (
	"mokapi/config/dynamic/dynamictest"
	"mokapi/schema/json/parser"
	"mokapi/schema/json/schema"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// A const or an enum is checked against the schema it belongs to, without the const itself. If the schema leads
// back to itself through items, properties or additionalProperties, the schema inside has the same const and
// checks it against its schema again, and so on without end. Whether a value is valid is settled by JSON Schema
// (the const or enum has to be equal to the value, and the value has to be valid for the nested schema too), the
// check of the const itself must end.
//
// Each case runs in a process of its own, because a stack overflow ends the whole test binary. The child process
// finds its case by the name, so no name of a case is the end of another one.
func TestParser_ConstAndEnumInACircle(t *testing.T) {
	r := circleRef("S0")
	testcases := []struct {
		name        string
		definitions string
		values      []circleValue
		// circle closes a circle that a file can't have, $ref isn't resolved there
		circle func(s0 *schema.Schema)
	}{
		// const of an array
		{
			name:        "array const with items that lead back",
			definitions: "    S0: {type: array, const: [[]], items: " + r + "}\n",
			// the item would have to be [[]] too
			values: invalid("#/const/items/0/const: value '[]' does not match const '[[]]'", `[[]]`, `[]`),
		},
		// const of an object
		{
			name:        "object const with a property that leads back",
			definitions: "    S0: {type: object, const: {a: {}}, properties: {a: " + r + "}}\n",
			values:      invalid("#/const/a/const: value '{}' does not match const '{a: {}}'", `{"a":{}}`, `{}`),
		},
		{
			name:        "object const with additionalProperties that lead back",
			definitions: "    S0: {type: object, const: {a: {}}, additionalProperties: " + r + "}\n",
			values:      invalid("#/const/additionalProperties/a/const: value '{}' does not match const '{a: {}}'", `{"a":{}}`),
		},
		// const in an entry of anyOf and oneOf
		{
			name:        "anyOf entry with a const and a property that leads back",
			definitions: "    S0: {anyOf: [{properties: {next: " + r + "}, const: {next: {}}}, {maxProperties: 0}]}\n",
			values: values(
				valid(`{}`, `{"next":{}}`),
				invalid("maxProperties", `{"next":1}`, `{"a":1}`),
			),
		},
		{
			name:        "oneOf entry with a const and a property that leads back",
			definitions: "    S0: {oneOf: [{properties: {next: " + r + "}, const: {next: {}}}, {maxProperties: 0}]}\n",
			values: values(
				valid(`{}`, `{"next":{}}`),
				invalid("maxProperties", `{"next":1}`, `{"a":1}`),
			),
		},
		// enum of an array
		{
			name:        "array enum with items that lead back",
			definitions: "    S0: {type: array, enum: [[[]], []], items: " + r + "}\n",
			values: values(
				valid(`[[]]`, `[]`),
				invalid("does not match one in the enumeration [[[]], []]", `[[[]]]`),
				invalid("expected array but got", `[1]`),
			),
		},
		// circle through two schemas
		{
			name: "two arrays with a const that are each other's items",
			definitions: "    S0: {type: array, const: [[]], items: " + circleRef("S1") + "}\n" +
				"    S1: {type: array, const: [[]], items: " + r + "}\n",
			values: invalid("const value does not match schema", `[[]]`, `[]`),
		},
		{
			name: "two objects with a const that lead to each other through a property",
			definitions: "    S0: {type: object, const: {a: {}}, properties: {a: " + circleRef("S1") + "}}\n" +
				"    S1: {type: object, const: {}, properties: {b: " + r + "}}\n",
			values: values(
				valid(`{"a":{}}`),
				invalid("#/const: value '{}' does not match const '{a: {}}'", `{}`),
				invalid("#/a/b/const: value '{}' does not match const '{a: {}}'", `{"a":{"b":{}}}`),
			),
		},
		// keywords without a resolved $ref
		{
			name:        "const with patternProperties that lead back",
			definitions: "    S0: {type: object, const: {a: {}}}\n",
			circle:      func(s0 *schema.Schema) { s0.PatternProperties = map[string]*schema.Schema{"a": s0} },
			values:      invalid("const value does not match schema", `{"a":{}}`),
		},
		{
			name:        "const with prefixItems that lead back",
			definitions: "    S0: {type: array, const: [[]]}\n",
			circle:      func(s0 *schema.Schema) { s0.PrefixItems = []*schema.Schema{s0} },
			values:      invalid("const value does not match schema", `[[]]`),
		},
		{
			name:        "const with contains that leads back",
			definitions: "    S0: {type: array, const: [[]]}\n",
			circle:      func(s0 *schema.Schema) { s0.Contains = s0 },
			values:      invalid("const value does not match schema", `[[]]`),
		},
		// controls that end today
		{
			name:        "control with an empty array const and items that lead back",
			definitions: "    S0: {type: array, const: [], items: " + r + "}\n",
			values: values(
				valid(`[]`),
				invalid("#/const: value '[[]]' does not match const '[]'", `[[]]`),
			),
		},
		{
			name:        "control with an empty object const and a property that leads back",
			definitions: "    S0: {type: object, const: {}, properties: {a: " + r + "}}\n",
			values:      valid(`{}`),
		},
		{
			name:        "control with a const in a schema that is no circle",
			definitions: "    S0: {const: {a: {}}, properties: {a: {const: {}, properties: {b: {default: 1}}}}}\n",
			values:      valid(`{"a":{}}`),
		},
		{
			name:        "control with a const that does not match its own schema",
			definitions: "    S0: {type: string, const: 1}\n",
			values:      invalid("const value does not match schema", `"a"`, `1`),
		},
		// the values of a const or an enum are compared as they are written, a default of the items doesn't matter
		{
			name:        "enum inside a const and items with a default",
			definitions: "    S0: {const: {a: [{}]}, properties: {a: {type: array, enum: [[{}]], items: {properties: {b: {default: 1}}}}}}\n",
			values: values(
				valid(`{"a":[{}]}`),
				invalid("does not match one in the enumeration", `{"a":[]}`),
			),
		},
		{
			name:        "enum in the items of a const that have a default",
			definitions: "    S0: {type: array, const: [[{}]], items: {type: array, enum: [[{}]], items: {properties: {b: {default: 1}}}}}\n",
			values:      valid(`[[{}]]`),
		},
		{
			name:        "enum in the items of an enum that have a default",
			definitions: "    S0: {type: array, enum: [[[{}]]], items: {type: array, enum: [[{}]], items: {properties: {b: {default: 1}}}}}\n",
			values: values(
				valid(`[[{}]]`),
				invalid("does not match one in the enumeration", `[[]]`),
			),
		},
		{
			name:        "enum inside a const that does not have the value",
			definitions: "    S0: {const: {a: [1]}, properties: {a: {type: array, enum: [[2]]}}}\n",
			values:      invalid("#/const/a/enum: value '[1]' does not match one in the enumeration [[2]]", `{"a":[1]}`),
		},
		{
			name:        "const and enum of the same array",
			definitions: "    S0: {type: array, const: [{}], enum: [[{}]], items: {properties: {b: {default: 1}}}}\n",
			values:      valid(`[{}]`),
		},
		// the parent adds the default before the entry of the composition gets the value
		{
			name:        "enum in an allOf inside a const",
			definitions: "    S0: {const: [[{}]], items: {items: {properties: {b: {default: 1}}}, allOf: [{items: {properties: {b: {default: 1}}}, enum: [[{}]]}]}}\n",
			values:      valid(`[[{}]]`),
		},
		{
			name:        "const in an anyOf inside a const",
			definitions: "    S0: {const: {a: {}}, properties: {a: {properties: {b: {default: 1}}, anyOf: [{properties: {b: {default: 1}}, const: {}}]}}}\n",
			values:      valid(`{"a":{}}`),
		},
		{
			name:        "const inside a const that is the default",
			definitions: "    S0: {const: {a: {}}, properties: {a: {const: {b: 1}, properties: {b: {default: 1}}}}}\n",
			values:      valid(`{"a":{}}`, `{"a":{"b":1}}`),
		},
		// no circle, no crash
		{
			name:        "const next to an allOf with a default",
			definitions: "    S0: {const: {}, allOf: [{properties: {a: {default: 1}}}]}\n",
			values:      valid(`{}`),
		},
	}

	names := map[string]bool{}
	for _, tc := range testcases {
		name := strings.ReplaceAll(tc.name, " ", "_")
		for other := range names {
			require.False(t, strings.HasSuffix(other, name) || strings.HasSuffix(name, other),
				"%q and %q: the name of one ends the other, the child process would run both", tc.name, other)
		}
		names[name] = true
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			if !dynamictest.RunInChildProcess(t) {
				return
			}
			s := parseCircleSchemas(t, tc.definitions, "S0")
			if tc.circle != nil {
				tc.circle(s)
			}

			requireValues(t, s, tc.values)
		})
	}
}

// A const that the rest of its schema doesn't allow is reported, also for the value that is the same.
func TestParser_ConstThatItsSchemaDoesNotAllow(t *testing.T) {
	testcases := []struct {
		name       string
		definition string
		value      any
		parser     parser.Parser
	}{
		{name: "allOf", definition: "{type: object, const: {}, allOf: [{required: [a]}]}", value: map[string]any{}},
		{name: "not", definition: "{type: object, const: {}, not: {type: object}}", value: map[string]any{}},
		{name: "oneOf", definition: "{const: a, oneOf: [{type: integer}]}", value: "a"},
		{name: "converted string", definition: "{type: integer, const: '1'}", value: "1", parser: parser.Parser{ConvertStringToNumber: true}},
		{name: "partial object", definition: "{type: object, const: {a: 1}, required: [b]}", value: map[string]any{"a": 1}, parser: parser.Parser{PartialObjects: true}},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			s := parseCircleSchemas(t, "    S0: "+tc.definition+"\n", "S0")

			_, err := tc.parser.ParseWith(tc.value, s)

			require.ErrorContains(t, err, "const value does not match schema")
		})
	}
}

// A map with other keys than strings is compared with a const, too.
func TestParser_ConstWithAMapOfOtherKeys(t *testing.T) {
	s := parseCircleSchemas(t, "    S0: {const: {a: 1}}\n", "S0")

	_, err := (&parser.Parser{}).ParseWith(map[any]any{"a": 1}, s)
	require.NoError(t, err)

	_, err = (&parser.Parser{}).ParseWith(map[any]any{1: 1}, s)
	require.ErrorContains(t, err, "does not match const")
}
