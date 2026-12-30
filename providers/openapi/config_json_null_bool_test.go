package openapi_test

import (
	"mokapi/config/dynamic"
	"mokapi/providers/openapi"
	"testing"

	"github.com/stretchr/testify/require"
)

// null and booleans in arrays of a JSON specification: a nullable enum, an example or a default
// keep their values, like they do in YAML. JSON documents are decoded by dynamic.UnmarshalJSON.
func TestConfig_JsonNullAndBooleanInArray(t *testing.T) {
	testcases := []struct {
		name string
		doc  string
		test func(t *testing.T, c *openapi.Config)
	}{
		{
			name: "nullable enum",
			doc:  `"enum": ["a", null]`,
			test: func(t *testing.T, c *openapi.Config) {
				require.Equal(t, []any{"a", nil}, c.Components.Schemas.Get("A").Enum)
			},
		},
		{
			name: "example with boolean",
			doc:  `"example": [true]`,
			test: func(t *testing.T, c *openapi.Config) {
				require.Equal(t, []any{true}, c.Components.Schemas.Get("A").Example.Value)
			},
		},
		{
			name: "default with null in nested array",
			doc:  `"default": {"b": [null]}`,
			test: func(t *testing.T, c *openapi.Config) {
				require.Equal(t, map[string]any{"b": []any{nil}}, c.Components.Schemas.Get("A").Default)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			doc := `{"openapi": "3.0.0", "components": {"schemas": {"A": {` + tc.doc + `}}}}`
			var c openapi.Config
			var err error
			require.NotPanics(t, func() { err = dynamic.UnmarshalJSON([]byte(doc), &c) })
			require.NoError(t, err)
			tc.test(t, &c)
		})
	}

	t.Run("example component with boolean in array", func(t *testing.T) {
		doc := `{"openapi": "3.0.0", "components": {"examples": {"A": {"value": {"flags": [true]}}}}}`
		var c openapi.Config
		var err error
		require.NotPanics(t, func() { err = dynamic.UnmarshalJSON([]byte(doc), &c) })
		require.NoError(t, err)
		require.Equal(t, map[string]any{"flags": []any{true}}, c.Components.Examples["A"].Value.Value)
	})
}
