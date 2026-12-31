package schema_test

import (
	"encoding/json"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/media"
	"mokapi/providers/openapi/schema"
	"mokapi/schema/json/generator"
	"testing"

	"github.com/brianvoe/gofakeit/v7"
	"github.com/stretchr/testify/require"
)

// inlinePerson is a person with type object next to its allOf, written where it is used.
const inlinePerson = "{type: object, allOf: [{$ref: '#/not/properties/Entity'}, {type: object, required: [name], properties: {name: {type: string}}}]}"

// A schema with type object and an allOf is the form many specs use for a schema that extends another. It has the
// properties of the allOf, and the response is valid for the schema: Mokapi checks it before it sends it. Every value
// is generated for a schema that was never used, because the generator writes random properties of a free-form object
// into the schema, so only the first value shows a wrong result.
func TestGenerator_TypeObjectNextToAllOf(t *testing.T) {
	testcases := []struct {
		name        string
		definitions string
		required    []string
	}{
		{
			name:        "type object at the top",
			definitions: entity + "    Root: " + inlinePerson + "\n",
			required:    []string{"id", "name"},
		},
		{
			name: "type object at the top and nested allOf",
			definitions: entity + person +
				"    Root: {type: object, allOf: [{$ref: '#/not/properties/Person'}, {type: object, required: [salary], properties: {salary: {type: integer}}}]}\n",
			required: []string{"id", "name", "salary"},
		},
		{
			name: "type object on every level",
			definitions: entity +
				"    Person: " + inlinePerson + "\n" +
				"    Root: {type: object, allOf: [{$ref: '#/not/properties/Person'}, {type: object, required: [salary], properties: {salary: {type: integer}}}]}\n",
			required: []string{"id", "name", "salary"},
		},
		{
			name:        "as property",
			definitions: entity + "    Root: {type: object, required: [owner], properties: {owner: " + inlinePerson + "}}\n",
			required:    []string{"owner.id", "owner.name"},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			for seed := int64(1); seed <= 10; seed++ {
				s := parseDocument(t, circleDocument(tc.definitions, "Root")).Sub
				gofakeit.Seed(seed)
				generator.Seed(seed)

				v, err := schema.CreateValue(s)

				require.NoError(t, err)
				requireProperties(t, v, tc.required)
				_, err = s.Marshal(v, media.ParseContentType("application/json"))
				require.NoError(t, err, "value %v", v)
			}
		})
	}
}

// Generating a value doesn't change the schema it is generated for, so a mock answers the same way for every request.
func TestGenerator_AllOfDoesNotChangeTheSchema(t *testing.T) {
	definitions := entity + person + employee +
		"    Root: {type: object, allOf: [{$ref: '#/not/properties/Employee'}, {type: object, required: [dept], properties: {dept: {type: string}}}]}\n"
	s := parseDocument(t, circleDocument(definitions, "Root")).Sub
	before, err := json.Marshal(s)
	require.NoError(t, err)
	for seed := int64(1); seed <= 20; seed++ {
		gofakeit.Seed(seed)
		generator.Seed(seed)
		_, err := schema.CreateValue(s)
		require.NoError(t, err)
	}

	after, err := json.Marshal(s)
	require.NoError(t, err)
	require.JSONEq(t, string(before), string(after))
}

// A circle through a schema with type object and an allOf ends. An optional property is left out at the circle.
// Each case runs in a process of its own, a schema that runs away takes memory fast. The name of a case is not the
// end of another one, because the child process selects its test by the end of the name.
func TestGenerator_TypeObjectNextToAllOf_Circle(t *testing.T) {
	const a = "{$ref: '#/not/properties/A'}"
	const b = "{$ref: '#/not/properties/B'}"
	const base = "{$ref: '#/not/properties/Base'}"
	const base2 = "{$ref: '#/not/properties/Base2'}"
	const x = "{type: object, required: [x], properties: {x: {type: integer}}}"
	const y = "{type: object, required: [y], properties: {y: {type: integer}}}"
	const own = "properties: {p: {type: string}}, "
	testcases := []struct {
		name        string
		definitions string
		test        func(t *testing.T, v any, err error)
	}{
		{
			name: "optional property refers back",
			definitions: "    A: {type: object, allOf: [" + base + ", " + x + "]}\n" +
				"    Base: {type: object, properties: {child: " + a + "}}\n",
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				requireProperties(t, v, []string{"x"})
			},
		},
		{
			name: "required property refers back",
			definitions: "    A: {type: object, allOf: [" + base + ", " + x + "]}\n" +
				"    Base: {type: object, required: [child], properties: {child: " + a + "}}\n",
			test: func(t *testing.T, v any, err error) {
				require.ErrorContains(t, err, "recursion in object path found but schema does not allow null")
			},
		},
		{
			name:        "anyOf refers back",
			definitions: "    A: {type: object, allOf: [" + x + "], anyOf: [{required: [child], properties: {child: " + a + "}}]}\n",
			test: func(t *testing.T, v any, err error) {
				require.ErrorContains(t, err, "recursion in object path found but schema does not allow null")
			},
		},
		{
			name: "oneOf refers back, a leaf ends it",
			definitions: "    A: {type: object, allOf: [" + x + "], oneOf: [{required: [leaf], properties: {leaf: {type: integer}}}," +
				" {required: [left, right], properties: {left: " + a + ", right: " + a + "}}]}\n",
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				requireProperties(t, v, []string{"x", "leaf"})
			},
		},
		{
			name: "two schemas with type object and allOf",
			definitions: "    A: {type: object, allOf: [" + base + ", " + x + "]}\n" +
				"    Base: {type: object, properties: {child: " + b + "}}\n" +
				"    B: {type: object, allOf: [" + base2 + ", " + y + "]}\n" +
				"    Base2: {type: object, properties: {child: " + a + "}}\n",
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				requireProperties(t, v, []string{"x"})
			},
		},
		{
			name: "optional property refers back, with own properties",
			definitions: "    A: {type: object, " + own + "allOf: [" + base + ", " + x + "]}\n" +
				"    Base: {type: object, properties: {child: " + a + "}}\n",
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				requireProperties(t, v, []string{"x"})
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			if !dynamictest.RunInChildProcess(t) {
				return
			}
			s := parseDocument(t, circleDocument(tc.definitions, "A")).Sub
			gofakeit.Seed(1234567)
			generator.Seed(1234567)

			var v any
			var err error
			dynamictest.RequireEnds(t, func() {
				v, err = schema.CreateValue(s)
			})

			tc.test(t, v, err)
		})
	}
}
