package generator_test

import (
	"encoding/json"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/schema/json/generator"
	"mokapi/schema/json/parser"
	"testing"

	"github.com/brianvoe/gofakeit/v7"
	"github.com/stretchr/testify/require"
)

// inlinePerson is the schema of typedPerson written where it is used.
const inlinePerson = "{type: object, allOf: [{$ref: '#/not/properties/Entity'}, {type: object, required: [name], properties: {name: {type: string}}}]}"

// typedPerson is person with type object next to its allOf.
const typedPerson = "    Person: {type: object, allOf: [{$ref: '#/not/properties/Entity'}, {type: object, required: [name], properties: {name: {type: string}}}]}\n"

// A schema with type object and an allOf has the properties of the allOf, as the same schema without the type has.
// The value of a schema that was never used is checked: the generator writes random properties of a free-form object
// into the schema, so only the first value shows a wrong result.
func TestGenerator_TypeObjectNextToAllOf(t *testing.T) {
	testcases := []struct {
		name        string
		definitions string
		root        string
		required    []string
	}{
		{
			name:        "type object at the top",
			definitions: entity + typedPerson,
			root:        "Person",
			required:    []string{"id", "name"},
		},
		{
			name: "type object at the top, the entries have no type",
			definitions: "    Entity: {required: [id], properties: {id: {type: integer}}}\n" +
				"    Person: {type: object, allOf: [{$ref: '#/not/properties/Entity'}, {required: [name], properties: {name: {type: string}}}]}\n",
			root:     "Person",
			required: []string{"id", "name"},
		},
		{
			name: "type object at the top and nested allOf",
			definitions: entity + person +
				"    Employee: {type: object, allOf: [{$ref: '#/not/properties/Person'}, {type: object, required: [salary], properties: {salary: {type: integer}}}]}\n",
			root:     "Employee",
			required: []string{"id", "name", "salary"},
		},
		{
			name: "type object at the top and nested allOf as second entry",
			definitions: entity + person +
				"    Employee: {type: object, allOf: [{type: object, required: [salary], properties: {salary: {type: integer}}}, {$ref: '#/not/properties/Person'}]}\n",
			root:     "Employee",
			required: []string{"id", "name", "salary"},
		},
		{
			name: "type object on the nested entry only",
			definitions: entity + typedPerson +
				"    Employee: {allOf: [{$ref: '#/not/properties/Person'}, {type: object, required: [salary], properties: {salary: {type: integer}}}]}\n",
			root:     "Employee",
			required: []string{"id", "name", "salary"},
		},
		{
			name: "type object on every level",
			definitions: entity + typedPerson +
				"    Employee: {type: object, allOf: [{$ref: '#/not/properties/Person'}, {type: object, required: [salary], properties: {salary: {type: integer}}}]}\n" +
				"    Manager: {type: object, allOf: [{$ref: '#/not/properties/Employee'}, {type: object, required: [reports], properties: {reports: {type: integer}}}]}\n",
			root:     "Manager",
			required: []string{"id", "name", "salary", "reports"},
		},
		{
			name: "type object next to an allOf with one entry",
			definitions: entity +
				"    Person: {type: object, allOf: [{$ref: '#/not/properties/Entity'}]}\n",
			root:     "Person",
			required: []string{"id"},
		},
		{
			name: "as property through $ref",
			definitions: entity + typedPerson +
				"    Order: {type: object, required: [owner], properties: {owner: {$ref: '#/not/properties/Person'}}}\n",
			root:     "Order",
			required: []string{"owner.id", "owner.name"},
		},
		{
			name: "as property",
			definitions: entity +
				"    Order: {type: object, required: [owner], properties: {owner: " + inlinePerson + "}}\n",
			root:     "Order",
			required: []string{"owner.id", "owner.name"},
		},
		{
			name: "as items",
			definitions: entity +
				"    Order: {type: object, required: [owners], properties: {owners: {type: array, minItems: 1, items: " + inlinePerson + "}}}\n",
			root:     "Order",
			required: []string{"owners.[].id", "owners.[].name"},
		},
		{
			name: "as additionalProperties",
			definitions: entity +
				"    Order: {type: object, minProperties: 1, additionalProperties: " + inlinePerson + "}\n",
			root:     "Order",
			required: []string{"*.id", "*.name"},
		},
		{
			name: "own properties next to the allOf (unchanged)",
			definitions: entity +
				"    Person: {type: object, required: [name], properties: {name: {type: string}}, allOf: [{$ref: '#/not/properties/Entity'}]}\n",
			root:     "Person",
			required: []string{"id", "name"},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			for seed := int64(1); seed <= 10; seed++ {
				s := parseSchemas(t, tc.definitions, tc.root)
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

// The optional properties of the allOf are left out sometimes, but not always, and a schema with type object has no
// other property than the ones of its allOf.
func TestGenerator_TypeObjectNextToAllOf_OptionalProperties(t *testing.T) {
	definitions := "    Entity: {type: object, properties: {id: {type: integer}}}\n" +
		"    Person: {type: object, allOf: [{$ref: '#/not/properties/Entity'}, {type: object, properties: {name: {type: string}}}]}\n"

	found := map[string]bool{}
	for seed := int64(1); seed <= 30; seed++ {
		s := parseSchemas(t, definitions, "Person")
		gofakeit.Seed(seed)
		generator.Seed(seed)
		v, err := generator.New(&generator.Request{Schema: s})
		require.NoError(t, err)
		for name := range v.(map[string]any) {
			found[name] = true
		}
	}

	require.Equal(t, map[string]bool{"id": true, "name": true}, found)
}

// Generating a value doesn't change the schema it is generated for.
func TestGenerator_AllOfDoesNotChangeTheSchema(t *testing.T) {
	testcases := []struct {
		name        string
		definitions string
		root        string
	}{
		{name: "type object next to allOf", definitions: entity + typedPerson, root: "Person"},
		{name: "nested allOf", definitions: entity + person + employee, root: "Employee"},
		{
			name: "type object and nested allOf",
			definitions: entity + typedPerson +
				"    Employee: {type: object, allOf: [{$ref: '#/not/properties/Person'}, {type: object, required: [salary], properties: {salary: {type: integer}}}]}\n",
			root: "Employee",
		},
		{
			name: "property that two entries declare, both with an allOf",
			definitions: entity +
				"    Order: {allOf: [{type: object, required: [owner], properties: {owner: {allOf: [{$ref: '#/not/properties/Entity'}, {type: object, required: [name], properties: {name: {type: string}}}]}}}," +
				" {type: object, properties: {owner: {allOf: [{$ref: '#/not/properties/Entity'}, {type: object, required: [email], properties: {email: {type: string}}}]}}}]}\n",
			root: "Order",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			s := parseSchemas(t, tc.definitions, tc.root)
			before, err := json.Marshal(s)
			require.NoError(t, err)
			for seed := int64(1); seed <= 20; seed++ {
				gofakeit.Seed(seed)
				generator.Seed(seed)
				_, err := generator.New(&generator.Request{Schema: s})
				require.NoError(t, err)
			}

			after, err := json.Marshal(s)
			require.NoError(t, err)
			require.JSONEq(t, string(before), string(after))
		})
	}
}

// A circle that leads through a schema with type object and an allOf ends, as one through an allOf without type does.
// The generator leaves out an optional property at the circle. Where the circle is required, no finite value exists
// and it says so. A schema with own properties next to its allOf is resolved another way than one without, so both are
// tried. A ring of allOf entries ends too, but the value isn't validated here: the parser doesn't end for such a ring,
// which is a separate bug.
//
// Each case runs in a process of its own, a schema that runs away takes memory fast. The name of a case must not be the
// end of another one, because the child process selects its test by the end of the name.
func TestGenerator_TypeObjectNextToAllOf_Circle(t *testing.T) {
	const a = "{$ref: '#/not/properties/A'}"
	const b = "{$ref: '#/not/properties/B'}"
	const base = "{$ref: '#/not/properties/Base'}"
	const base2 = "{$ref: '#/not/properties/Base2'}"
	const mid = "{$ref: '#/not/properties/Mid'}"
	const x = "{type: object, required: [x], properties: {x: {type: integer}}}"
	const y = "{type: object, required: [y], properties: {y: {type: integer}}}"
	const own = "properties: {p: {type: string}}, "

	hasX := func(t *testing.T, v any, err error) {
		require.NoError(t, err)
		requirePaths(t, v, []string{"x"})
	}

	testcases := []struct {
		name        string
		definitions string
		test        func(t *testing.T, v any, err error)
	}{
		{
			name: "optional property refers back",
			definitions: "    A: {type: object, allOf: [" + base + ", " + x + "]}\n" +
				"    Base: {type: object, properties: {child: " + a + "}}\n",
			test: hasX,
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
			name: "optional property refers back through an allOf",
			definitions: "    A: {type: object, allOf: [" + base + ", " + x + "]}\n" +
				"    Base: {type: object, properties: {child: {allOf: [" + a + ", {description: x}]}}}\n",
			test: hasX,
		},
		{
			name: "required property refers back through an allOf",
			definitions: "    A: {type: object, allOf: [" + base + ", " + x + "]}\n" +
				"    Base: {type: object, required: [child], properties: {child: {allOf: [" + a + ", {description: x}]}}}\n",
			test: func(t *testing.T, v any, err error) {
				require.ErrorContains(t, err, "recursion in object path found but schema does not allow null")
			},
		},
		{
			name: "items refer back",
			definitions: "    A: {type: object, allOf: [" + base + ", " + x + "]}\n" +
				"    Base: {type: object, properties: {list: {type: array, items: " + a + "}}}\n",
			test: hasX,
		},
		{
			name: "two schemas with type object and allOf",
			definitions: "    A: {type: object, allOf: [" + base + ", " + x + "]}\n" +
				"    Base: {type: object, properties: {child: " + b + "}}\n" +
				"    B: {type: object, allOf: [" + base2 + ", " + y + "]}\n" +
				"    Base2: {type: object, properties: {child: " + a + "}}\n",
			test: hasX,
		},
		{
			name: "nested allOf with type object on every level",
			definitions: "    A: {type: object, allOf: [" + mid + ", " + x + "]}\n" +
				"    Mid: {type: object, allOf: [" + base + ", " + y + "]}\n" +
				"    Base: {type: object, properties: {child: " + a + "}}\n",
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				requirePaths(t, v, []string{"x", "y"})
			},
		},
		{
			name:        "allOf that has itself as entry",
			definitions: "    A: {type: object, allOf: [" + a + ", " + x + "]}\n",
			test:        hasX,
		},
		{
			name: "allOf of two schemas that are entries of each other",
			definitions: "    A: {type: object, allOf: [" + b + ", " + x + "]}\n" +
				"    B: {type: object, allOf: [" + a + ", " + y + "]}\n",
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				requirePaths(t, v, []string{"x", "y"})
			},
		},
		{
			name: "optional property refers back, with own properties",
			definitions: "    A: {type: object, " + own + "allOf: [" + base + ", " + x + "]}\n" +
				"    Base: {type: object, properties: {child: " + a + "}}\n",
			test: hasX,
		},
		{
			name: "required property refers back, with own properties",
			definitions: "    A: {type: object, " + own + "allOf: [" + base + ", " + x + "]}\n" +
				"    Base: {type: object, required: [child], properties: {child: " + a + "}}\n",
			test: func(t *testing.T, v any, err error) {
				require.ErrorContains(t, err, "recursion in object path found but schema does not allow null")
			},
		},
		{
			name: "nested allOf, optional property refers back, with own properties",
			definitions: "    A: {type: object, " + own + "allOf: [" + mid + ", " + x + "]}\n" +
				"    Mid: {type: object, " + own + "allOf: [" + base + ", " + y + "]}\n" +
				"    Base: {type: object, properties: {child: " + a + "}}\n",
			test: hasX,
		},
		{
			name: "two schemas, with own properties",
			definitions: "    A: {type: object, " + own + "allOf: [" + base + ", " + x + "]}\n" +
				"    Base: {type: object, properties: {child: " + b + "}}\n" +
				"    B: {type: object, " + own + "allOf: [" + base2 + ", " + y + "]}\n" +
				"    Base2: {type: object, properties: {child: " + a + "}}\n",
			test: hasX,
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
				requirePaths(t, v, []string{"x", "leaf"})
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			if !dynamictest.RunInChildProcess(t) {
				return
			}
			s := parseSchemas(t, tc.definitions, "A")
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

// An example next to the allOf is still used.
func TestGenerator_TypeObjectNextToAllOf_Example(t *testing.T) {
	s := parseSchemas(t, entity+"    Person: {type: object, examples: [{id: 7, name: Ada}], allOf: [{$ref: '#/not/properties/Entity'}]}\n", "Person")

	v, err := generator.New(&generator.Request{Schema: s})

	require.NoError(t, err)
	require.Equal(t, map[string]any{"id": 7, "name": "Ada"}, v)
}

// The allOf says which properties the object has, but the other keywords next to it still apply.
func TestGenerator_TypeObjectNextToAllOf_OtherKeywords(t *testing.T) {
	const b = "properties: {b: {type: integer}}"
	testcases := []struct {
		name     string
		entry    string
		keywords string
	}{
		{name: "oneOf", entry: "{" + b + "}", keywords: "oneOf: [{required: [cat], properties: {cat: {type: string}}}, {required: [dog], properties: {dog: {type: integer}}}]"},
		{name: "anyOf", entry: "{" + b + "}", keywords: "anyOf: [{required: [cat], properties: {cat: {type: string}}}, {required: [dog], properties: {dog: {type: integer}}}]"},
		{name: "if and then", entry: "{" + b + "}", keywords: "if: {required: [id]}, then: {required: [b], " + b + "}"},
		{name: "fewer minProperties than required ones", entry: "{required: [b], " + b + "}", keywords: "minProperties: 1"},
		{name: "exclusiveMinimum of a nested entry", entry: "{" + b + "}", keywords: "properties: {n: {allOf: [{type: integer, exclusiveMinimum: 3}, {allOf: [{exclusiveMinimum: 5}]}]}}, required: [n]"},
		{name: "dependentRequired", entry: "{" + b + "}", keywords: "dependentRequired: {id: [b]}"},
		{name: "dependentSchemas", entry: "{" + b + "}", keywords: "dependentSchemas: {id: {type: object, required: [b], " + b + "}}"},
		{name: "oneOf and an entry that says nothing", entry: "{}", keywords: "oneOf: [{required: [cat], properties: {cat: {type: string}}}]"},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			definitions := entity +
				"    Person: {type: object, allOf: [{$ref: '#/not/properties/Entity'}, " + tc.entry + "], " + tc.keywords + "}\n" +
				"    Order: {type: object, required: [owner], properties: {owner: {$ref: '#/not/properties/Person'}}}\n"

			for _, root := range []string{"Person", "Order"} {
				for seed := int64(1); seed <= 20; seed++ {
					// the first value of a schema that wasn't used before
					s := parseSchemas(t, definitions, root)
					gofakeit.Seed(seed)
					generator.Seed(seed)

					v, err := generator.New(&generator.Request{Schema: s})

					require.NoError(t, err, root)
					_, err = (&parser.Parser{}).ParseWith(v, s)
					require.NoError(t, err, "%v: value %v is not valid for the schema", root, v)
				}
			}
		})
	}
}

// A circle through then can't come from a file yet, because a $ref in it isn't resolved. It ends too.
func TestGenerator_TypeObjectNextToAllOf_CircleThroughThen(t *testing.T) {
	if !dynamictest.RunInChildProcess(t) {
		return
	}
	s := parseSchemas(t, "    A: {type: object, allOf: [{type: object, required: [x], properties: {x: {type: integer}}}],"+
		" if: {required: [x]}, then: {required: [child], properties: {child: {}}}}\n", "A")
	s.Then.Properties.Set("child", s)

	var err error
	dynamictest.RequireEnds(t, func() {
		_, err = generator.New(&generator.Request{Schema: s})
	})

	require.ErrorContains(t, err, "recursion in object path found but schema does not allow null")
}

// minProperties says less than required, that is no contradiction.
func TestGenerator_FewerMinPropertiesThanRequired(t *testing.T) {
	s := parseSchemas(t, "    A: {type: object, minProperties: 1, required: [a, b], properties: {a: {type: integer}, b: {type: integer}}}\n", "A")

	v, err := generator.New(&generator.Request{Schema: s})

	require.NoError(t, err)
	requirePaths(t, v, []string{"a", "b"})
}
