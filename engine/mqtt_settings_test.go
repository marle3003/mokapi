package engine

import (
	"mokapi/providers/asyncapi3"
	"mokapi/schema/json/schema/schematest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestStringOrGenerated(t *testing.T) {
	testcases := []struct {
		name     string
		arg      string
		schema   *asyncapi3.SchemaRef
		expected string
	}{
		{
			name:     "argument wins over schema",
			arg:      "from-script",
			schema:   &asyncapi3.SchemaRef{Value: schematest.New("string", schematest.WithConst("from-schema"))},
			expected: "from-script",
		},
		{
			name:     "no argument and no schema",
			expected: "",
		},
		{
			name:     "string schema",
			schema:   &asyncapi3.SchemaRef{Value: schematest.New("string", schematest.WithConst("from-schema"))},
			expected: "from-schema",
		},
		{
			name:     "integer schema is written as text",
			schema:   &asyncapi3.SchemaRef{Value: schematest.New("integer", schematest.WithConst(7))},
			expected: "7",
		},
		{
			name:     "null schema generates no value",
			schema:   &asyncapi3.SchemaRef{Value: schematest.New("null")},
			expected: "",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			s, err := stringOrGenerated(tc.arg, tc.schema)
			require.NoError(t, err)
			require.Equal(t, tc.expected, s)
		})
	}
}

func TestStringOrGenerated_UnsupportedSchema(t *testing.T) {
	_, err := stringOrGenerated("", &asyncapi3.SchemaRef{Value: &asyncapi3.MultiSchemaFormat{}})
	require.Error(t, err)
}
