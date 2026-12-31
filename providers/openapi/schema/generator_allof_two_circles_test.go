package schema_test

import (
	"fmt"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/media"
	"mokapi/providers/openapi/schema"
	"mokapi/schema/json/generator"
	"strings"
	"testing"

	"github.com/brianvoe/gofakeit/v7"
	"github.com/stretchr/testify/require"
)

func schemaRef(name string) string {
	return "{$ref: '#/not/properties/" + name + "'}"
}

// shapeOf describes how a schema is built, down to a depth. Parsed schemas have circles, so the walk has to stop.
func shapeOf(s *schema.Schema, depth int) string {
	if s == nil {
		return "nil"
	}
	if depth == 0 {
		return "..."
	}
	parts := []string{fmt.Sprintf("type=%v nullable=%v required=%v", s.Type, s.Nullable != nil && *s.Nullable, s.Required)}
	if s.Properties != nil {
		for it := s.Properties.Iter(); it.Next(); {
			parts = append(parts, "prop "+it.Key()+"="+shapeOf(it.Value(), depth-1))
		}
	}
	parts = append(parts, "items="+shapeOf(s.Items, depth-1), "additionalProperties="+shapeOf(s.AdditionalProperties, depth-1))
	for _, a := range s.AllOf {
		parts = append(parts, "allOf="+shapeOf(a, depth-1))
	}
	return "{" + strings.Join(parts, "; ") + "}"
}

// valueAt follows a path of property names. A segment "[]" is the first item of an array.
func valueAt(t *testing.T, v any, path string) any {
	t.Helper()
	for _, segment := range strings.Split(path, ".") {
		if segment == "[]" {
			list, ok := v.([]any)
			require.True(t, ok, "%v: %v is not an array", path, v)
			require.NotEmpty(t, list, "%v: no item", path)
			v = list[0]
			continue
		}
		m, ok := v.(map[string]any)
		require.True(t, ok, "%v: %q is not in %v", path, segment, v)
		require.Contains(t, m, segment, "%v: missing in %v", path, v)
		v = m[segment]
	}
	return v
}

func requireOptionalChildIsAnObject(t *testing.T, v any, err error) {
	t.Helper()
	require.NoError(t, err)
	require.IsType(t, map[string]any{}, valueAt(t, v, "child"))
}

// A schema A is the allOf of two schemas that each lead back to themselves, as a schema that extends two base
// schemas that are both trees. A response with such a schema must not end Mokapi: the value is valid for the
// schema, which is how a response is checked before it is sent, or the generator says that no value exists.
//
// Each case runs in a process of its own, a stack overflow ends the whole test binary. The names of the cases
// aren't the end of one another, and the name of the test isn't the start of another test, the child process
// finds its case by it.
func TestGenerator_AllOfOfTwoCircles(t *testing.T) {
	const (
		node  = "type: object, properties: {child: "
		leaf1 = "    Leaf1: {type: object, required: [l1], properties: {l1: {type: integer}}}\n"
		leaf2 = "    Leaf2: {type: object, required: [l2], properties: {l2: {type: integer}}}\n"
	)
	testcases := []struct {
		name        string
		definitions string
		test        func(t *testing.T, v any, err error)
		// unchecked is for a value that is not valid for the schema for a reason of its own
		unchecked bool
	}{
		{
			name: "optional property",
			definitions: "    B: {" + node + schemaRef("B") + "}}\n" +
				"    C: {" + node + schemaRef("C") + "}}\n" +
				"    A: {allOf: [" + schemaRef("B") + ", " + schemaRef("C") + "]}\n",
			test: requireOptionalChildIsAnObject,
		},
		{
			name: "array that has itself as items",
			definitions: "    B: {type: array, items: " + schemaRef("B") + "}\n" +
				"    C: {type: array, items: " + schemaRef("C") + "}\n" +
				"    A: {allOf: [" + schemaRef("B") + ", " + schemaRef("C") + "]}\n",
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.IsType(t, []any{}, v)
			},
		},
		{
			name: "optional list of itself",
			definitions: "    B: {type: object, properties: {list: {type: array, items: " + schemaRef("B") + "}}}\n" +
				"    C: {type: object, properties: {list: {type: array, items: " + schemaRef("C") + "}}}\n" +
				"    A: {allOf: [" + schemaRef("B") + ", " + schemaRef("C") + "]}\n",
			test: func(t *testing.T, v any, err error) { require.NoError(t, err) },
		},
		{
			name: "additionalProperties",
			definitions: "    B: {type: object, additionalProperties: " + schemaRef("B") + "}\n" +
				"    C: {type: object, additionalProperties: " + schemaRef("C") + "}\n" +
				"    A: {allOf: [" + schemaRef("B") + ", " + schemaRef("C") + "]}\n",
			// a single schema B gives the recursion error for it, so only the end is certain. The merge leaves out
			// additionalProperties, so the value has properties that B doesn't allow, with or without a circle.
			test:      func(t *testing.T, v any, err error) {},
			unchecked: true,
		},
		{
			name: "only the first side is a circle",
			definitions: "    B: {" + node + schemaRef("B") + "}}\n" +
				"    C: {type: object, properties: {child: {type: object, properties: {x: {type: integer}}}}}\n" +
				"    A: {allOf: [" + schemaRef("B") + ", " + schemaRef("C") + "]}\n",
			test: requireOptionalChildIsAnObject,
		},
		{
			name: "circles of different length",
			definitions: "    B: {" + node + schemaRef("B1") + "}}\n" +
				"    B1: {" + node + schemaRef("B") + "}}\n" +
				"    C: {" + node + schemaRef("C") + "}}\n" +
				"    A: {allOf: [" + schemaRef("B") + ", " + schemaRef("C") + "]}\n",
			test: requireOptionalChildIsAnObject,
		},
		{
			name: "the two sides refer to each other",
			definitions: "    B: {" + node + schemaRef("C") + "}}\n" +
				"    C: {" + node + schemaRef("B") + "}}\n" +
				"    A: {allOf: [" + schemaRef("B") + ", " + schemaRef("C") + "]}\n",
			test: requireOptionalChildIsAnObject,
		},
		{
			name: "three entries",
			definitions: "    B: {" + node + schemaRef("B") + "}}\n" +
				"    C: {" + node + schemaRef("C") + "}}\n" +
				"    D: {" + node + schemaRef("D") + "}}\n" +
				"    A: {allOf: [" + schemaRef("B") + ", " + schemaRef("C") + ", " + schemaRef("D") + "]}\n",
			test: requireOptionalChildIsAnObject,
		},
		{
			name: "the same schema on both sides",
			definitions: "    B: {" + node + schemaRef("B") + "}}\n" +
				"    A: {allOf: [" + schemaRef("B") + ", " + schemaRef("B") + "]}\n",
			test: requireOptionalChildIsAnObject,
		},
		{
			name: "required property on both sides",
			definitions: "    B: {type: object, required: [child], properties: {child: " + schemaRef("B") + "}}\n" +
				"    C: {type: object, required: [child], properties: {child: " + schemaRef("C") + "}}\n" +
				"    A: {allOf: [" + schemaRef("B") + ", " + schemaRef("C") + "]}\n",
			test: requireRecursionError,
		},
		{
			name: "required list of itself",
			definitions: "    B: {type: object, required: [list], properties: {list: {type: array, minItems: 1, items: " + schemaRef("B") + "}}}\n" +
				"    C: {type: object, required: [list], properties: {list: {type: array, minItems: 1, items: " + schemaRef("C") + "}}}\n" +
				"    A: {allOf: [" + schemaRef("B") + ", " + schemaRef("C") + "]}\n",
			test: requireRecursionError,
		},
		{
			name: "nullable required property",
			definitions: "    B: {type: object, nullable: true, required: [child], properties: {child: " + schemaRef("B") + "}}\n" +
				"    C: {type: object, nullable: true, required: [child], properties: {child: " + schemaRef("C") + "}}\n" +
				"    A: {allOf: [" + schemaRef("B") + ", " + schemaRef("C") + "]}\n",
			// as for a single schema, the chain of children ends with null
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				for v != nil {
					v = valueAt(t, v, "child")
				}
			},
		},
		{
			name: "both sides keep their required properties at every level",
			definitions: leaf1 + leaf2 +
				"    B: {type: object, required: [leaf], properties: {child: " + schemaRef("B") + ", leaf: " + schemaRef("Leaf1") + "}}\n" +
				"    C: {type: object, required: [leaf], properties: {child: " + schemaRef("C") + ", leaf: " + schemaRef("Leaf2") + "}}\n" +
				"    A: {allOf: [" + schemaRef("B") + ", " + schemaRef("C") + "]}\n",
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				for _, path := range []string{"leaf.l1", "leaf.l2", "child.leaf.l1", "child.leaf.l2"} {
					valueAt(t, v, path)
				}
			},
		},

		// Controls: finite schemas. The same two schemas are merged at several levels, none of them leads back.
		{
			name: "control chain of properties that nest the same pair of leaves",
			definitions: leaf1 + leaf2 +
				"    B1: {type: object, required: [b1, k, next], properties: {b1: {type: integer}, k: " + schemaRef("Leaf1") + ", next: " + schemaRef("B2") + "}}\n" +
				"    B2: {type: object, required: [b2, k, next], properties: {b2: {type: integer}, k: " + schemaRef("Leaf1") + ", next: " + schemaRef("B3") + "}}\n" +
				"    B3: {type: object, required: [b3, k], properties: {b3: {type: integer}, k: " + schemaRef("Leaf1") + "}}\n" +
				"    C1: {type: object, required: [c1, k, next], properties: {c1: {type: integer}, k: " + schemaRef("Leaf2") + ", next: " + schemaRef("C2") + "}}\n" +
				"    C2: {type: object, required: [c2, k, next], properties: {c2: {type: integer}, k: " + schemaRef("Leaf2") + ", next: " + schemaRef("C3") + "}}\n" +
				"    C3: {type: object, required: [c3, k], properties: {c3: {type: integer}, k: " + schemaRef("Leaf2") + "}}\n" +
				"    A: {allOf: [" + schemaRef("B1") + ", " + schemaRef("C1") + "]}\n",
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				for _, path := range []string{
					"b1", "c1", "k.l1", "k.l2",
					"next.b2", "next.c2", "next.k.l1", "next.k.l2",
					"next.next.b3", "next.next.c3", "next.next.k.l1", "next.next.k.l2",
				} {
					valueAt(t, v, path)
				}
			},
		},
		{
			name: "control chain of items that nest the same pair of leaves",
			definitions: leaf1 + leaf2 +
				"    B1: {type: object, required: [list], properties: {list: {type: array, minItems: 1, items: " + schemaRef("B2") + "}, k: " + schemaRef("Leaf1") + "}}\n" +
				"    B2: {type: object, required: [list], properties: {list: {type: array, minItems: 1, items: " + schemaRef("B3") + "}, k: " + schemaRef("Leaf1") + "}}\n" +
				"    B3: {type: object, required: [k], properties: {k: " + schemaRef("Leaf1") + "}}\n" +
				"    C1: {type: object, required: [list], properties: {list: {type: array, minItems: 1, items: " + schemaRef("C2") + "}, k: " + schemaRef("Leaf2") + "}}\n" +
				"    C2: {type: object, required: [list], properties: {list: {type: array, minItems: 1, items: " + schemaRef("C3") + "}, k: " + schemaRef("Leaf2") + "}}\n" +
				"    C3: {type: object, required: [k], properties: {k: " + schemaRef("Leaf2") + "}}\n" +
				"    A: {allOf: [" + schemaRef("B1") + ", " + schemaRef("C1") + "]}\n",
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				for _, path := range []string{"list.[].k.l1", "list.[].k.l2", "list.[].list.[].k.l1", "list.[].list.[].k.l2"} {
					valueAt(t, v, path)
				}
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			if !dynamictest.RunInChildProcess(t) {
				return
			}
			s := parseDocument(t, circleDocument(tc.definitions, "A")).Sub
			before := shapeOf(s, 8)
			gofakeit.Seed(1234567)
			generator.Seed(1234567)

			var v any
			var err error
			dynamictest.RequireEnds(t, func() {
				v, err = schema.CreateValue(s)
			})

			tc.test(t, v, err)
			if err == nil && !tc.unchecked {
				_, err = s.Marshal(v, media.ParseContentType("application/json"))
				require.NoError(t, err, "value %v is not valid for the schema", v)
			}
			require.Equal(t, before, shapeOf(s, 8), "the schema was changed")
		})
	}
}

// Two schemas use the same template with a different $dynamicRef. They are not the same schema, so a property that is
// merged with one of them doesn't get what was merged with the other.
func TestGenerator_TwoUsesOfATemplateInAnAllOf(t *testing.T) {
	template := func(typeName string) string {
		return "{$id: /" + typeName + ", $ref: '#/not/properties/Page', $defs: {t: {$dynamicAnchor: T, type: " + typeName + "}}}"
	}
	page := "    Page: {$defs: {t: {$dynamicAnchor: T, not: true}}, type: object, required: [data], properties: {data: {$dynamicRef: '#T'}}}\n"
	s := parseDocument(t, circleDocument(page+
		"    StringPage: "+template("string")+"\n"+
		"    NumberPage: "+template("integer")+"\n"+
		"    Audit: {type: object, properties: {by: {type: string}}}\n"+
		"    A: {allOf: ["+
		"{type: object, required: [s, n], properties: {s: "+schemaRef("StringPage")+", n: "+schemaRef("NumberPage")+"}}, "+
		"{type: object, properties: {s: "+schemaRef("Audit")+", n: "+schemaRef("Audit")+"}}]}\n", "A")).Sub

	v, err := schema.CreateValue(s)

	require.NoError(t, err)
	require.IsType(t, "", valueAt(t, v, "s.data"))
	require.IsType(t, int64(0), valueAt(t, v, "n.data"))
}
