package parser_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/schema/json/parser"
	"mokapi/schema/json/schema"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// circleRef is a reference to one of the schemas of a document that parseCircleSchemas reads.
func circleRef(name string) string {
	return "{$ref: '#/not/properties/" + name + "'}"
}

// parseCircleSchemas reads schemas that are defined next to each other and returns the one that is called root.
// Like in the components of an OpenAPI file, the schemas are parsed when something refers to them.
func parseCircleSchemas(t *testing.T, definitions string, root string) *schema.Schema {
	t.Helper()
	var s *schema.Schema
	require.NoError(t, yaml.Unmarshal([]byte("not:\n  properties:\n"+definitions+"$ref: '#/not/properties/"+root+"'\n"), &s))
	require.NoError(t, s.Parse(dynamictest.NewConfig(s), &dynamictest.Reader{}))
	return s.Sub
}

// anyOutcome as the error of a value only checks that validating it ends, the outcome is not settled.
const anyOutcome = "*"

// anyError as the error of a value only checks that the value is invalid.
const anyError = "?"

// circleValue is a value to validate. An empty err means it is valid, otherwise err is part of the message.
type circleValue struct {
	json string
	err  string
}

func valid(values ...string) []circleValue {
	var result []circleValue
	for _, v := range values {
		result = append(result, circleValue{json: v})
	}
	return result
}

func invalid(err string, values ...string) []circleValue {
	if err == "" {
		err = anyError
	}
	var result []circleValue
	for _, v := range values {
		result = append(result, circleValue{json: v, err: err})
	}
	return result
}

func values(lists ...[]circleValue) []circleValue {
	var result []circleValue
	for _, l := range lists {
		result = append(result, l...)
	}
	return result
}

const (
	// idObject is a schema S1 with one property, the entry that gives the circle something to check.
	idObject = "    S1: {type: object, properties: {id: {type: integer}}}\n"
)

// requireValues validates every value against the schema. Each validation has to end.
func requireValues(t *testing.T, s *schema.Schema, list []circleValue) {
	t.Helper()
	for _, tc := range list {
		var data any
		require.NoError(t, json.Unmarshal([]byte(tc.json), &data))

		var err error
		dynamictest.RequireEnds(t, func() {
			_, err = (&parser.Parser{}).ParseWith(data, s)
		})

		switch tc.err {
		case anyOutcome:
		case "":
			require.NoError(t, err, "value %v should be valid", tc.json)
		case anyError:
			require.Error(t, err, "value %v should be invalid", tc.json)
		default:
			require.Error(t, err, "value %v should be invalid", tc.json)
			require.Contains(t, err.Error(), tc.err, "value %v", tc.json)
		}
	}
}

// A schema that leads back to itself through allOf, anyOf, oneOf, not, if, then, else or dependentSchemas applies
// the same schema to the same value again, so nothing gets smaller on the way. This is not a circle through a
// property or items, where the value gets smaller. An entry that leads back to a schema that is already applied to
// the value adds nothing, in allOf it is left out, and in anyOf and oneOf it can't be what makes the value valid.
// The other entries count as usual.
//
// $ref is resolved when the file is read only in allOf, anyOf, oneOf, properties, items, additionalProperties and
// contentSchema. The circles through not, if, then, else and dependentSchemas can't be written in a file, they
// are closed in code (circle).
//
// Each case runs in a process of its own, because a stack overflow ends the whole test binary and a schema that
// grows without end takes memory fast. The child process finds its case by the name, so no name of a case is the
// end of another one.
func TestParser_CircularComposition(t *testing.T) {
	testcases := []struct {
		name        string
		definitions string
		values      []circleValue
		// circle closes a circle that a file can't have. It gets the schema S0.
		circle func(s0 *schema.Schema)
	}{
		// allOf lists itself
		{
			name:        "allOf lists itself as the last entry",
			definitions: idObject + "    S0: {allOf: [" + circleRef("S1") + ", " + circleRef("S0") + "]}\n",
			values: values(
				valid(`{"id":1}`, `{}`),
				invalid("integer", `{"id":"x"}`),
				invalid("", `"x"`, `1`, `[]`),
			),
		},
		{
			name:        "allOf lists itself as the first entry",
			definitions: idObject + "    S0: {allOf: [" + circleRef("S0") + ", " + circleRef("S1") + "]}\n",
			values: values(
				valid(`{"id":1}`, `{}`),
				invalid("integer", `{"id":"x"}`),
				invalid("", `"x"`, `1`, `[]`),
			),
		},
		{
			name:        "allOf lists itself between two entries",
			definitions: idObject + "    S2: {type: object, required: [name], properties: {name: {type: string}}}\n" + "    S0: {allOf: [" + circleRef("S1") + ", " + circleRef("S0") + ", " + circleRef("S2") + "]}\n",
			values: values(
				valid(`{"id":1,"name":"x"}`),
				invalid("integer", `{"id":"x","name":"x"}`),
				invalid("name", `{"id":1}`),
			),
		},
		{
			name:        "allOf lists only itself",
			definitions: "    S0: {allOf: [" + circleRef("S0") + "]}\n",
			values:      valid(`{}`, `{"a":1}`, `"x"`, `1`, `[1]`, `true`, `null`),
		},
		{
			name:        "allOf lists itself twice",
			definitions: idObject + "    S0: {allOf: [" + circleRef("S0") + ", " + circleRef("S1") + ", " + circleRef("S0") + "]}\n",
			values: values(
				valid(`{"id":1}`),
				invalid("integer", `{"id":"x"}`),
			),
		},
		{
			name:        "allOf lists itself through an alias",
			definitions: idObject + "    Alias: " + circleRef("S0") + "\n    S0: {allOf: [" + circleRef("S1") + ", " + circleRef("Alias") + "]}\n",
			values: values(
				valid(`{"id":1}`),
				invalid("integer", `{"id":"x"}`),
			),
		},
		{
			name:        "allOf lists itself and has an own type and properties",
			definitions: "    S0: {type: object, required: [id], properties: {id: {type: integer}}, allOf: [" + circleRef("S0") + "]}\n",
			values: values(
				valid(`{"id":1}`),
				invalid("required", `{}`),
				invalid("integer", `{"id":"x"}`),
			),
		},
		{
			name:        "allOf lists itself and the schema is nullable",
			definitions: "    S0: {type: [object, 'null'], allOf: [" + circleRef("S0") + "]}\n",
			values:      valid(`{}`, `null`),
		},
		{
			name:        "allOf lists itself and has a const",
			definitions: "    S0: {type: integer, const: 1, allOf: [" + circleRef("S0") + "]}\n",
			values: values(
				valid(`1`),
				invalid("const", `2`),
			),
		},
		{
			name: "allOf lists itself and unevaluatedProperties is false",
			definitions: idObject +
				"    S0: {unevaluatedProperties: false, allOf: [" + circleRef("S1") + ", " + circleRef("S0") + "]}\n",
			values: values(
				valid(`{"id":1}`),
				invalid("unevaluatedProperties", `{"id":1,"other":2}`),
			),
		},

		// allOf of schemas that are each other's allOf
		{
			name: "two objects that are each other's allOf",
			definitions: "    S0: {type: object, properties: {id: {type: integer}}, allOf: [" + circleRef("S1") + "]}\n" +
				"    S1: {type: object, required: [name], properties: {name: {type: string}}, allOf: [" + circleRef("S0") + "]}\n",
			values: values(
				valid(`{"id":1,"name":"x"}`),
				invalid("integer", `{"id":"x","name":"x"}`),
				invalid("name", `{"id":1}`),
				invalid("", `"x"`, `1`),
			),
		},
		{
			name: "two schemas without a type that are each other's allOf",
			definitions: "    S0: {allOf: [" + circleRef("S1") + "]}\n" +
				"    S1: {allOf: [" + circleRef("S0") + "]}\n",
			values: valid(`{}`, `{"a":1}`, `"x"`, `1`, `[1]`, `null`),
		},
		{
			name: "two schemas with the same type that are each other's allOf",
			definitions: "    S0: {type: object, allOf: [" + circleRef("S1") + "]}\n" +
				"    S1: {type: object, allOf: [" + circleRef("S0") + "]}\n",
			values: values(
				valid(`{}`, `{"a":1}`),
				invalid("", `"x"`, `1`, `[1]`, `null`),
			),
		},
		{
			name: "three objects in a circle of allOf",
			definitions: "    S0: {type: object, properties: {a: {type: integer}}, allOf: [" + circleRef("S1") + "]}\n" +
				"    S1: {type: object, properties: {b: {type: integer}}, allOf: [" + circleRef("S2") + "]}\n" +
				"    S2: {type: object, required: [c], properties: {c: {type: integer}}, allOf: [" + circleRef("S0") + "]}\n",
			values: values(
				valid(`{"a":1,"b":2,"c":3}`),
				invalid("integer", `{"a":"x","b":2,"c":3}`, `{"a":1,"b":"x","c":3}`),
				invalid("c", `{"a":1,"b":2}`),
			),
		},
		{
			name: "three schemas without a type in a circle of allOf",
			definitions: "    S0: {allOf: [" + circleRef("S1") + "]}\n" +
				"    S1: {allOf: [" + circleRef("S2") + "]}\n" +
				"    S2: {allOf: [" + circleRef("S0") + "]}\n",
			values: valid(`{}`, `"x"`, `1`, `[1]`, `null`),
		},
		{
			name: "a circle of allOf in which one schema has two entries",
			definitions: idObject +
				"    S0: {allOf: [" + circleRef("S1") + ", " + circleRef("S2") + "]}\n" +
				"    S2: {allOf: [" + circleRef("S0") + ", {required: [id]}]}\n",
			values: values(
				valid(`{"id":1}`),
				invalid("integer", `{"id":"x"}`),
				invalid("required", `{}`),
			),
		},
		{
			name: "arrays that are each other's allOf",
			definitions: "    S0: {type: array, minItems: 1, allOf: [" + circleRef("S1") + "]}\n" +
				"    S1: {type: array, items: {type: integer}, allOf: [" + circleRef("S0") + "]}\n",
			values: values(
				valid(`[1]`, `[1,2]`),
				invalid("minItems", `[]`),
				invalid("integer", `["x"]`),
				invalid("", `{}`, `1`),
			),
		},
		{
			name: "strings that are each other's allOf",
			definitions: "    S0: {type: string, minLength: 2, allOf: [" + circleRef("S1") + "]}\n" +
				"    S1: {type: string, maxLength: 3, allOf: [" + circleRef("S0") + "]}\n",
			values: values(
				valid(`"ab"`, `"abc"`),
				invalid("minLength", `"a"`),
				invalid("maxLength", `"abcd"`),
				invalid("", `1`, `{}`),
			),
		},
		{
			name: "integers that are each other's allOf",
			definitions: "    S0: {type: integer, minimum: 1, allOf: [" + circleRef("S1") + "]}\n" +
				"    S1: {type: integer, maximum: 5, allOf: [" + circleRef("S0") + "]}\n",
			values: values(
				valid(`1`, `5`),
				invalid("minimum", `0`),
				invalid("maximum", `6`),
				invalid("", `"x"`, `1.5`),
			),
		},
		{
			name: "null that is each other's allOf",
			definitions: "    S0: {type: 'null', allOf: [" + circleRef("S1") + "]}\n" +
				"    S1: {type: 'null', allOf: [" + circleRef("S0") + "]}\n",
			values: values(
				valid(`null`),
				invalid("", `1`, `{}`),
			),
		},

		// anyOf
		{
			name:        "anyOf lists itself as the first entry",
			definitions: "    S0: {anyOf: [" + circleRef("S0") + ", {type: string}]}\n",
			values: values(
				valid(`"x"`),
				invalid("anyOf", `1`, `[]`, `true`),
			),
		},
		{
			name:        "anyOf lists itself as the last entry",
			definitions: "    S0: {anyOf: [{type: string}, " + circleRef("S0") + "]}\n",
			values: values(
				valid(`"x"`),
				invalid("anyOf", `1`, `[]`, `true`),
			),
		},
		{
			name:        "anyOf lists only itself",
			definitions: "    S0: {anyOf: [" + circleRef("S0") + "]}\n",
			// no branch can make a value valid
			values: invalid("anyOf", `"x"`, `1`, `{}`, `[]`),
		},
		{
			name:        "anyOf lists itself and an object",
			definitions: idObject + "    S0: {anyOf: [" + circleRef("S0") + ", " + circleRef("S1") + "]}\n",
			values: values(
				valid(`{"id":1}`, `{}`),
				invalid("integer", `{"id":"x"}`),
				invalid("anyOf", `"x"`),
			),
		},
		{
			name:        "anyOf lists itself and null",
			definitions: "    S0: {anyOf: [" + circleRef("S0") + ", {type: 'null'}, {type: array}]}\n",
			values: values(
				valid(`null`, `[]`),
				invalid("anyOf", `"x"`),
			),
		},
		{
			name: "two schemas that are each other's anyOf",
			definitions: "    S0: {anyOf: [" + circleRef("S1") + ", {type: string}]}\n" +
				"    S1: {anyOf: [" + circleRef("S0") + ", {type: integer}]}\n",
			values: values(
				valid(`"x"`, `1`),
				invalid("anyOf", `true`, `[]`),
			),
		},
		{
			name: "three schemas in a circle of anyOf for an object",
			definitions: "    S0: {anyOf: [" + circleRef("S1") + ", {type: object, required: [a]}]}\n" +
				"    S1: {anyOf: [" + circleRef("S2") + ", {type: object, required: [b]}]}\n" +
				"    S2: {anyOf: [" + circleRef("S0") + ", {type: object, required: [c]}]}\n",
			values: values(
				valid(`{"a":1}`, `{"b":1}`, `{"c":1}`),
				invalid("anyOf", `{"d":1}`, `"x"`),
			),
		},

		// oneOf
		{
			name:        "oneOf lists itself as the first entry",
			definitions: "    S0: {oneOf: [" + circleRef("S0") + ", {type: string}]}\n",
			values: values(
				valid(`"x"`),
				invalid("oneOf", `1`, `[]`),
			),
		},
		{
			name:        "oneOf lists itself as the last entry",
			definitions: "    S0: {oneOf: [{type: string}, {type: integer}, " + circleRef("S0") + "]}\n",
			values: values(
				valid(`"x"`, `1`),
				invalid("oneOf", `[]`, `true`),
			),
		},
		{
			name: "oneOf lists itself through two aliases",
			definitions: "    Alias: " + circleRef("S0") + "\n    AliasOfAlias: " + circleRef("Alias") + "\n" +
				"    S0: {oneOf: [" + circleRef("AliasOfAlias") + ", {type: string}, " + circleRef("Alias") + "]}\n",
			values: values(
				valid(`"x"`),
				invalid("oneOf", `1`, `[]`),
			),
		},
		{
			name:        "oneOf lists only itself",
			definitions: "    S0: {oneOf: [" + circleRef("S0") + "]}\n",
			// no branch can make a value valid
			values: invalid("/: valid against no schemas (oneOf)", `{}`, `"x"`, `1`),
		},
		{
			name: "two schemas that list only each other in oneOf",
			definitions: "    S0: {oneOf: [" + circleRef("S1") + "]}\n" +
				"    S1: {oneOf: [" + circleRef("S0") + "]}\n",
			values: invalid("valid against no schemas", `{}`, `"x"`),
		},
		{
			name: "a template with a $dynamicRef inside another use of it",
			definitions: "    Wrap: {$defs: {t: {$dynamicAnchor: T, not: true}}, allOf: [{$dynamicRef: '#T'}, {type: string}]}\n" +
				"    Inner: {$id: /inner, $ref: '#/not/properties/Wrap', $defs: {t: {$dynamicAnchor: T, type: integer}}}\n" +
				"    S0: {$id: /outer, $ref: '#/not/properties/Wrap', $defs: {t: {$dynamicAnchor: T, $ref: '#/not/properties/Inner'}}}\n",
			// $dynamicRef takes the outermost use, so Inner leads back to itself and its integer isn't used
			values: values(
				valid(`"x"`),
				invalid("string", `1`),
			),
		},
		{
			name:        "oneOf lists itself and an object",
			definitions: idObject + "    S0: {oneOf: [" + circleRef("S0") + ", " + circleRef("S1") + "]}\n",
			values: values(
				valid(`{"id":1}`),
				invalid("integer", `{"id":"x"}`),
				invalid("oneOf", `"x"`),
			),
		},
		{
			name: "two schemas that are each other's oneOf",
			definitions: "    S0: {oneOf: [" + circleRef("S1") + ", {type: string}]}\n" +
				"    S1: {oneOf: [" + circleRef("S0") + ", {type: integer}]}\n",
			values: values(
				valid(`"x"`, `1`),
				invalid("oneOf", `true`, `[]`),
			),
		},
		{
			name: "two schemas that are each other's oneOf for an object",
			definitions: "    S0: {oneOf: [" + circleRef("S1") + ", {type: object, required: [a]}]}\n" +
				"    S1: {oneOf: [" + circleRef("S0") + ", {type: object, required: [b]}]}\n",
			values: values(
				valid(`{"a":1}`, `{"b":1}`),
				invalid("oneOf", `{"c":1}`, `"x"`),
			),
		},

		// a mix of the keywords
		{
			name: "allOf to anyOf and back",
			definitions: "    S0: {allOf: [" + circleRef("S1") + "]}\n" +
				"    S1: {anyOf: [" + circleRef("S0") + ", {type: string}]}\n",
			values: values(
				valid(`"x"`),
				invalid("anyOf", `1`),
			),
		},
		{
			name: "allOf to oneOf to anyOf and back",
			definitions: "    S0: {allOf: [" + circleRef("S1") + "]}\n" +
				"    S1: {oneOf: [" + circleRef("S2") + ", {type: object, required: [a]}]}\n" +
				"    S2: {anyOf: [" + circleRef("S0") + ", {type: object, required: [b]}]}\n",
			values: values(
				valid(`{"a":1}`, `{"b":1}`),
				invalid("oneOf", `{"c":1}`, `"x"`),
			),
		},
		{
			name:        "a circle through allOf in an entry of an anyOf",
			definitions: "    S0: {anyOf: [{allOf: [" + circleRef("S0") + ", {type: string}]}, {type: integer}]}\n",
			values: values(
				valid(`"x"`, `1`),
				invalid("anyOf", `true`, `[]`),
			),
		},
		{
			name: "a circle through an entry of an allOf that has its own allOf",
			definitions: idObject +
				"    S0: {allOf: [" + circleRef("S1") + ", {allOf: [" + circleRef("S0") + "]}]}\n",
			values: values(
				valid(`{"id":1}`),
				invalid("integer", `{"id":"x"}`),
			),
		},

		// not, if, then, else and dependentSchemas can't have a $ref in a file
		{
			name:        "not leads back to the schema",
			definitions: "    S0: {description: no keyword that checks a value}\n",
			circle:      func(s0 *schema.Schema) { s0.Not = s0 },
			// the outcome is open: JSON Schema doesn't define it, a validator may end with an error
			values: []circleValue{{json: `{}`, err: anyOutcome}, {json: `"x"`, err: anyOutcome}, {json: `1`, err: anyOutcome}},
		},
		{
			name:        "not leads back through an allOf",
			definitions: "    S0: {description: no keyword that checks a value}\n",
			circle: func(s0 *schema.Schema) {
				s0.Not = &schema.Schema{AllOf: []*schema.Schema{s0}}
			},
			values: []circleValue{{json: `{}`, err: anyOutcome}, {json: `"x"`, err: anyOutcome}, {json: `1`, err: anyOutcome}},
		},
		{
			name:        "then leads back to the schema",
			definitions: "    S0: {type: object, required: [id], if: {required: [kind]}}\n",
			circle:      func(s0 *schema.Schema) { s0.Then = s0 },
			values: values(
				valid(`{"id":1}`, `{"id":1,"kind":2}`),
				invalid("required", `{"kind":2}`),
			),
		},
		{
			name:        "else leads back to the schema",
			definitions: "    S0: {type: object, required: [id], if: {required: [kind]}}\n",
			circle:      func(s0 *schema.Schema) { s0.Else = s0 },
			values: values(
				valid(`{"id":1}`, `{"id":1,"kind":2}`),
				invalid("required", `{}`),
			),
		},
		{
			name:        "if leads back to the schema",
			definitions: "    S0: {type: object, required: [id], then: {required: [kind]}}\n",
			circle:      func(s0 *schema.Schema) { s0.If = s0 },
			values: []circleValue{
				{json: `{"id":1}`, err: anyOutcome},
				{json: `{"id":1,"kind":2}`, err: anyOutcome},
				{json: `{}`, err: anyOutcome},
			},
		},
		{
			name:        "dependentSchemas leads back to the schema",
			definitions: "    S0: {type: object, properties: {id: {type: integer}}}\n",
			circle:      func(s0 *schema.Schema) { s0.DependentSchemas = map[string]*schema.Schema{"id": s0} },
			values: values(
				valid(`{}`, `{"id":1}`),
				invalid("integer", `{"id":"x"}`),
			),
		},
		{
			name:        "a dependent schema that has an allOf which leads back",
			definitions: "    S0: {type: object, properties: {id: {type: integer}}}\n",
			circle: func(s0 *schema.Schema) {
				s0.DependentSchemas = map[string]*schema.Schema{"id": {AllOf: []*schema.Schema{s0}}}
			},
			values: values(
				valid(`{}`, `{"id":1}`),
				invalid("integer", `{"id":"x"}`),
			),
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

// nestedNodes is a tree of the given depth. Its deepest node is the value of leaf.
func nestedNodes(depth int, leaf string) string {
	if depth == 0 {
		return leaf
	}
	return fmt.Sprintf(`{"id":1,"child":%v}`, nestedNodes(depth-1, leaf))
}

// Schemas that look like a circle but are none, because the value gets smaller or the schema is applied to
// the same value one after the other and not inside itself. They have to be validated at every depth as before.
func TestParser_CompositionWithoutCircle(t *testing.T) {
	const base = "    Base: {type: object, required: [id], properties: {id: {type: integer}}}\n"
	// Node has a circle through a property, and an allOf that is no circle
	node := base + "    Node: {allOf: [" + circleRef("Base") + ", {properties: {child: " + circleRef("Node") + "}}]}\n"
	testcases := []struct {
		name        string
		definitions string
		root        string
		values      []circleValue
	}{
		{
			name:        "a tree whose allOf entry has the circle through a property",
			definitions: node,
			root:        "Node",
			values: values(
				valid(nestedNodes(1, `{"id":1}`), nestedNodes(30, `{"id":1}`)),
				invalid("integer", nestedNodes(1, `{"id":"x"}`), nestedNodes(30, `{"id":"x"}`)),
				invalid("required", nestedNodes(1, `{}`), nestedNodes(30, `{}`)),
			),
		},
		{
			name:        "a tree that has an allOf and a circle through items",
			root:        "Tree",
			definitions: base + "    Tree: {allOf: [" + circleRef("Base") + "], properties: {children: {type: array, items: " + circleRef("Tree") + "}}}\n",
			values: values(
				valid(`{"id":1,"children":[{"id":2,"children":[{"id":3}]}]}`),
				invalid("integer", `{"id":1,"children":[{"id":2,"children":[{"id":"x"}]}]}`),
			),
		},
		{
			name:        "a schema in an allOf that leads to the other one through a property",
			definitions: base + "    S0: {allOf: [" + circleRef("Base") + ", {properties: {next: " + circleRef("S1") + "}}]}\n    S1: {allOf: [" + circleRef("S0") + "]}\n",
			values: values(
				valid(`{"id":1,"next":{"id":2,"next":{"id":3}}}`),
				invalid("integer", `{"id":1,"next":{"id":2,"next":{"id":"x"}}}`),
			),
		},
		{
			name: "the same schema as two siblings",
			definitions: base + "    Wrapper: {allOf: [" + circleRef("Base") + "]}\n" +
				"    S0: {type: object, properties: {a: " + circleRef("Wrapper") + ", b: " + circleRef("Wrapper") + "}}\n",
			values: values(
				valid(`{"a":{"id":1},"b":{"id":2}}`),
				invalid("integer", `{"a":{"id":1},"b":{"id":"x"}}`, `{"a":{"id":"x"},"b":{"id":1}}`),
			),
		},
		{
			name:        "the same schema twice in an allOf",
			definitions: base + "    S0: {allOf: [" + circleRef("Base") + ", " + circleRef("Base") + "]}\n",
			values: values(
				valid(`{"id":1}`),
				invalid("integer", `{"id":"x"}`),
			),
		},
		{
			name: "a diamond of allOf with a shared base",
			definitions: base + "    Left: {allOf: [" + circleRef("Base") + "]}\n" +
				"    Right: {allOf: [" + circleRef("Base") + ", {properties: {name: {type: string}}}]}\n" +
				"    S0: {allOf: [" + circleRef("Left") + ", " + circleRef("Right") + "]}\n",
			values: values(
				valid(`{"id":1}`, `{"id":1,"name":"x"}`),
				invalid("integer", `{"id":"x"}`),
				invalid("string", `{"id":1,"name":1}`),
				invalid("required", `{}`),
			),
		},
		{
			name: "a diamond of anyOf and oneOf with a shared base",
			definitions: base + "    Left: {anyOf: [" + circleRef("Base") + "]}\n" +
				"    Right: {oneOf: [" + circleRef("Base") + "]}\n" +
				"    S0: {allOf: [" + circleRef("Left") + ", " + circleRef("Right") + "]}\n",
			values: values(
				valid(`{"id":1}`),
				invalid("", `{"id":"x"}`, `{}`),
			),
		},
		{
			name:        "unevaluatedProperties false with an allOf",
			definitions: base + "    S0: {unevaluatedProperties: false, allOf: [" + circleRef("Base") + ", {properties: {name: {type: string}}}]}\n",
			values: values(
				valid(`{"id":1}`, `{"id":1,"name":"x"}`),
				invalid("unevaluatedProperties", `{"id":1,"other":1}`),
			),
		},
		{
			name:        "unevaluatedProperties false in a tree whose entry has the circle through a property",
			root:        "Node",
			definitions: base + "    Node: {unevaluatedProperties: false, allOf: [" + circleRef("Base") + ", {properties: {child: " + circleRef("Node") + "}}]}\n",
			values: values(
				valid(nestedNodes(3, `{"id":1}`)),
				invalid("unevaluatedProperties", `{"id":1,"child":{"id":1,"child":{"id":1,"other":1}}}`),
			),
		},
		{
			name:        "additionalProperties false in an entry of an anyOf",
			definitions: "    S0: {anyOf: [{type: object, additionalProperties: false, properties: {id: {type: integer}}}, {type: object, required: [name]}]}\n",
			values: values(
				valid(`{"id":1}`, `{"name":"x"}`),
				invalid("anyOf", `{"id":1,"other":1}`),
			),
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			root := tc.root
			if root == "" {
				root = "S0"
			}
			s := parseCircleSchemas(t, tc.definitions, root)

			requireValues(t, s, tc.values)
		})
	}
}

// The parser knows which schemas are applied to a value. Goroutines that share a parser don't see each other's.
func TestParser_CircularCompositionWithASharedParser(t *testing.T) {
	if !dynamictest.RunInChildProcess(t) {
		return
	}
	s := parseCircleSchemas(t, idObject+"    S0: {allOf: ["+circleRef("S1")+", "+circleRef("S0")+"]}\n", "S0")
	p := &parser.Parser{Schema: s}

	var wg sync.WaitGroup
	errs := make([]error, 16)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 100 {
				if _, err := p.Parse(map[string]any{"id": i}); err != nil {
					errs[i] = fmt.Errorf("valid value: %w", err)
				}
				if _, err := p.Parse(map[string]any{"id": "x"}); err == nil {
					errs[i] = errors.New("invalid value was accepted")
				}
			}
		}()
	}
	dynamictest.RequireEnds(t, wg.Wait)

	require.NoError(t, errors.Join(errs...))
}

// The error of an entry is reported once, also if the circle leads to the entry again.
func TestParser_ErrorBesideACircularEntry(t *testing.T) {
	if !dynamictest.RunInChildProcess(t) {
		return
	}
	s := parseCircleSchemas(t, idObject+"    S0: {allOf: ["+circleRef("S1")+", "+circleRef("S0")+"]}\n", "S0")

	_, err := (&parser.Parser{}).ParseWith(map[string]any{"id": "x"}, s)

	require.EqualError(t, err, "1 validation error:\n\t- /: does not match all schema (allOf)\n\t\t- /id: invalid type, expected integer but got string (type)")
}

// A property with a $ref to the schema and an entry with a $ref to an alias of it have another target, but they are
// the same schema. The entry is left out at once and not after another round.
func TestParser_CircularCompositionThroughAnAliasBelowAProperty(t *testing.T) {
	for _, keyword := range []string{"allOf", "anyOf", "oneOf"} {
		t.Run(keyword, func(t *testing.T) {
			if !dynamictest.RunInChildProcess(t) {
				return
			}
			s := parseCircleSchemas(t, "    Alias: "+circleRef("S0")+"\n    AliasOfAlias: "+circleRef("Alias")+"\n"+
				"    S0: {"+keyword+": ["+circleRef("AliasOfAlias")+", {type: string}]}\n"+
				"    Root: {type: object, properties: {p: "+circleRef("S0")+"}}\n", "Root")

			requireValues(t, s, values(
				valid(`{"p":"x"}`),
				invalid(keyword, `{"p":1}`),
			))

			_, err := (&parser.Parser{}).ParseWith(map[string]any{"p": 1}, s)
			require.LessOrEqual(t, strings.Count(err.Error(), "expected string"), 1, "the error is reported once: %v", err)
		})
	}
}

// The error of an object names the entry that failed, not the one that is left out.
func TestParser_PathOfTheErrorBesideACircularEntry(t *testing.T) {
	for _, keyword := range []string{"allOf", "anyOf", "oneOf"} {
		t.Run(keyword, func(t *testing.T) {
			if !dynamictest.RunInChildProcess(t) {
				return
			}
			s := parseCircleSchemas(t, idObject+"    S0: {"+keyword+": ["+circleRef("S1")+", "+circleRef("S0")+"]}\n", "S0")

			_, err := (&parser.Parser{}).ParseWith(map[string]any{"id": "x"}, s)

			require.ErrorContains(t, err, "/id: invalid type, expected integer but got string (type)")
		})
	}
}
