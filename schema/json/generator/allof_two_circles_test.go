package generator_test

import (
	"fmt"
	"maps"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/schema/json/generator"
	"mokapi/schema/json/parser"
	"mokapi/schema/json/schema"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/brianvoe/gofakeit/v7"
	"github.com/stretchr/testify/require"
)

// ref is a reference to one of the schemas of a document that parseSchemas reads.
func ref(name string) string {
	return "{$ref: '#/not/properties/" + name + "'}"
}

// shapeOf describes how a schema is built, down to a depth. Parsed schemas have circles, so the walk has to stop.
// It is used to see that generating doesn't change a schema (json.Marshal doesn't end for a circle).
func shapeOf(s *schema.Schema, depth int) string {
	if s == nil {
		return "nil"
	}
	if depth == 0 {
		return "..."
	}
	var parts []string
	parts = append(parts, fmt.Sprintf("type=%v required=%v", s.Type, s.Required))
	if s.Properties != nil {
		for it := s.Properties.Iter(); it.Next(); {
			parts = append(parts, "prop "+it.Key()+"="+shapeOf(it.Value(), depth-1))
		}
	}
	var patterns []string
	for k, v := range s.PatternProperties {
		patterns = append(patterns, "pattern "+k+"="+shapeOf(v, depth-1))
	}
	sort.Strings(patterns)
	parts = append(parts, patterns...)
	parts = append(parts, "items="+shapeOf(s.Items, depth-1), "unevaluatedItems="+shapeOf(s.UnevaluatedItems, depth-1),
		"contains="+shapeOf(s.Contains, depth-1), "additionalProperties="+shapeOf(s.AdditionalProperties, depth-1))
	for _, p := range s.PrefixItems {
		parts = append(parts, "prefix="+shapeOf(p, depth-1))
	}
	for _, a := range s.AllOf {
		parts = append(parts, "allOf="+shapeOf(a, depth-1))
	}
	return "{" + strings.Join(parts, "; ") + "}"
}

func requireMapValue(t *testing.T, v any) map[string]any {
	t.Helper()
	m, ok := v.(map[string]any)
	require.True(t, ok, "%v is not an object", v)
	return m
}

// requireChildIsAnObject is what a single recursive schema gives today: the first level of an optional recursive
// property is there and the level below it is cut.
func requireChildIsAnObject(t *testing.T, v any, err error) {
	t.Helper()
	require.NoError(t, err)
	child, ok := requireMapValue(t, v)["child"]
	require.True(t, ok, "no first level of the recursive property in %v", v)
	requireMapValue(t, child)
}

func requireRecursionError(t *testing.T, _ any, err error) {
	t.Helper()
	require.ErrorContains(t, err, "recursion in object path found but schema does not allow null")
}

func requireNoError(t *testing.T, _ any, err error) {
	t.Helper()
	require.NoError(t, err)
}

// A schema A is the allOf of two schemas that each lead back to themselves, as a schema that extends two base schemas
// that are both trees. Neither of them leads to the other, so no allOf is in the circle. The generator has to end,
// like it does for one such schema.
//
// Each case runs in a process of its own, because a stack overflow ends the whole test binary and a schema that runs
// away takes memory fast. The names of the cases aren't the end of one another, the child process finds its case by it.
func TestGenerator_AllOfOfTwoCircles(t *testing.T) {
	const (
		node     = "type: object, properties: {child: "
		leaf1    = "    Leaf1: {type: object, required: [l1], properties: {l1: {type: integer}}}\n"
		leaf2    = "    Leaf2: {type: object, required: [l2], properties: {l2: {type: integer}}}\n"
		notValid = true
	)
	testcases := []struct {
		name        string
		definitions string
		test        func(t *testing.T, v any, err error)
		// unchecked is for a value that is not valid for the schema for a reason of its own (contains and
		// unevaluatedItems of a single schema, additionalProperties of an allOf)
		unchecked bool
		// circle closes a circle that a file can't have: it is called for every entry of A
		circle func(entry *schema.Schema)
	}{
		{
			name: "optional property",
			definitions: "    B: {" + node + ref("B") + "}}\n" +
				"    C: {" + node + ref("C") + "}}\n" +
				"    A: {allOf: [" + ref("B") + ", " + ref("C") + "]}\n",
			test: requireChildIsAnObject,
		},
		{
			name: "array that has itself as items",
			definitions: "    B: {type: array, items: " + ref("B") + "}\n" +
				"    C: {type: array, items: " + ref("C") + "}\n" +
				"    A: {allOf: [" + ref("B") + ", " + ref("C") + "]}\n",
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.IsType(t, []any{}, v)
			},
		},
		{
			name: "optional property with array of itself",
			definitions: "    B: {type: object, properties: {list: {type: array, items: " + ref("B") + "}}}\n" +
				"    C: {type: object, properties: {list: {type: array, items: " + ref("C") + "}}}\n" +
				"    A: {allOf: [" + ref("B") + ", " + ref("C") + "]}\n",
			test: requireNoError,
		},
		{
			name: "property and items in the same schemas",
			definitions: "    B: {type: object, properties: {child: " + ref("B") + ", list: {type: array, items: " + ref("B") + "}}}\n" +
				"    C: {type: object, properties: {child: " + ref("C") + ", list: {type: array, items: " + ref("C") + "}}}\n" +
				"    A: {allOf: [" + ref("B") + ", " + ref("C") + "]}\n",
			test: requireChildIsAnObject,
		},
		{
			name: "additionalProperties",
			definitions: "    B: {type: object, additionalProperties: " + ref("B") + "}\n" +
				"    C: {type: object, additionalProperties: " + ref("C") + "}\n" +
				"    A: {allOf: [" + ref("B") + ", " + ref("C") + "]}\n",
			// a single schema B gives the recursion error for it, so only the end is certain. The merge leaves out
			// additionalProperties, so the value has properties that B doesn't allow, with or without a circle.
			test:      func(t *testing.T, v any, err error) {},
			unchecked: notValid,
		},
		// $ref in patternProperties, unevaluatedItems and contains isn't resolved when a file is parsed, so the
		// circle is closed after parsing, on the entries of A.
		{
			name: "patternProperties",
			definitions: "    B: {type: object, patternProperties: {'^x': {}}}\n" +
				"    C: {type: object, patternProperties: {'^x': {}}}\n" +
				"    A: {allOf: [" + ref("B") + ", " + ref("C") + "]}\n",
			circle: func(e *schema.Schema) { e.PatternProperties["^x"] = e },
			// a single schema B gives this error for it too
			test: requireRecursionError,
		},
		{
			name: "unevaluatedItems",
			definitions: "    B: {type: array, unevaluatedItems: {}}\n" +
				"    C: {type: array, unevaluatedItems: {}}\n" +
				"    A: {allOf: [" + ref("B") + ", " + ref("C") + "]}\n",
			circle:    func(e *schema.Schema) { e.UnevaluatedItems = e },
			test:      requireNoError,
			unchecked: notValid,
		},
		{
			name: "contains",
			definitions: "    B: {type: array, contains: {}}\n" +
				"    C: {type: array, contains: {}}\n" +
				"    A: {allOf: [" + ref("B") + ", " + ref("C") + "]}\n",
			circle:    func(e *schema.Schema) { e.Contains = e },
			test:      requireNoError,
			unchecked: notValid,
		},
		{
			name: "only the first side is a circle",
			definitions: "    B: {" + node + ref("B") + "}}\n" +
				"    C: {type: object, properties: {child: {type: object, properties: {x: {type: integer}}}}}\n" +
				"    A: {allOf: [" + ref("B") + ", " + ref("C") + "]}\n",
			test: requireChildIsAnObject,
		},
		{
			name: "only the second side is a circle",
			definitions: "    B: {type: object, properties: {child: {type: object, properties: {x: {type: integer}}}}}\n" +
				"    C: {" + node + ref("C") + "}}\n" +
				"    A: {allOf: [" + ref("B") + ", " + ref("C") + "]}\n",
			test: requireChildIsAnObject,
		},
		{
			name: "circles of different length",
			definitions: "    B: {" + node + ref("B1") + "}}\n" +
				"    B1: {" + node + ref("B") + "}}\n" +
				"    C: {" + node + ref("C") + "}}\n" +
				"    A: {allOf: [" + ref("B") + ", " + ref("C") + "]}\n",
			test: requireChildIsAnObject,
		},
		{
			name: "circles of three and of two",
			definitions: "    B: {" + node + ref("B1") + "}}\n" +
				"    B1: {" + node + ref("B2") + "}}\n" +
				"    B2: {" + node + ref("B") + "}}\n" +
				"    C: {" + node + ref("C1") + "}}\n" +
				"    C1: {" + node + ref("C") + "}}\n" +
				"    A: {allOf: [" + ref("B") + ", " + ref("C") + "]}\n",
			test: requireChildIsAnObject,
		},
		{
			name: "items of one level and items of two levels",
			definitions: "    B: {type: array, items: " + ref("B") + "}\n" +
				"    C: {type: array, items: {type: array, items: " + ref("C") + "}}\n" +
				"    A: {allOf: [" + ref("B") + ", " + ref("C") + "]}\n",
			test: requireNoError,
		},
		{
			name: "a property that is an object on one side and items of an array on the other",
			definitions: "    B: {properties: {child: " + ref("B") + "}}\n" +
				"    C: {properties: {child: {items: " + ref("C") + "}}}\n" +
				"    A: {allOf: [" + ref("B") + ", " + ref("C") + "]}\n",
			test: requireNoError,
		},
		{
			name: "a chain of two properties on one side",
			definitions: "    B: {" + node + ref("B") + "}}\n" +
				"    C: {type: object, properties: {child: {type: object, properties: {child: " + ref("C") + "}}}}\n" +
				"    A: {allOf: [" + ref("B") + ", " + ref("C") + "]}\n",
			test: requireChildIsAnObject,
		},
		{
			name: "the same schema on both sides",
			definitions: "    B: {" + node + ref("B") + "}}\n" +
				"    A: {allOf: [" + ref("B") + ", " + ref("B") + "]}\n",
			test: requireChildIsAnObject,
		},
		{
			name: "the same schema on both sides through an alias",
			definitions: "    B: {" + node + ref("B") + "}}\n" +
				"    Alias: " + ref("B") + "\n" +
				"    A: {allOf: [" + ref("B") + ", " + ref("Alias") + "]}\n",
			test: requireChildIsAnObject,
		},
		{
			name: "two schemas with the same text",
			definitions: "    B: {" + node + ref("B") + "}}\n" +
				"    Copy: {" + node + ref("Copy") + "}}\n" +
				"    A: {allOf: [" + ref("B") + ", " + ref("Copy") + "]}\n",
			test: requireChildIsAnObject,
		},
		{
			name: "three entries",
			definitions: "    B: {" + node + ref("B") + "}}\n" +
				"    C: {" + node + ref("C") + "}}\n" +
				"    D: {" + node + ref("D") + "}}\n" +
				"    A: {allOf: [" + ref("B") + ", " + ref("C") + ", " + ref("D") + "]}\n",
			test: requireChildIsAnObject,
		},
		{
			name: "the two sides refer to each other",
			definitions: "    B: {" + node + ref("C") + "}}\n" +
				"    C: {" + node + ref("B") + "}}\n" +
				"    A: {allOf: [" + ref("B") + ", " + ref("C") + "]}\n",
			test: requireChildIsAnObject,
		},
		{
			name: "required property on both sides",
			definitions: "    B: {type: object, required: [child], properties: {child: " + ref("B") + "}}\n" +
				"    C: {type: object, required: [child], properties: {child: " + ref("C") + "}}\n" +
				"    A: {allOf: [" + ref("B") + ", " + ref("C") + "]}\n",
			test: requireRecursionError,
		},
		{
			name: "required property on one side",
			definitions: "    B: {type: object, required: [child], properties: {child: " + ref("B") + "}}\n" +
				"    C: {" + node + ref("C") + "}}\n" +
				"    A: {allOf: [" + ref("B") + ", " + ref("C") + "]}\n",
			test: requireRecursionError,
		},
		{
			name: "required list of itself",
			definitions: "    B: {type: object, required: [list], properties: {list: {type: array, minItems: 1, items: " + ref("B") + "}}}\n" +
				"    C: {type: object, required: [list], properties: {list: {type: array, minItems: 1, items: " + ref("C") + "}}}\n" +
				"    A: {allOf: [" + ref("B") + ", " + ref("C") + "]}\n",
			test: requireRecursionError,
		},
		{
			name: "nullable required property",
			definitions: "    B: {type: [object, 'null'], required: [child], properties: {child: " + ref("B") + "}}\n" +
				"    C: {type: [object, 'null'], required: [child], properties: {child: " + ref("C") + "}}\n" +
				"    A: {allOf: [" + ref("B") + ", " + ref("C") + "]}\n",
			// as for a single schema, the chain of children ends with null
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				for v != nil {
					m := requireMapValue(t, v)
					require.Contains(t, m, "child")
					v = m["child"]
				}
			},
		},
		{
			name: "both sides keep their required properties at every level",
			definitions: leaf1 + leaf2 +
				"    B: {type: object, required: [leaf], properties: {child: " + ref("B") + ", leaf: " + ref("Leaf1") + "}}\n" +
				"    C: {type: object, required: [leaf], properties: {child: " + ref("C") + ", leaf: " + ref("Leaf2") + "}}\n" +
				"    A: {allOf: [" + ref("B") + ", " + ref("C") + "]}\n",
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				requirePaths(t, v, []string{"leaf.l1", "leaf.l2", "child.leaf.l1", "child.leaf.l2"})
			},
		},
		{
			name: "both sides keep their properties in the items of a list",
			definitions: leaf1 + leaf2 +
				"    B: {type: object, required: [leaf, list], properties: {leaf: " + ref("Leaf1") + ", list: {type: array, minItems: 1, items: " + ref("B") + "}}}\n" +
				"    C: {type: object, required: [leaf, list], properties: {leaf: " + ref("Leaf2") + ", list: {type: array, minItems: 1, items: " + ref("C") + "}}}\n" +
				"    A: {allOf: [" + ref("B") + ", " + ref("C") + "]}\n",
			// the list is required, so the recursion has no finite value, but it must say so and not overflow
			test: requireRecursionError,
		},

		// Controls: finite schemas. The same two schemas are merged at several levels, none of them leads back.
		{
			name: "control chain of properties that nest the same pair of leaves",
			definitions: leaf1 + leaf2 +
				"    B1: {type: object, required: [b1, k, next], properties: {b1: {type: integer}, k: " + ref("Leaf1") + ", next: " + ref("B2") + "}}\n" +
				"    B2: {type: object, required: [b2, k, next], properties: {b2: {type: integer}, k: " + ref("Leaf1") + ", next: " + ref("B3") + "}}\n" +
				"    B3: {type: object, required: [b3, k], properties: {b3: {type: integer}, k: " + ref("Leaf1") + "}}\n" +
				"    C1: {type: object, required: [c1, k, next], properties: {c1: {type: integer}, k: " + ref("Leaf2") + ", next: " + ref("C2") + "}}\n" +
				"    C2: {type: object, required: [c2, k, next], properties: {c2: {type: integer}, k: " + ref("Leaf2") + ", next: " + ref("C3") + "}}\n" +
				"    C3: {type: object, required: [c3, k], properties: {c3: {type: integer}, k: " + ref("Leaf2") + "}}\n" +
				"    A: {allOf: [" + ref("B1") + ", " + ref("C1") + "]}\n",
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				requirePaths(t, v, []string{
					"b1", "c1", "k.l1", "k.l2",
					"next.b2", "next.c2", "next.k.l1", "next.k.l2",
					"next.next.b3", "next.next.c3", "next.next.k.l1", "next.next.k.l2",
				})
			},
		},
		{
			name: "control chain of items that nest the same pair of leaves",
			definitions: leaf1 + leaf2 +
				"    B1: {type: object, required: [list], properties: {list: {type: array, minItems: 1, items: " + ref("B2") + "}, k: " + ref("Leaf1") + "}}\n" +
				"    B2: {type: object, required: [list], properties: {list: {type: array, minItems: 1, items: " + ref("B3") + "}, k: " + ref("Leaf1") + "}}\n" +
				"    B3: {type: object, required: [k], properties: {k: " + ref("Leaf1") + "}}\n" +
				"    C1: {type: object, required: [list], properties: {list: {type: array, minItems: 1, items: " + ref("C2") + "}, k: " + ref("Leaf2") + "}}\n" +
				"    C2: {type: object, required: [list], properties: {list: {type: array, minItems: 1, items: " + ref("C3") + "}, k: " + ref("Leaf2") + "}}\n" +
				"    C3: {type: object, required: [k], properties: {k: " + ref("Leaf2") + "}}\n" +
				"    A: {allOf: [" + ref("B1") + ", " + ref("C1") + "]}\n",
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				requirePaths(t, v, []string{
					"list.[].k.l1", "list.[].k.l2",
					"list.[].list.[].k.l1", "list.[].list.[].k.l2",
				})
			},
		},
		{
			name: "control two siblings that use the same pair of leaves",
			definitions: leaf1 + leaf2 +
				"    B: {type: object, required: [left, right], properties: {left: " + ref("Leaf1") + ", right: " + ref("Leaf1") + "}}\n" +
				"    C: {type: object, required: [left, right], properties: {left: " + ref("Leaf2") + ", right: " + ref("Leaf2") + "}}\n" +
				"    A: {allOf: [" + ref("B") + ", " + ref("C") + "]}\n",
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				requirePaths(t, v, []string{"left.l1", "left.l2", "right.l1", "right.l2"})
			},
		},
		{
			name: "control a schema that is used again below and is no circle",
			definitions: leaf1 + leaf2 +
				"    B: {type: object, required: [leaf, inner], properties: {leaf: " + ref("Leaf1") + ", inner: {type: object, required: [leaf], properties: {leaf: " + ref("Leaf1") + "}}}}\n" +
				"    C: {type: object, required: [leaf, inner], properties: {leaf: " + ref("Leaf2") + ", inner: {type: object, required: [leaf], properties: {leaf: " + ref("Leaf2") + "}}}}\n" +
				"    A: {allOf: [" + ref("B") + ", " + ref("C") + "]}\n",
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				requirePaths(t, v, []string{"leaf.l1", "leaf.l2", "inner.leaf.l1", "inner.leaf.l2"})
			},
		},
	}

	names := map[string]bool{}
	for _, tc := range testcases {
		for other := range names {
			require.False(t, strings.HasSuffix(strings.ReplaceAll(other, " ", "_"), strings.ReplaceAll(tc.name, " ", "_")) ||
				strings.HasSuffix(strings.ReplaceAll(tc.name, " ", "_"), strings.ReplaceAll(other, " ", "_")),
				"%q and %q: the name of one ends the other, the child process would run both", tc.name, other)
		}
		names[tc.name] = true
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			if !dynamictest.RunInChildProcess(t) {
				return
			}
			s := parseSchemas(t, tc.definitions, "A")
			if tc.circle != nil {
				for _, entry := range s.AllOf {
					tc.circle(entry)
				}
			}
			before := shapeOf(s, 8)
			gofakeit.Seed(1234567)
			generator.Seed(1234567)

			var v any
			var err error
			dynamictest.RequireEnds(t, func() {
				v, err = generator.New(&generator.Request{Schema: s})
			})

			tc.test(t, v, err)
			if err == nil && !tc.unchecked {
				_, err = (&parser.Parser{}).ParseWith(v, s)
				require.NoError(t, err, "value %v is not valid for the schema", v)
			}
			require.Equal(t, before, shapeOf(s, 8), "the schema was changed")
		})
	}
}

// The value is finite and valid for every seed, not only for the first. Its name doesn't start with the name of
// the test above: the child process of that one would run it too.
func TestGenerator_TwoCirclesInAnAllOfForManySeeds(t *testing.T) {
	if !dynamictest.RunInChildProcess(t) {
		return
	}
	s := parseSchemas(t, "    B: {type: object, properties: {child: "+ref("B")+", list: {type: array, items: "+ref("B")+"}}}\n"+
		"    C: {type: object, properties: {child: "+ref("C")+", list: {type: array, items: "+ref("C")+"}}}\n"+
		"    A: {allOf: ["+ref("B")+", "+ref("C")+"]}\n", "A")

	dynamictest.RequireEnds(t, func() {
		for seed := int64(1); seed <= 40; seed++ {
			gofakeit.Seed(seed)
			generator.Seed(seed)
			v, err := generator.New(&generator.Request{Schema: s})
			require.NoError(t, err, "seed %v", seed)
			_, err = (&parser.Parser{}).ParseWith(v, s)
			require.NoError(t, err, "seed %v: value %v is not valid for the schema", seed, v)
		}
	})
}

// Every schema of a side refers to every schema of that side, so the same pairs come up again on many paths. Each pair
// is merged once: following every path takes minutes for four schemas on each side.
func TestGenerator_DenselyLinkedCirclesInAnAllOf(t *testing.T) {
	if !dynamictest.RunInChildProcess(t) {
		return
	}
	var definitions strings.Builder
	for _, side := range []string{"B", "C"} {
		for i := range 5 {
			var properties []string
			for j := range 5 {
				properties = append(properties, fmt.Sprintf("p%d: %s", j, ref(fmt.Sprintf("%s%d", side, j))))
			}
			fmt.Fprintf(&definitions, "    %s%d: {type: object, properties: {%s}}\n", side, i, strings.Join(properties, ", "))
		}
	}
	s := parseSchemas(t, definitions.String()+"    A: {allOf: ["+ref("B0")+", "+ref("C0")+"]}\n", "A")

	dynamictest.RequireEnds(t, func() {
		v, err := generator.New(&generator.Request{Schema: s})
		require.NoError(t, err)
		// which of the optional properties are there is random
		require.NotEmpty(t, v)
	})
}

// Two schemas use the same template with a different $dynamicRef. They are not the same schema, so a property that is
// merged with one of them doesn't get what was merged with the other.
func TestGenerator_TwoUsesOfATemplateInAnAllOf(t *testing.T) {
	template := func(typeName string) string {
		return "{$id: /" + typeName + ", $ref: '#/not/properties/Page', $defs: {t: {$dynamicAnchor: T, type: " + typeName + "}}}"
	}
	page := "    Page: {$defs: {t: {$dynamicAnchor: T, not: true}}, type: object, required: [data], properties: {data: {$dynamicRef: '#T'}}}\n"
	s := parseSchemas(t, page+
		"    StringPage: "+template("string")+"\n"+
		"    NumberPage: "+template("integer")+"\n"+
		"    Audit: {type: object, properties: {by: {type: string}}}\n"+
		"    A: {allOf: ["+
		"{type: object, required: [s, n], properties: {s: "+ref("StringPage")+", n: "+ref("NumberPage")+"}}, "+
		"{type: object, properties: {s: "+ref("Audit")+", n: "+ref("Audit")+"}}]}\n", "A")

	v, err := generator.New(&generator.Request{Schema: s})

	require.NoError(t, err)
	require.IsType(t, "", requireMapValue(t, v)["s"].(map[string]any)["data"])
	require.IsType(t, int64(0), requireMapValue(t, v)["n"].(map[string]any)["data"])
}

// Two properties with the same schemas are generated on their own. An object without properties gets random names, and
// they aren't the same ones for both.
func TestGenerator_SamePairOfFreeFormObjectsInAnAllOf(t *testing.T) {
	const holder = "{type: object, required: [meta], properties: {meta: {type: object}}}"
	compared := 0
	for seed := int64(1); seed <= 20; seed++ {
		s := parseSchemas(t, "    A: {allOf: ["+
			"{type: object, required: [left, right], properties: {left: "+holder+", right: "+holder+"}}, "+
			"{type: object, properties: {left: "+holder+", right: "+holder+"}}]}\n", "A")
		// the converter of OpenAPI gives the same schema for the same $ref
		for _, entry := range s.AllOf {
			entry.Properties.Set("right", entry.Properties.Get("left"))
		}
		gofakeit.Seed(seed)
		generator.Seed(seed)

		v, err := generator.New(&generator.Request{Schema: s})

		require.NoError(t, err)
		meta := func(side string) map[string]any {
			return requireMapValue(t, requireMapValue(t, requireMapValue(t, v)[side])["meta"])
		}
		if len(meta("left")) == 0 || len(meta("right")) == 0 {
			continue
		}
		compared++
		require.NotEqual(t, slices.Sorted(maps.Keys(meta("left"))), slices.Sorted(maps.Keys(meta("right"))), "seed %v", seed)
	}
	require.NotZero(t, compared)
}

// An object without properties gets random names. They are not written into the schema of the first entry.
func TestGenerator_FreeFormObjectOfTheFirstEntryIsNotChanged(t *testing.T) {
	const row = "    Row: {type: object, required: [extra], properties: {extra: {type: object}}}\n"
	testcases := []struct {
		name        string
		definitions string
	}{
		{
			name: "same items in both entries",
			definitions: row +
				"    One: {type: array, minItems: 1, items: " + ref("Row") + "}\n" +
				"    A: {allOf: [" + ref("One") + ", {type: array, items: " + ref("Row") + "}]}\n",
		},
		{
			name: "property that is merged later",
			definitions: row +
				"    One: {type: object, required: [row], properties: {row: " + ref("Row") + "}}\n" +
				"    A: {allOf: [" + ref("One") + ", {type: object, properties: {row: {allOf: [{description: x}]}}}]}\n",
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			s := parseSchemas(t, tc.definitions, "A")
			before := shapeOf(s.AllOf[0], 8)

			for range 5 {
				_, err := generator.New(&generator.Request{Schema: s})
				require.NoError(t, err)
			}

			require.Equal(t, before, shapeOf(s.AllOf[0], 8))
		})
	}
}

// Entries that contradict each other inside a circle give the error, before and after the property that closes it.
func TestGenerator_ContradictionInACircleOfAnAllOf(t *testing.T) {
	for _, order := range []string{"x: {type: %s}, child: %s", "child: %[2]s, x: {type: %[1]s}"} {
		s := parseSchemas(t,
			"    B: {type: object, properties: {"+fmt.Sprintf(order, "string", ref("B"))+"}}\n"+
				"    C: {type: object, properties: {"+fmt.Sprintf(order, "integer", ref("C"))+"}}\n"+
				"    A: {allOf: ["+ref("B")+", "+ref("C")+"]}\n", "A")

		_, err := generator.New(&generator.Request{Schema: s})

		require.ErrorContains(t, err, "no shared types found")
	}
}
