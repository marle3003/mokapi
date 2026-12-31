package generator_test

import (
	"mokapi/config/dynamic/dynamictest"
	"mokapi/schema/json/generator"
	"mokapi/schema/json/parser"
	"mokapi/schema/json/schema"
	"strings"
	"testing"

	"github.com/brianvoe/gofakeit/v7"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

const (
	entity   = "    Entity: {type: object, required: [id], properties: {id: {type: integer}}}\n"
	person   = "    Person: {allOf: [{$ref: '#/not/properties/Entity'}, {type: object, required: [name], properties: {name: {type: string}}}]}\n"
	employee = "    Employee: {allOf: [{$ref: '#/not/properties/Person'}, {type: object, required: [salary], properties: {salary: {type: integer}}}]}\n"
)

// parseSchemas reads schemas that are defined next to each other and returns the one that is called root.
func parseSchemas(t *testing.T, definitions string, root string) *schema.Schema {
	t.Helper()
	var s *schema.Schema
	require.NoError(t, yaml.Unmarshal([]byte("not:\n  properties:\n"+definitions+"$ref: '#/not/properties/"+root+"'\n"), &s))
	require.NoError(t, s.Parse(dynamictest.NewConfig(s), &dynamictest.Reader{}))
	return s.Sub
}

// requirePaths checks that a value has a property at every path. A segment "[]" is the first item of an array and
// "*" the first value of an object, the other segments are the names of properties.
func requirePaths(t *testing.T, v any, paths []string) {
	t.Helper()
	for _, path := range paths {
		current := v
		for _, segment := range strings.Split(path, ".") {
			switch m := current.(type) {
			case map[string]any:
				if segment == "*" {
					require.NotEmpty(t, m, "%v: no value at %q", path, segment)
					for _, first := range m {
						current = first
						break
					}
					continue
				}
				require.Contains(t, m, segment, "%v: missing %q in %v", path, segment, v)
				current = m[segment]
			case []any:
				require.NotEmpty(t, m, "%v: no item at %q", path, segment)
				require.Equal(t, "[]", segment, "%v: %v", path, v)
				current = m[0]
			default:
				require.Failf(t, "not a container", "%v: %q is not in %v", path, segment, current)
			}
		}
	}
}

// An allOf can have an entry that is an allOf itself, in any position and at any depth. The value has the
// required properties of every level and is valid for the schema.
func TestGenerator_AllOfInAnEntryOfAllOf(t *testing.T) {
	testcases := []struct {
		name        string
		definitions string
		root        string
		required    []string
	}{
		{
			name:        "flat allOf (control)",
			definitions: entity + person,
			root:        "Person",
			required:    []string{"id", "name"},
		},
		{
			name:        "nested allOf is the first entry",
			definitions: entity + person + employee,
			root:        "Employee",
			required:    []string{"id", "name", "salary"},
		},
		{
			name: "nested allOf is the second entry",
			definitions: entity + person +
				"    Employee: {allOf: [{type: object, required: [salary], properties: {salary: {type: integer}}}, {$ref: '#/not/properties/Person'}]}\n",
			root:     "Employee",
			required: []string{"id", "name", "salary"},
		},
		{
			name: "no entry has a type",
			definitions: "    Entity: {required: [id], properties: {id: {type: integer}}}\n" +
				"    Person: {allOf: [{$ref: '#/not/properties/Entity'}, {required: [name], properties: {name: {type: string}}}]}\n" +
				"    Employee: {allOf: [{$ref: '#/not/properties/Person'}, {required: [salary], properties: {salary: {type: integer}}}]}\n",
			root:     "Employee",
			required: []string{"id", "name", "salary"},
		},
		{
			name: "the nested allOf has type object",
			definitions: entity +
				"    Person: {type: object, allOf: [{$ref: '#/not/properties/Entity'}, {type: object, required: [name], properties: {name: {type: string}}}]}\n" + employee,
			root:     "Employee",
			required: []string{"id", "name", "salary"},
		},
		{
			name: "an entry has properties and an allOf",
			definitions: entity +
				"    Employee: {allOf: [{type: object, required: [salary], properties: {salary: {type: integer}}, allOf: [{$ref: '#/not/properties/Entity'}]}, {type: object, required: [dept], properties: {dept: {type: string}}}]}\n",
			root:     "Employee",
			required: []string{"id", "salary", "dept"},
		},
		{
			name:        "the nested allOf is the only entry",
			definitions: entity + person + "    Employee: {allOf: [{$ref: '#/not/properties/Person'}]}\n",
			root:        "Employee",
			required:    []string{"id", "name"},
		},
		{
			name: "three levels",
			definitions: entity + person + employee +
				"    Manager: {allOf: [{$ref: '#/not/properties/Employee'}, {type: object, required: [reports], properties: {reports: {type: integer}}}]}\n",
			root:     "Manager",
			required: []string{"id", "name", "salary", "reports"},
		},
		{
			name: "three levels, nested allOf is the second entry",
			definitions: entity + person +
				"    Employee: {allOf: [{type: object, required: [salary], properties: {salary: {type: integer}}}, {$ref: '#/not/properties/Person'}]}\n" +
				"    Manager: {allOf: [{type: object, required: [reports], properties: {reports: {type: integer}}}, {$ref: '#/not/properties/Employee'}]}\n",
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
		{
			name: "items",
			definitions: entity + person + employee +
				"    Order: {type: object, required: [owners], properties: {owners: {type: array, minItems: 1, items: {$ref: '#/not/properties/Employee'}}}}\n",
			root:     "Order",
			required: []string{"owners.[].id", "owners.[].name", "owners.[].salary"},
		},
		{
			name: "additionalProperties",
			definitions: entity + person + employee +
				"    Order: {type: object, minProperties: 1, additionalProperties: {$ref: '#/not/properties/Employee'}}\n",
			root:     "Order",
			required: []string{"*.id", "*.name", "*.salary"},
		},
		{
			name: "property that two entries declare, both with an allOf",
			definitions: entity +
				"    Order: {allOf: [{type: object, required: [owner], properties: {owner: {allOf: [{$ref: '#/not/properties/Entity'}, {type: object, required: [name], properties: {name: {type: string}}}]}}}," +
				" {type: object, properties: {owner: {allOf: [{$ref: '#/not/properties/Entity'}, {type: object, required: [email], properties: {email: {type: string}}}]}}}]}\n",
			root:     "Order",
			required: []string{"owner.id", "owner.name", "owner.email"},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			s := parseSchemas(t, tc.definitions, tc.root)

			for seed := int64(1); seed <= 10; seed++ {
				gofakeit.Seed(seed)
				generator.Seed(seed)

				v, err := generator.New(&generator.Request{Schema: s})

				require.NoError(t, err)
				requirePaths(t, v, tc.required)
				_, err = (&parser.Parser{}).ParseWith(v, s)
				require.NoError(t, err, "value %v is not valid for the schema", v)
			}
		})
	}
}

// The properties of an entry that is an allOf are optional like the ones of any other entry. They are left out
// sometimes, but not always.
func TestGenerator_AllOfInAnEntryOfAllOf_OptionalProperties(t *testing.T) {
	s := parseSchemas(t, "    Entity: {type: object, properties: {id: {type: integer}}}\n"+
		"    Person: {allOf: [{$ref: '#/not/properties/Entity'}, {type: object, properties: {name: {type: string}}}]}\n"+
		"    Employee: {allOf: [{$ref: '#/not/properties/Person'}, {type: object, properties: {salary: {type: integer}}}]}\n", "Employee")

	found := map[string]bool{}
	for seed := int64(1); seed <= 30; seed++ {
		gofakeit.Seed(seed)
		generator.Seed(seed)
		v, err := generator.New(&generator.Request{Schema: s})
		require.NoError(t, err)
		for name := range v.(map[string]any) {
			found[name] = true
		}
	}

	require.Equal(t, map[string]bool{"id": true, "name": true, "salary": true}, found)
}

// A circle that leads through a nested allOf ends, as one through a flat allOf does. The generator leaves out an
// optional property at the circle. Where no finite value exists, it says so. A base that two entries share is no
// circle.
//
// A schema that runs away takes memory fast and the goroutine of RequireEnds goes on after its time limit, so each
// case runs in a process of its own. The schemas that form a ring have no type on the schema with the allOf: the
// parser doesn't end for a ring of allOf with a type, which is a separate bug.
func TestGenerator_AllOfInAnEntryOfAllOf_Circle(t *testing.T) {
	const a = "{$ref: '#/not/properties/A'}"
	const base = "{$ref: '#/not/properties/Base'}"
	const x = "{type: object, required: [x], properties: {x: {type: integer}}}"
	testcases := []struct {
		name        string
		root        string
		definitions string
		test        func(t *testing.T, v any, err error)
	}{
		{
			name: "allOf that refers back to a schema that refers to it",
			root: "A",
			definitions: "    A: {allOf: [{$ref: '#/not/properties/B'}, {type: object, required: [a], properties: {a: {type: integer}}}]}\n" +
				"    B: {allOf: [" + a + ", {type: object, required: [b], properties: {b: {type: integer}}}]}\n",
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				requirePaths(t, v, []string{"a", "b"})
			},
		},
		{
			name:        "allOf that has itself as entry",
			root:        "A",
			definitions: "    A: {allOf: [" + a + ", {type: object, required: [a], properties: {a: {type: integer}}}]}\n",
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				requirePaths(t, v, []string{"a"})
			},
		},
		{
			name: "allOf that is nested and leads back through an optional property",
			root: "A",
			definitions: "    A: {allOf: [" + base + ", " + x + "]}\n" +
				"    Base: {type: object, properties: {child: {allOf: [" + a + ", {description: x}]}}}\n",
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				requirePaths(t, v, []string{"x"})
			},
		},
		{
			name: "allOf that is nested and leads back through a required property",
			root: "A",
			definitions: "    A: {allOf: [" + base + ", " + x + "]}\n" +
				"    Base: {type: object, required: [child], properties: {child: {allOf: [" + a + ", {description: x}]}}}\n",
			test: func(t *testing.T, v any, err error) {
				require.ErrorContains(t, err, "recursion in object path found but schema does not allow null")
			},
		},
		{
			name: "allOf that is nested and leads back through items",
			root: "A",
			definitions: "    A: {allOf: [" + base + ", " + x + "]}\n" +
				"    Base: {type: object, properties: {list: {type: array, items: {allOf: [" + a + ", {description: x}]}}}}\n",
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				requirePaths(t, v, []string{"x"})
			},
		},
		{
			name: "two entries share a base and the base is used again further down",
			root: "Both",
			definitions: entity + person +
				"    Customer: {allOf: [{$ref: '#/not/properties/Entity'}, {type: object, required: [email, boss], properties: {email: {type: string}, boss: {$ref: '#/not/properties/Person'}}}]}\n" +
				"    Both: {allOf: [{$ref: '#/not/properties/Person'}, {$ref: '#/not/properties/Customer'}]}\n",
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				requirePaths(t, v, []string{"id", "name", "email", "boss.id", "boss.name"})
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			if !dynamictest.RunInChildProcess(t) {
				return
			}
			s := parseSchemas(t, tc.definitions, tc.root)
			gofakeit.Seed(1234567)
			generator.Seed(1234567)

			var v any
			var err error
			dynamictest.RequireEnds(t, func() {
				v, err = generator.New(&generator.Request{Schema: s})
			})

			tc.test(t, v, err)
		})
	}
}
