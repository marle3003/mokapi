package schema_test

import (
	"mokapi/config/dynamic/dynamictest"
	"mokapi/providers/openapi/schema"
	"mokapi/providers/openapi/schema/schematest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSchema_CanOnlyBeString(t *testing.T) {
	str := func() *schema.Schema { return schematest.New("string") }
	schemaTrue := true
	testcases := []struct {
		name string
		s    *schema.Schema
		want bool
	}{
		{name: "string", s: str(), want: true},
		{name: "string or null", s: schematest.NewTypes([]string{"string", "null"}), want: true},
		{name: "string or object", s: schematest.NewTypes([]string{"string", "object"})},
		{name: "object", s: schematest.New("object")},
		{name: "no schema"},
		{name: "no keywords", s: &schema.Schema{}},
		{name: "boolean schema", s: &schema.Schema{Boolean: &schemaTrue}},
		{name: "enum of strings", s: schematest.NewTypes(nil, schematest.WithEnumValues("a", "b")), want: true},
		{name: "enum of string and number", s: schematest.NewTypes(nil, schematest.WithEnumValues("a", 1))},
		{name: "const string", s: schematest.NewTypes(nil, schematest.WithConst("a")), want: true},
		{name: "const number", s: schematest.NewTypes(nil, schematest.WithConst(1))},
		{name: "allOf with a string", s: schematest.NewAllOf(&schema.Schema{Description: "foo"}, str()), want: true},
		{name: "allOf of objects", s: schematest.NewAllOf(schematest.New("object"))},
		{name: "oneOf of strings", s: schematest.NewOneOf(str(), str()), want: true},
		{name: "oneOf of string and object", s: schematest.NewOneOf(str(), schematest.New("object"))},
		{name: "anyOf of strings", s: schematest.NewAny(str(), str()), want: true},
		{name: "anyOf of string and object", s: schematest.NewAny(str(), schematest.New("object"))},
		{name: "nested", s: schematest.NewAllOf(schematest.NewOneOf(str(), str())), want: true},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, tc.s.CanOnlyBeString())
		})
	}

	t.Run("the same schema twice", func(t *testing.T) {
		s := str()
		require.True(t, schematest.NewOneOf(s, s).CanOnlyBeString())
	})

	t.Run("schema that refers to itself ends", func(t *testing.T) {
		s := schematest.NewOneOf(str())
		s.OneOf = append(s.OneOf, s)
		dynamictest.RequireEnds(t, func() {
			require.False(t, s.CanOnlyBeString())
		})
	})
}
