package schema_test

import (
	"encoding/json"
	"fmt"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/schema/json/generator"
	"mokapi/schema/json/schema"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// circleDocument is a schema file whose schemas are in "not", so they are parsed when something refers to them.
func circleDocument(schemas string, start string) string {
	return "not:\n  properties:\n" + schemas + "$ref: '#/not/properties/" + start + "'\n"
}

// Every reference of a schema that is part of a circle is complete, not only the first one.
func TestParse_EveryReferenceOfACircleIsComplete(t *testing.T) {
	var requireNode func(t *testing.T, s *schema.Schema, depth int)
	requireNode = func(t *testing.T, s *schema.Schema, depth int) {
		t.Helper()
		if depth == 0 {
			return
		}
		require.NotNil(t, s, "no schema at depth %d", depth)
		require.NotNil(t, s.Properties.Get("id"), "the schema has only its $ref at depth %d", depth)
		requireNode(t, s.Properties.Get("left"), depth-1)
		requireNode(t, s.Properties.Get("right"), depth-1)
	}
	var requirePet func(t *testing.T, s *schema.Schema, depth int)
	requirePet = func(t *testing.T, s *schema.Schema, depth int) {
		t.Helper()
		if depth == 0 {
			return
		}
		require.NotNil(t, s, "no pet at depth %d", depth)
		for _, name := range []string{"owner", "vet"} {
			owner := s.Properties.Get(name)
			require.NotNil(t, owner, "the pet has no %v at depth %d", name, depth)
			require.NotNil(t, owner.Properties.Get("pets"), "the %v has only its $ref at depth %d", name, depth)
			requirePet(t, owner.Properties.Get("pets").Items, depth-1)
		}
	}

	t.Run("a schema with two references to itself", func(t *testing.T) {
		s := parse(t, circleDocument(`    Node: {type: object, properties: {id: {type: string}, left: {$ref: '#/not/properties/Node'}, right: {$ref: '#/not/properties/Node'}}}
`, "Node"))

		requireNode(t, s, 6)
	})

	t.Run("a pet with two references to the owner", func(t *testing.T) {
		s := parse(t, circleDocument(`    Pet: {type: object, properties: {id: {type: string}, owner: {$ref: '#/not/properties/Owner'}, vet: {$ref: '#/not/properties/Owner'}}}
    Owner: {type: object, properties: {id: {type: string}, pets: {type: array, items: {$ref: '#/not/properties/Pet'}}}}
`, "Pet"))

		requirePet(t, s, 5)
	})
}

// A schema that refers to itself has all keywords of its target at every depth.
func TestParse_SelfReferenceKeepsAllKeywords(t *testing.T) {
	t.Run("keywords next to the properties", func(t *testing.T) {
		s := parse(t, circleDocument(`    Node: {type: object, required: [id], minProperties: 1, additionalProperties: {type: string}, anyOf: [{required: [id]}], properties: {id: {type: string}, next: {$ref: '#/not/properties/Node'}}}
`, "Node"))

		for depth := 0; depth < 6; depth++ {
			require.Equal(t, []string{"id"}, s.Required, "depth %d", depth)
			require.NotNil(t, s.AdditionalProperties, "depth %d", depth)
			require.Len(t, s.AnyOf, 1, "depth %d", depth)
			require.NotNil(t, s.MinProperties, "depth %d", depth)
			s = s.Properties.Get("next")
			require.NotNil(t, s, "depth %d", depth)
		}
	})

	t.Run("items that refer to the array", func(t *testing.T) {
		s := parse(t, circleDocument(`    Nested: {type: array, items: {$ref: '#/not/properties/Nested'}}
`, "Nested"))

		for depth := 0; depth < 6; depth++ {
			require.NotNil(t, s, "depth %d", depth)
			require.Equal(t, "array", s.Type.String(), "depth %d", depth)
			s = s.Items
		}
	})
}

// Schemas that lead to each other through allOf, anyOf or oneOf are written as JSON and YAML as far as they go.
// The encoder can overflow the stack, which Go can't recover from, so the test runs in a process of its own.
func TestMarshal_CircleThroughComposition(t *testing.T) {
	if !dynamictest.RunInChildProcess(t) {
		return
	}
	ref := func(name string) string { return "{$ref: '#/not/properties/" + name + "'}" }
	testcases := map[string]string{}
	for _, keyword := range []string{"allOf", "anyOf", "oneOf"} {
		testcases[keyword] = "    A: {type: object, properties: {next: {" + keyword + ": [" + ref("B") + "]}}}\n    B: {type: object, properties: {next: {" + keyword + ": [" + ref("A") + "]}}}\n"
	}
	testcases["property to composition"] = "    A: {type: object, properties: {next: " + ref("B") + "}}\n    B: {type: object, properties: {next: {allOf: [" + ref("A") + "]}}}\n"
	testcases["pattern properties"] = "    A: {type: object, patternProperties: {'^x': " + ref("A") + "}}\n"
	testcases["prefix items"] = "    A: {type: array, prefixItems: [" + ref("A") + "]}\n"
	testcases["not"] = "    A: {type: object, not: " + ref("A") + "}\n"
	testcases["if then else"] = "    A: {type: object, if: " + ref("A") + ", then: " + ref("A") + ", else: " + ref("A") + "}\n"
	testcases["dependent schemas"] = "    A: {type: object, dependentSchemas: {x: " + ref("A") + "}}\n"
	testcases["content schema"] = "    A: {type: string, contentSchema: " + ref("A") + "}\n"

	for name, schemas := range testcases {
		t.Run(name, func(t *testing.T) {
			s := parse(t, circleDocument(schemas, "A"))

			dynamictest.RequireEnds(t, func() {
				b, err := json.Marshal(s)
				require.NoError(t, err)
				require.NotEmpty(t, b)
				y, err := yaml.Marshal(s)
				require.NoError(t, err)
				require.NotEmpty(t, y)
			})
		})
	}
}

// A $dynamicRef leads to the schema of the context that uses it: two schemas that use the same Tree and are
// the node of their own context have each their own child.
func TestParse_DynamicRefOfTwoContexts(t *testing.T) {
	s := parse(t, circleDocument(`    Tree: {type: object, properties: {value: {type: string}, child: {$dynamicRef: '#node'}}}
    A: {$id: 'http://example.com/a', $dynamicAnchor: node, title: a, $ref: '#/not/properties/Tree'}
    B: {$id: 'http://example.com/b', $dynamicAnchor: node, title: b, $ref: '#/not/properties/Tree'}
    Both: {type: object, properties: {a: {$ref: '#/not/properties/A'}, b: {$ref: '#/not/properties/B'}}}
`, "Both"))

	require.Equal(t, "a", s.Properties.Get("a").Properties.Get("child").Title)
	require.Equal(t, "b", s.Properties.Get("b").Properties.Get("child").Title)
}

// A schema is written once on a path, then the circle is named. The same schema in two properties is written in both.
func TestMarshal_CircleIsNamedAtTheFirstRepeatOfASchema(t *testing.T) {
	node := parse(t, circleDocument(`    Node: {type: object, properties: {id: {type: string}, left: {$ref: '#/not/properties/Node'}, right: {$ref: '#/not/properties/Node'}}}
`, "Node")).Sub
	pet := parse(t, circleDocument(`    Pet: {type: object, properties: {id: {type: string}, owner: {$ref: '#/not/properties/Owner'}, vet: {$ref: '#/not/properties/Owner'}}}
    Owner: {type: object, properties: {id: {type: string}, pets: {type: array, items: {$ref: '#/not/properties/Pet'}}}}
`, "Pet")).Sub

	testcases := []struct {
		name string
		s    *schema.Schema
		json string
		yaml string
	}{
		{
			name: "node with left and right",
			s:    node,
			json: `{"type":"object","properties":{"id":{"type":"string"},"left":{"$ref":"#/not/properties/Node","description":"circular reference"},"right":{"$ref":"#/not/properties/Node","description":"circular reference"}}}`,
			yaml: `type: object
properties:
    id:
        type: string
    left:
        $ref: '#/not/properties/Node'
        description: circular reference
    right:
        $ref: '#/not/properties/Node'
        description: circular reference
`,
		},
		{
			name: "pet with owner and vet",
			s:    pet,
			json: `{"type":"object","properties":{"id":{"type":"string"},"owner":{"type":"object","properties":{"id":{"type":"string"},"pets":{"type":"array","items":{"$ref":"#/not/properties/Pet","description":"circular reference"}}}},"vet":{"type":"object","properties":{"id":{"type":"string"},"pets":{"type":"array","items":{"$ref":"#/not/properties/Pet","description":"circular reference"}}}}}}`,
			yaml: `type: object
properties:
    id:
        type: string
    owner:
        type: object
        properties:
            id:
                type: string
            pets:
                type: array
                items:
                    $ref: '#/not/properties/Pet'
                    description: circular reference
    vet:
        type: object
        properties:
            id:
                type: string
            pets:
                type: array
                items:
                    $ref: '#/not/properties/Pet'
                    description: circular reference
`,
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			b, err := json.Marshal(tc.s)
			require.NoError(t, err)
			require.Equal(t, tc.json, string(b))
			y, err := yaml.Marshal(tc.s)
			require.NoError(t, err)
			require.Equal(t, tc.yaml, string(y))
		})
	}
}

func TestMarshal_CircleOfTenSchemasWithTwoLinks(t *testing.T) {
	const size = 10
	schemas := ""
	for i := 0; i < size; i++ {
		schemas += fmt.Sprintf("    S%[1]d: {type: object, properties: {id: {type: string}, l1: {$ref: '#/not/properties/S%[2]d'}, l2: {$ref: '#/not/properties/S%[3]d'}}}\n", i, (i+1)%size, (i+2)%size)
	}
	s := parse(t, circleDocument(schemas, "S0")).Sub

	dynamictest.RequireEnds(t, func() {
		b, err := json.Marshal(s)
		require.NoError(t, err)
		require.Less(t, len(b), 50_000)
		y, err := yaml.Marshal(s)
		require.NoError(t, err)
		require.Less(t, len(y), 150_000)
	})
}

// A schema that extends its target with keywords of its own is not its target: it is written with them, below
// another schema and below the target itself.
func TestMarshal_SchemaThatExtendsItsTarget(t *testing.T) {
	extensions := map[string]string{
		"description": "description: my friend",
		"required":    "required: [badge]",
		"properties":  "properties: {badge: {type: string}}",
	}
	expected := map[string]string{
		"description": `"description":"my friend"`,
		"required":    `"required":["badge"]`,
		"properties":  `"badge":{"type":"string"}`,
	}
	for name, extension := range extensions {
		person := "    Person: {type: object, properties: {name: {type: string}, friend: {$ref: '#/not/properties/Person', " + extension + "}}}\n"
		t.Run("below the target, "+name, func(t *testing.T) {
			b, err := json.Marshal(parse(t, circleDocument(person, "Person")).Sub)
			require.NoError(t, err)
			require.Contains(t, string(b), expected[name])
		})
		t.Run("below another schema, "+name, func(t *testing.T) {
			holder := "    Holder: {type: object, properties: {person: {$ref: '#/not/properties/Person'}}}\n"
			b, err := json.Marshal(parse(t, circleDocument(holder+person, "Holder")).Sub)
			require.NoError(t, err)
			require.Contains(t, string(b), expected[name])
		})
	}
}

func TestMarshal_SameSchemaInTwoProperties(t *testing.T) {
	s := parse(t, circleDocument(`    Address: {type: object, properties: {street: {type: string}}}
    Person: {type: object, properties: {home: {$ref: '#/not/properties/Address'}, work: {$ref: '#/not/properties/Address'}}}
`, "Person")).Sub

	b, err := json.Marshal(s)

	require.NoError(t, err)
	require.Equal(t, 2, strings.Count(string(b), `"street"`))
}

// Lists and maps of schemas are written like every other schema.
func TestMarshal_ListsAndMapsOfSchemas(t *testing.T) {
	source := `
type: object
allOf: [{type: object, properties: {a: {type: string}}}, true]
patternProperties: {'^x': {type: string}, '^y': {anyOf: [{type: integer}, {type: string}]}}
dependentSchemas: {b: {required: [c]}}
`
	s := parse(t, source)

	b, err := json.Marshal(s)
	require.NoError(t, err)
	require.YAMLEq(t, source, string(b))

	b, err = yaml.Marshal(s)
	require.NoError(t, err)
	require.YAMLEq(t, source, string(b))
}

// The generator ends for schemas that lead back to themselves through oneOf or allOf, whichever schema it starts at.
// Without an end the run can't be recovered from, so the test runs in a process of its own.
func TestGenerator_CircleThroughOneOfOrAllOf(t *testing.T) {
	if !dynamictest.RunInChildProcess(t) {
		return
	}
	ref := func(name string) string { return "{$ref: '#/not/properties/" + name + "'}" }
	circle := func(next string) string {
		return "    A: {type: object, properties: {id: {type: string}, next: " + ref("B") + "}}\n" +
			"    B: {type: object, properties: {id: {type: string}, next: " + next + "}}\n" +
			"    C: {type: object, properties: {id: {type: string}}}\n"
	}
	testcases := map[string]struct{ schemas, start string }{
		"oneOf with one entry, from A":      {circle("{oneOf: [" + ref("A") + "]}"), "A"},
		"oneOf with one entry, from B":      {circle("{oneOf: [" + ref("A") + "]}"), "B"},
		"oneOf with two entries, from A":    {circle("{oneOf: [" + ref("A") + ", {type: integer}]}"), "A"},
		"oneOf with two entries, from B":    {circle("{oneOf: [" + ref("A") + ", {type: integer}]}"), "B"},
		"oneOf with two references, from A": {circle("{oneOf: [" + ref("A") + ", " + ref("C") + "]}"), "A"},
		"oneOf with two references, from B": {circle("{oneOf: [" + ref("C") + ", " + ref("A") + "]}"), "B"},
		"oneOf of the schema itself":        {"    M: {type: object, properties: {next: {oneOf: [" + ref("M") + ", {type: string}]}}}\n", "M"},
		"allOf of the schema itself":        {"    M: {type: object, properties: {next: {allOf: [" + ref("M") + ", {type: object}]}}}\n", "M"},
		"allOf over two schemas, from A":    {"    A: {type: object, properties: {next: {allOf: [" + ref("B") + ", {type: object}]}}}\n    B: {type: object, properties: {next: {allOf: [" + ref("A") + ", {type: object}]}}}\n", "A"},
		"allOf and a property, from B":      {circle("{allOf: [" + ref("A") + ", {type: object}]}"), "B"},
	}
	for name, tc := range testcases {
		t.Run(name, func(t *testing.T) {
			s := parse(t, circleDocument(tc.schemas, tc.start)).Sub

			dynamictest.RequireEnds(t, func() {
				// a value or an error, the generator has to come to an end
				_, _ = generator.New(&generator.Request{Schema: s})
			})
		})
	}
}

// A copy of a schema is the same schema for what writes it: a clone, and a schema that other schemas were patched
// into, which is what the dashboard gets for every API.
func TestMarshal_CopiesOfSchemas(t *testing.T) {
	const size = 10
	schemas := ""
	for i := 0; i < size; i++ {
		schemas += fmt.Sprintf("    S%[1]d: {type: object, properties: {id: {type: string}, l1: {$ref: '#/not/properties/S%[2]d'}, l2: {$ref: '#/not/properties/S%[3]d'}}}\n", i, (i+1)%size, (i+2)%size)
	}
	ring := parse(t, circleDocument(schemas, "S0")).Sub
	// the references have keywords of their own, so copies of them are told by the keywords they were read with
	ownSchemas := ""
	for i := 0; i < 6; i++ {
		ownSchemas += fmt.Sprintf("    S%[1]d: {type: object, properties: {id: {type: string}, l1: {$ref: '#/not/properties/S%[2]d', description: one}, l2: {$ref: '#/not/properties/S%[3]d', description: two}}}\n", i, (i+1)%6, (i+2)%6)
	}
	ringWithOwnKeywords := parse(t, circleDocument(ownSchemas, "S0")).Sub
	person := parse(t, circleDocument("    Person: {type: object, properties: {name: {type: string}, friend: {$ref: '#/not/properties/Person', description: my friend}}}\n", "Person")).Sub

	copies := map[string]struct {
		copyOf func(s *schema.Schema) *schema.Schema
		// the schema that is patched into is a schema of its own, so the circle is written once more through it
		factor int
		// same tells that the copy is written as the original
		same bool
	}{
		"clone": {func(s *schema.Schema) *schema.Schema { return s.Clone() }, 1, true},
		"patched into an empty schema": {func(s *schema.Schema) *schema.Schema {
			result := &schema.Schema{}
			result.Patch(s)
			return result
		}, 3, false},
	}
	for name, c := range copies {
		copyOf := c.copyOf
		t.Run("JSON and YAML of "+name, func(t *testing.T) {
			dynamictest.RequireEnds(t, func() {
				b, err := json.Marshal(copyOf(ring))
				require.NoError(t, err)
				require.Less(t, len(b), c.factor*50_000)
				y, err := yaml.Marshal(copyOf(ring))
				require.NoError(t, err)
				require.Less(t, len(y), c.factor*100_000)

				b, err = json.Marshal(copyOf(person))
				require.NoError(t, err)
				require.Contains(t, string(b), `"description":"my friend"`)
				if c.same {
					original, err := json.Marshal(person)
					require.NoError(t, err)
					require.Equal(t, string(original), string(b))
					original, err = json.Marshal(ringWithOwnKeywords)
					require.NoError(t, err)
					b, err = json.Marshal(copyOf(ringWithOwnKeywords))
					require.NoError(t, err)
					require.Equal(t, string(original), string(b))
				}
			})
		})
		t.Run("index of "+name, func(t *testing.T) {
			dynamictest.RequireEnds(t, func() {
				require.Contains(t, schema.NewIndexData(copyOf(ring)).Children, "l1")
				require.Contains(t, schema.NewIndexData(copyOf(person)).Children, "friend")
			})
		})
	}
}

// Schemas that are nested through allOf, anyOf or oneOf and share a base are no circle: the generator creates every
// level, however often the same base is used on the way down.
func TestGenerator_NestedSchemasThatShareABase(t *testing.T) {
	ref := func(name string) string { return "{$ref: '#/not/properties/" + name + "'}" }
	base := "    Base: {type: object, required: [key], properties: {key: {type: integer}}}\n"
	// level returns the schema of a level: the base, and the part that leads to the next level
	level := func(keyword, inline, next string, required bool, inlineFirst bool) string {
		link := ""
		if required {
			link = "required: [" + inline + "], "
		}
		part := "{type: object, " + link + "properties: {" + inline + ": " + ref(next) + "}}"
		if next == "" {
			part = "{type: object, required: [code], properties: {code: {type: integer}}}"
		}
		if inlineFirst {
			return "{" + keyword + ": [" + part + ", " + ref("Base") + "]}"
		}
		return "{" + keyword + ": [" + ref("Base") + ", " + part + "]}"
	}
	nested := func(keyword string, required, inlineFirst bool) string {
		return base +
			"    Order: " + level(keyword, "customer", "Customer", required, inlineFirst) + "\n" +
			"    Customer: " + level(keyword, "address", "Address", required, inlineFirst) + "\n" +
			"    Address: " + level(keyword, "country", "Country", required, inlineFirst) + "\n" +
			"    Country: " + level(keyword, "", "", required, inlineFirst) + "\n"
	}
	// requireLevels expects the key of every level, the code of the last one if it is required
	requireLevels := func(t *testing.T, value any) {
		t.Helper()
		v := value
		for _, name := range []string{"", "customer", "address", "country"} {
			if name != "" {
				m, ok := v.(map[string]any)
				require.True(t, ok, "no %v in %v", name, v)
				v = m[name]
			}
			m, ok := v.(map[string]any)
			require.True(t, ok, "level %q is %v", name, v)
			require.Contains(t, m, "key", "level %q", name)
		}
		require.Contains(t, v, "code")
	}

	type testcase struct {
		name    string
		schemas string
		// levels tells that every level has to be there, which needs the required properties and an allOf
		levels bool
	}
	var testcases []testcase
	for _, keyword := range []string{"allOf", "anyOf", "oneOf"} {
		for _, required := range []bool{true, false} {
			for _, inlineFirst := range []bool{true, false} {
				testcases = append(testcases, testcase{
					name:    fmt.Sprintf("%v, required %v, inline part first %v", keyword, required, inlineFirst),
					schemas: nested(keyword, required, inlineFirst),
					levels:  keyword == "allOf" && required,
				})
			}
		}
	}
	testcases = append(testcases,
		testcase{
			name: "references to the same base and to different ones",
			schemas: base + "    Extra1: {type: object, required: [customer], properties: {customer: " + ref("Customer") + "}}\n" +
				"    Extra2: {type: object, required: [address], properties: {address: " + ref("Address") + "}}\n" +
				"    Extra3: {type: object, required: [country], properties: {country: " + ref("Country") + "}}\n" +
				"    Extra4: {type: object, required: [code], properties: {code: {type: integer}}}\n" +
				"    Order: {allOf: [" + ref("Base") + ", " + ref("Extra1") + "]}\n" +
				"    Customer: {allOf: [" + ref("Base") + ", " + ref("Extra2") + "]}\n" +
				"    Address: {allOf: [" + ref("Base") + ", " + ref("Extra3") + "]}\n" +
				"    Country: {allOf: [" + ref("Base") + ", " + ref("Extra4") + "]}\n",
			levels: true,
		},
		testcase{
			name: "the same allOf with only the base on every level",
			schemas: base + "    Order: {type: object, required: [customer], allOf: [" + ref("Base") + "], properties: {customer: " + ref("Customer") + "}}\n" +
				"    Customer: {type: object, required: [address], allOf: [" + ref("Base") + "], properties: {address: " + ref("Address") + "}}\n" +
				"    Address: {type: object, required: [country], allOf: [" + ref("Base") + "], properties: {country: " + ref("Country") + "}}\n" +
				"    Country: {type: object, required: [code], allOf: [" + ref("Base") + "], properties: {code: {type: integer}}}\n",
			levels: true,
		},
	)

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			s := parse(t, circleDocument(tc.schemas, "Order")).Sub

			dynamictest.RequireEnds(t, func() {
				for i := 0; i < 10; i++ {
					value, err := generator.New(&generator.Request{Schema: s})
					require.NoError(t, err)
					if tc.levels {
						requireLevels(t, value)
					}
				}
			})
		})
	}
}
