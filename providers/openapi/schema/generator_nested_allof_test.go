package schema_test

import (
	"mokapi/config/dynamic/dynamictest"
	"mokapi/media"
	"mokapi/providers/openapi/schema"
	"mokapi/schema/json/generator"
	"strings"
	"testing"

	"github.com/brianvoe/gofakeit/v7"
	"github.com/stretchr/testify/require"
)

const (
	entity   = "    Entity: {type: object, required: [id], properties: {id: {type: integer}}}\n"
	person   = "    Person: {allOf: [{$ref: '#/not/properties/Entity'}, {type: object, required: [name], properties: {name: {type: string}}}]}\n"
	employee = "    Employee: {allOf: [{$ref: '#/not/properties/Person'}, {type: object, required: [salary], properties: {salary: {type: integer}}}]}\n"
)

// An allOf can have an entry that is an allOf itself, as in a schema that extends a schema that extends a base. The
// value has the required properties of every level and the response is valid for the schema: Mokapi checks it
// before it sends it, and answers with 500 if it isn't.
func TestGenerator_AllOfInAnEntryOfAllOf(t *testing.T) {
	testcases := []struct {
		name        string
		definitions string
		root        string
		required    []string
	}{
		{
			name:        "nested allOf is the first entry",
			definitions: entity + person + employee,
			root:        "Employee",
			required:    []string{"id", "name", "salary"},
		},
		{
			name: "three levels",
			definitions: entity + person + employee +
				"    Manager: {allOf: [{$ref: '#/not/properties/Employee'}, {type: object, required: [reports], properties: {reports: {type: integer}}}]}\n",
			root:     "Manager",
			required: []string{"id", "name", "salary", "reports"},
		},
		{
			name: "two entries share a base",
			definitions: entity + person +
				"    Customer: {allOf: [{$ref: '#/not/properties/Entity'}, {type: object, required: [email], properties: {email: {type: string}}}]}\n" +
				"    Both: {allOf: [{$ref: '#/not/properties/Person'}, {$ref: '#/not/properties/Customer'}]}\n",
			root:     "Both",
			required: []string{"id", "name", "email"},
		},
		{
			name: "property",
			definitions: entity + person + employee +
				"    Order: {type: object, required: [owner], properties: {owner: {$ref: '#/not/properties/Employee'}}}\n",
			root:     "Order",
			required: []string{"owner.id", "owner.name", "owner.salary"},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			s := parseDocument(t, circleDocument(tc.definitions, tc.root)).Sub

			for seed := int64(1); seed <= 10; seed++ {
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

// A circle that leads through a nested allOf ends. An optional property is left out at the circle.
func TestGenerator_AllOfInAnEntryOfAllOf_Circle(t *testing.T) {
	const a = "{$ref: '#/not/properties/A'}"
	const base = "{$ref: '#/not/properties/Base'}"
	const x = "{type: object, required: [x], properties: {x: {type: integer}}}"
	testcases := []struct {
		name        string
		definitions string
		test        func(t *testing.T, v any, err error)
	}{
		{
			name: "nested allOf that leads back through an optional property",
			definitions: "    A: {allOf: [" + base + ", " + x + "]}\n" +
				"    Base: {type: object, properties: {child: {allOf: [" + a + ", {description: x}]}}}\n",
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				requireProperties(t, v, []string{"x"})
			},
		},
		{
			name: "nested allOf that leads back through a required property",
			definitions: "    A: {allOf: [" + base + ", " + x + "]}\n" +
				"    Base: {type: object, required: [child], properties: {child: {allOf: [" + a + ", {description: x}]}}}\n",
			test: func(t *testing.T, v any, err error) {
				require.ErrorContains(t, err, "recursion in object path found but schema does not allow null")
			},
		},
		{
			name: "allOf that refers back to a schema that refers to it",
			definitions: "    A: {allOf: [{$ref: '#/not/properties/B'}, {type: object, required: [a], properties: {a: {type: integer}}}]}\n" +
				"    B: {allOf: [" + a + ", {type: object, required: [b], properties: {b: {type: integer}}}]}\n",
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				requireProperties(t, v, []string{"a", "b"})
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

// requireProperties checks that a value has a property at every path. A segment is the name of a property.
func requireProperties(t *testing.T, v any, paths []string) {
	t.Helper()
	for _, path := range paths {
		current := v
		for _, name := range strings.Split(path, ".") {
			m, ok := current.(map[string]any)
			require.True(t, ok, "%v: %q is not in %v", path, name, current)
			require.Contains(t, m, name, "%v: missing in %v", path, v)
			current = m[name]
		}
	}
}
