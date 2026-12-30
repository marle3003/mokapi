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
