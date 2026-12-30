package generator_test

import (
	"mokapi/config/dynamic/dynamictest"
	"mokapi/schema/json/generator"
	"mokapi/schema/json/schema"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// Schemas that are nested and share a base through allOf are no circle, however often the base is used on the way
// down: every level is generated.
func TestGenerator_NestedSchemasThatShareABase(t *testing.T) {
	var root *schema.Schema
	require.NoError(t, yaml.Unmarshal([]byte(`
not:
  properties:
    Base: {type: object, required: [key], properties: {key: {type: integer}}}
    Order: {allOf: [{$ref: '#/not/properties/Base'}, {type: object, required: [customer], properties: {customer: {$ref: '#/not/properties/Customer'}}}]}
    Customer: {allOf: [{$ref: '#/not/properties/Base'}, {type: object, required: [address], properties: {address: {$ref: '#/not/properties/Address'}}}]}
    Address: {allOf: [{$ref: '#/not/properties/Base'}, {type: object, required: [country], properties: {country: {$ref: '#/not/properties/Country'}}}]}
    Country: {allOf: [{$ref: '#/not/properties/Base'}, {type: object, required: [code], properties: {code: {type: integer}}}]}
$ref: '#/not/properties/Order'
`), &root))
	require.NoError(t, root.Parse(dynamictest.NewConfig(root), &dynamictest.Reader{}))

	for i := 0; i < 20; i++ {
		v, err := generator.New(&generator.Request{Schema: root.Sub})

		require.NoError(t, err)
		order := v.(map[string]any)
		require.Contains(t, order, "key")
		country := order["customer"].(map[string]any)["address"].(map[string]any)["country"].(map[string]any)
		require.Contains(t, country, "key")
		require.Contains(t, country, "code")
	}
}

// A property that two entries of an allOf declare is merged. It is neither of the two, so a base that is used again
// below it is no circle.
func TestGenerator_MergedPropertyIsNoCircle(t *testing.T) {
	var root *schema.Schema
	require.NoError(t, yaml.Unmarshal([]byte(`
not:
  properties:
    Meta: {type: object, required: [id], properties: {id: {type: integer}}}
    Base: {type: object, required: [meta], properties: {meta: {allOf: [{$ref: '#/not/properties/Meta'}, {description: x}]}}}
    Order: {allOf: [{$ref: '#/not/properties/Base'}, {type: object, properties: {meta: {type: object, required: [owner], properties: {owner: {$ref: '#/not/properties/Base'}}}}}]}
$ref: '#/not/properties/Order'
`), &root))
	require.NoError(t, root.Parse(dynamictest.NewConfig(root), &dynamictest.Reader{}))

	v, err := generator.New(&generator.Request{Schema: root.Sub})

	require.NoError(t, err)
	require.Contains(t, v, "meta")
	meta := v.(map[string]any)["meta"]
	require.Contains(t, meta, "owner")
	owner := meta.(map[string]any)["owner"]
	require.Contains(t, owner, "meta")
	require.Contains(t, owner.(map[string]any)["meta"], "id")
}

// A property that is merged on every level of a circle ends, also if the other entry of the allOf says nothing
// about it.
func TestGenerator_CircleThroughMergedProperty(t *testing.T) {
	testcases := []struct {
		name  string
		child string
	}{
		{"description", "{description: x}"},
		{"true", "true"},
		{"no keywords", "{}"},
		{"reference to an empty schema", "{$ref: '#/not/properties/Any'}"},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			if !dynamictest.RunInChildProcess(t) {
				return
			}
			var root *schema.Schema
			require.NoError(t, yaml.Unmarshal([]byte(`
not:
  properties:
    Any: {}
    A: {type: object, properties: {child: {allOf: [{$ref: '#/not/properties/A'}, {properties: {child: `+tc.child+`}}]}}}
$ref: '#/not/properties/A'
`), &root))
			require.NoError(t, root.Parse(dynamictest.NewConfig(root), &dynamictest.Reader{}))

			var v any
			var err error
			dynamictest.RequireEnds(t, func() {
				v, err = generator.New(&generator.Request{Schema: root.Sub})
			})

			require.NoError(t, err)
			require.IsType(t, map[string]any{}, v)
		})
	}
}
