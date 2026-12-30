package schema_test

import (
	"mokapi/config/dynamic/dynamictest"
	"mokapi/providers/openapi/schema"
	"mokapi/schema/json/generator"
	"testing"

	"github.com/brianvoe/gofakeit/v7"
	"github.com/stretchr/testify/require"
)

// A circle that leads through a property, items or a second schema ends, when the schema in the circle is an allOf
// with a reference back and another member. The circle leaves a property out, as it does for the same schemas as
// JSON schema.
//
// A schema that runs away takes about 250 MB per second, and the goroutine of RequireEnds goes on after its time
// limit. Each case therefore runs in a process of its own, which ends with the case.
func TestGenerator_CircleThroughAllOf(t *testing.T) {
	const a = "{$ref: '#/not/properties/A'}"
	const b = "{$ref: '#/not/properties/B'}"
	testcases := []struct {
		name    string
		schemas string
		test    func(t *testing.T, v any, err error)
	}{
		{
			name:    "property with a reference and a description",
			schemas: "    A: {type: object, properties: {child: {allOf: [" + a + ", {description: x}]}}}\n",
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"child": map[string]any{}}, v)
			},
		},
		{
			name: "property with a reference and properties",
			schemas: "    A: {type: object, required: [child], properties: {child: {allOf: [" + b + ", {type: object, required: [x], properties: {x: {type: string}}}]}}}\n" +
				"    B: {type: object, properties: {child: {allOf: [" + b + ", {type: object, required: [x], properties: {x: {type: string}}}]}}}\n",
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Contains(t, v, "child")
				require.Contains(t, v.(map[string]any)["child"], "x")
			},
		},
		{
			name:    "property with the reference second",
			schemas: "    A: {type: object, properties: {child: {allOf: [{description: x}, " + a + "]}}}\n",
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.IsType(t, map[string]any{}, v)
			},
		},
		{
			name:    "property with only the reference",
			schemas: "    A: {type: object, properties: {child: {allOf: [" + a + "]}}}\n",
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.IsType(t, map[string]any{}, v)
			},
		},
		{
			name:    "required property",
			schemas: "    A: {type: object, required: [child], properties: {child: {allOf: [" + a + ", {description: x}]}}}\n",
			test: func(t *testing.T, v any, err error) {
				require.ErrorContains(t, err, "recursion in object path found but schema does not allow null")
			},
		},
		{
			name: "items",
			schemas: "    A: {type: object, required: [list], properties: {list: {type: array, minItems: 1, items: {allOf: [" + b + ", {description: x}]}}}}\n" +
				"    B: {type: object, properties: {list: {type: array, items: {allOf: [" + b + ", {description: x}]}}}}\n",
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Contains(t, v, "list")
				list := v.(map[string]any)["list"]
				require.IsType(t, []any{}, list)
				require.NotEmpty(t, list)
				for _, item := range list.([]any) {
					require.IsType(t, map[string]any{}, item)
				}
			},
		},
		{
			name: "two schemas",
			schemas: "    A: {type: object, properties: {b: {allOf: [" + b + ", {description: x}]}}}\n" +
				"    B: {type: object, properties: {a: {allOf: [" + a + ", {description: x}]}}}\n",
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"b": map[string]any{"a": map[string]any{}}}, v)
			},
		},
		{
			name: "property that is merged on every level",
			schemas: "    A: {type: object, properties: {child: {allOf: [" + a + ", " + b + "]}}}\n" +
				"    B: {type: object, properties: {child: {description: x}}}\n",
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.IsType(t, map[string]any{}, v)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			if !dynamictest.RunInChildProcess(t) {
				return
			}
			s := parseDocument(t, circleDocument(tc.schemas, "A")).Sub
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

// A property that two entries of an allOf declare is merged. It is neither of the two, so a base that is used again
// below it is no circle.
func TestGenerator_MergedPropertyIsNoCircle(t *testing.T) {
	const doc = "    Meta: {type: object, required: [id], properties: {id: {type: integer}}}\n" +
		"    Base: {type: object, required: [meta], properties: {meta: {allOf: [{$ref: '#/not/properties/Meta'}, {description: x}]}}}\n" +
		"    Order: {allOf: [{$ref: '#/not/properties/Base'}, {type: object, properties: {meta: {type: object, required: [owner], properties: {owner: {$ref: '#/not/properties/Base'}}}}}]}\n"

	v, err := schema.CreateValue(parseDocument(t, circleDocument(doc, "Order")).Sub)

	require.NoError(t, err)
	require.Contains(t, v, "meta")
	meta := v.(map[string]any)["meta"]
	require.Contains(t, meta, "owner")
	owner := meta.(map[string]any)["owner"]
	require.Contains(t, owner, "meta")
	require.Contains(t, owner.(map[string]any)["meta"], "id")
}
