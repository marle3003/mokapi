package schema_test

import (
	"github.com/stretchr/testify/require"
	"mokapi/schema/json/schema"
	"mokapi/schema/json/schema/schematest"
	"testing"
)

func toFloatP(f float64) *float64 { return &f }
func toIntP(i int) *int           { return &i }
func toBoolP(b bool) *bool        { return &b }

func TestSchema_Patch(t *testing.T) {
	testcases := []struct {
		name    string
		schemas []*schema.Schema
		test    func(t *testing.T, result *schema.Schema)
	}{
		{
			name: "patch id",
			schemas: []*schema.Schema{
				{},
				{Id: "foo"},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, "foo", result.Id)
			},
		},
		{
			name: "patch id pattern",
			schemas: []*schema.Schema{
				{Id: "bar"},
				{Id: "foo"},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, "foo", result.Id)
			},
		},
		{
			name: "patch anchor",
			schemas: []*schema.Schema{
				{},
				{Anchor: "foo"},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, "foo", result.Anchor)
			},
		},
		{
			name: "patch id anchor",
			schemas: []*schema.Schema{
				{Anchor: "bar"},
				{Anchor: "foo"},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, "foo", result.Anchor)
			},
		},
		{
			name: "patch boolean",
			schemas: []*schema.Schema{
				{},
				{Boolean: toBoolP(true)},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, true, *result.Boolean)
			},
		},
		{
			name: "patch id anchor",
			schemas: []*schema.Schema{
				{Boolean: toBoolP(true)},
				{Boolean: toBoolP(false)},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, false, *result.Boolean)
			},
		},
		{
			name: "patch type",
			schemas: []*schema.Schema{
				{},
				{Type: schema.Types{"integer"}},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, "integer", result.Type.String())
			},
		},
		{
			name: "patch type merge",
			schemas: []*schema.Schema{
				{Type: schema.Types{"string"}},
				{Type: schema.Types{"integer"}},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, "[string, integer]", result.Type.String())
			},
		},
		{
			name: "patch types result list should be unique",
			schemas: []*schema.Schema{
				{Type: schema.Types{"string"}},
				{Type: schema.Types{"string"}},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, "string", result.Type.String())
			},
		},
		{
			name: "patch enum",
			schemas: []*schema.Schema{
				{},
				{Enum: []interface{}{"foo"}},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, []interface{}{"foo"}, result.Enum)
			},
		},
		{
			name: "patch overwrite enum",
			schemas: []*schema.Schema{
				{Enum: []interface{}{"bar"}},
				{Enum: []interface{}{"foo"}},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, []interface{}{"foo"}, result.Enum)
			},
		},
		{
			name: "patch const",
			schemas: []*schema.Schema{
				{},
				schematest.NewTypes(nil, schematest.WithConst([]interface{}{"foo"})),
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, []interface{}{"foo"}, *result.Const)
			},
		},
		{
			name: "patch overwrite const",
			schemas: []*schema.Schema{
				schematest.NewTypes(nil, schematest.WithConst([]interface{}{"bar"})),
				schematest.NewTypes(nil, schematest.WithConst([]interface{}{"foo"})),
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, []interface{}{"foo"}, *result.Const)
			},
		},
		{
			name: "patch format",
			schemas: []*schema.Schema{
				{},
				{Format: "foo"},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, "foo", result.Format)
			},
		},
		{
			name: "patch overwrite format",
			schemas: []*schema.Schema{
				{Format: "bar"},
				{Format: "foo"},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, "foo", result.Format)
			},
		},
		{
			name: "patch pattern",
			schemas: []*schema.Schema{
				{},
				{Pattern: "foo"},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, "foo", result.Pattern)
			},
		},
		{
			name: "patch overwrite pattern",
			schemas: []*schema.Schema{
				{Pattern: "bar"},
				{Pattern: "foo"},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, "foo", result.Pattern)
			},
		},
		{
			name: "patch minLength",
			schemas: []*schema.Schema{
				{},
				{MinLength: toIntP(3)},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, 3, *result.MinLength)
			},
		},
		{
			name: "patch overwrite minLength",
			schemas: []*schema.Schema{
				{MinLength: toIntP(10)},
				{MinLength: toIntP(3)},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, 3, *result.MinLength)
			},
		},
		{
			name: "patch maxLength",
			schemas: []*schema.Schema{
				{},
				{MaxLength: toIntP(3)},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, 3, *result.MaxLength)
			},
		},
		{
			name: "patch overwrite maxLength",
			schemas: []*schema.Schema{
				{MaxLength: toIntP(10)},
				{MaxLength: toIntP(3)},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, 3, *result.MaxLength)
			},
		},
		{
			name: "patch multipleOf",
			schemas: []*schema.Schema{
				{},
				{MultipleOf: toFloatP(3)},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.NotNil(t, result.MultipleOf)
				require.Equal(t, float64(3), *result.MultipleOf)
			},
		},
		{
			name: "patch overwrite multipleOf",
			schemas: []*schema.Schema{
				{MultipleOf: toFloatP(10)},
				{MultipleOf: toFloatP(3)},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, float64(3), *result.MultipleOf)
			},
		},
		{
			name: "patch minimum",
			schemas: []*schema.Schema{
				{},
				{Minimum: toFloatP(2)},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, float64(2), *result.Minimum)
			},
		},
		{
			name: "patch overwrite minimum",
			schemas: []*schema.Schema{
				{Minimum: toFloatP(2)},
				{Minimum: toFloatP(5)},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, float64(5), *result.Minimum)
			},
		},
		{
			name: "patch maximum",
			schemas: []*schema.Schema{
				{},
				{Maximum: toFloatP(2)},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, float64(2), *result.Maximum)
			},
		},
		{
			name: "patch overwrite maximum",
			schemas: []*schema.Schema{
				{Maximum: toFloatP(2)},
				{Maximum: toFloatP(5)},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, float64(5), *result.Maximum)
			},
		},
		{
			name: "patch exclusive minimum",
			schemas: []*schema.Schema{
				{},
				{ExclusiveMinimum: schema.NewUnionTypeB[float64, bool](true)},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.True(t, result.ExclusiveMinimum.B)
			},
		},
		{
			name: "patch overwrite minimum",
			schemas: []*schema.Schema{
				{ExclusiveMinimum: schema.NewUnionTypeB[float64, bool](true)},
				{ExclusiveMinimum: schema.NewUnionTypeB[float64, bool](false)},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.False(t, result.ExclusiveMinimum.B)
			},
		},
		{
			name: "patch exclusive maximum",
			schemas: []*schema.Schema{
				{},
				{ExclusiveMaximum: schema.NewUnionTypeB[float64, bool](true)},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.True(t, result.ExclusiveMaximum.B)
			},
		},
		{
			name: "patch overwrite maximum",
			schemas: []*schema.Schema{
				{ExclusiveMaximum: schema.NewUnionTypeB[float64, bool](true)},
				{ExclusiveMaximum: schema.NewUnionTypeB[float64, bool](false)},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.False(t, result.ExclusiveMaximum.B)
			},
		},
		{
			name: "patch array items",
			schemas: []*schema.Schema{
				{},
				schematest.New("array",
					schematest.WithItems("string")),
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, "array", result.Type.String())
				require.Equal(t, "string", result.Items.Type.String())
			},
		},
		{
			name: "patch array items format",
			schemas: []*schema.Schema{
				schematest.New("array",
					schematest.WithItems("string")),
				schematest.New("array",
					schematest.WithItems("string", schematest.WithFormat("foo"))),
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, "array", result.Type.String())
				require.Equal(t, "string", result.Items.Type.String())
				require.Equal(t, "foo", result.Items.Format)
			},
		},
		{
			name: "patch contentSchema into empty schema",
			schemas: []*schema.Schema{
				schematest.New("string"),
				schematest.New("string", schematest.WithContentSchema(schematest.New("object"))),
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, "object", result.ContentSchema.Type.String())
			},
		},
		{
			name: "patch contentSchema merges",
			schemas: []*schema.Schema{
				schematest.New("string", schematest.WithContentSchema(
					schematest.New("object", schematest.WithProperty("id", schematest.New("integer"))))),
				schematest.New("string", schematest.WithContentSchema(
					schematest.New("object", schematest.WithProperty("name", schematest.New("string"))))),
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, "integer", result.ContentSchema.Properties.Get("id").Type.String())
				require.Equal(t, "string", result.ContentSchema.Properties.Get("name").Type.String())
			},
		},
		{
			name: "patch exclusive uniqueItems",
			schemas: []*schema.Schema{
				{},
				{UniqueItems: toBoolP(true)},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.True(t, *result.UniqueItems)
			},
		},
		{
			name: "patch overwrite uniqueItems",
			schemas: []*schema.Schema{
				{UniqueItems: toBoolP(true)},
				{UniqueItems: toBoolP(false)},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.False(t, *result.UniqueItems)
			},
		},
		{
			name: "patch minItems",
			schemas: []*schema.Schema{
				{},
				{MinItems: toIntP(3)},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, 3, *result.MinItems)
			},
		},
		{
			name: "patch overwrite minItems",
			schemas: []*schema.Schema{
				{MinItems: toIntP(3)},
				{MinItems: toIntP(5)},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, 5, *result.MinItems)
			},
		},
		{
			name: "patch maxItems",
			schemas: []*schema.Schema{
				{},
				{MaxItems: toIntP(3)},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, 3, *result.MaxItems)
			},
		},
		{
			name: "patch overwrite maxItems",
			schemas: []*schema.Schema{
				{MaxItems: toIntP(3)},
				{MaxItems: toIntP(5)},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, 5, *result.MaxItems)
			},
		},
		{
			name: "patch exclusive shuffleItems",
			schemas: []*schema.Schema{
				{},
				{ShuffleItems: true},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.True(t, result.ShuffleItems)
			},
		},
		{
			name: "patch overwrite uniqueItems",
			schemas: []*schema.Schema{
				{ShuffleItems: true},
				{ShuffleItems: false},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.False(t, result.ShuffleItems)
			},
		},
		{
			name: "patch properties",
			schemas: []*schema.Schema{
				{},
				schematest.New("object",
					schematest.WithProperty("foo", schematest.New("string"))),
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, 1, result.Properties.Len())
				require.NotNil(t, result.Properties.Get("foo"))
			},
		},
		{
			name: "patch extend properties",
			schemas: []*schema.Schema{
				schematest.New("object",
					schematest.WithProperty("foo", schematest.New("string"))),
				schematest.New("object",
					schematest.WithProperty("bar", schematest.New("number"))),
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, 2, result.Properties.Len())
				foo := result.Properties.Get("foo")
				require.NotNil(t, foo)
				require.Equal(t, "string", foo.Type.String())
				bar := result.Properties.Get("bar")
				require.NotNil(t, bar)
				require.Equal(t, "number", bar.Type.String())
			},
		},
		{
			name: "patch change property type",
			schemas: []*schema.Schema{
				schematest.New("object",
					schematest.WithProperty("foo", schematest.New("string"))),
				schematest.New("object",
					schematest.WithProperty("foo", schematest.New("number"))),
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, 1, result.Properties.Len())
				foo := result.Properties.Get("foo")
				require.NotNil(t, foo)
				require.Equal(t, "[string, number]", foo.Type.String())
			},
		},
		{
			name: "patch required",
			schemas: []*schema.Schema{
				{},
				{Required: []string{"foo"}},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, []string{"foo"}, result.Required)
			},
		},
		{
			name: "patch overwrite required",
			schemas: []*schema.Schema{
				{Required: []string{"bar"}},
				{Required: []string{"foo"}},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, []string{"foo"}, result.Required)
			},
		},
		{
			name: "patch additionalProperties",
			schemas: []*schema.Schema{
				{},
				schematest.NewTypes(nil, schematest.WithFreeForm(false)),
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.NotNil(t, result.AdditionalProperties)
				require.Equal(t, false, result.IsFreeForm())
			},
		},
		{
			name: "patch overwrite additionalProperties",
			schemas: []*schema.Schema{
				schematest.NewTypes(nil, schematest.WithFreeForm(false)),
				schematest.NewTypes(nil, schematest.WithFreeForm(true)),
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, true, result.AdditionalProperties.IsFreeForm())
			},
		},
		{
			name: "patch overwrite additionalProperties schema",
			schemas: []*schema.Schema{
				schematest.NewTypes(nil, schematest.WithAdditionalProperties(schematest.New("string"))),
				schematest.NewTypes(nil, schematest.WithAdditionalProperties(schematest.New("integer"))),
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.NotNil(t, result.AdditionalProperties.Ref)
				require.Equal(t, schema.Types{"string", "integer"}, result.AdditionalProperties.Type)
			},
		},
		{
			name: "patch minProperties",
			schemas: []*schema.Schema{
				{},
				{MinProperties: toIntP(3)},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, 3, *result.MinProperties)
			},
		},
		{
			name: "patch overwrite minProperties",
			schemas: []*schema.Schema{
				{MinProperties: toIntP(3)},
				{MinProperties: toIntP(5)},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, 5, *result.MinProperties)
			},
		},
		{
			name: "patch maxProperties",
			schemas: []*schema.Schema{
				{},
				{MaxProperties: toIntP(3)},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, 3, *result.MaxProperties)
			},
		},
		{
			name: "patch overwrite maxProperties",
			schemas: []*schema.Schema{
				{MaxProperties: toIntP(3)},
				{MaxProperties: toIntP(5)},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, 5, *result.MaxProperties)
			},
		},
		{
			name: "patch title",
			schemas: []*schema.Schema{
				{},
				{Title: "foo"},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, "foo", result.Title)
			},
		},
		{
			name: "patch overwrite title",
			schemas: []*schema.Schema{
				{Title: "bar"},
				{Title: "foo"},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, "foo", result.Title)
			},
		},
		{
			name: "patch description",
			schemas: []*schema.Schema{
				{},
				{Description: "foo"},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, "foo", result.Description)
			},
		},
		{
			name: "patch overwrite description",
			schemas: []*schema.Schema{
				{Description: "bar"},
				{Description: "foo"},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, "foo", result.Description)
			},
		},
		{
			name: "patch default",
			schemas: []*schema.Schema{
				{},
				{Default: []string{"foo"}},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, []string{"foo"}, result.Default)
			},
		},
		{
			name: "patch overwrite default",
			schemas: []*schema.Schema{
				{Default: []string{"bar"}},
				{Default: []string{"foo"}},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, []string{"foo"}, result.Default)
			},
		},
		{
			name: "patch deprecated",
			schemas: []*schema.Schema{
				{},
				{Deprecated: true},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, true, result.Deprecated)
			},
		},
		{
			name: "patch overwrite default",
			schemas: []*schema.Schema{
				{Deprecated: true},
				{Deprecated: false},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, false, result.Deprecated)
			},
		},
		{
			name: "patch examples",
			schemas: []*schema.Schema{
				{},
				{Examples: []schema.Example{{"foo"}}},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, []schema.Example{{"foo"}}, result.Examples)
			},
		},
		{
			name: "patch overwrite examples",
			schemas: []*schema.Schema{
				{Examples: []schema.Example{{"bar"}}},
				{Examples: []schema.Example{{"foo"}}},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, []schema.Example{{"foo"}}, result.Examples)
			},
		},
		{
			name: "patch contentMediaType",
			schemas: []*schema.Schema{
				{},
				{ContentMediaType: "foo"},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, "foo", result.ContentMediaType)
			},
		},
		{
			name: "patch overwrite contentMediaType",
			schemas: []*schema.Schema{
				{ContentMediaType: "foo"},
				{ContentMediaType: "bar"},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, "bar", result.ContentMediaType)
			},
		},
		{
			name: "patch contentEncoding",
			schemas: []*schema.Schema{
				{},
				{ContentEncoding: "foo"},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, "foo", result.ContentEncoding)
			},
		},
		{
			name: "patch overwrite contentEncoding",
			schemas: []*schema.Schema{
				{ContentEncoding: "foo"},
				{ContentEncoding: "bar"},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, "bar", result.ContentEncoding)
			},
		},
		{
			name: "patch definitions",
			schemas: []*schema.Schema{
				{},
				{Definitions: map[string]*schema.Schema{"foo": schematest.New("string")}},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, "string", result.Definitions["foo"].Type.String())
			},
		},
		{
			name: "patch overwrite definitions",
			schemas: []*schema.Schema{
				{Definitions: map[string]*schema.Schema{"foo": schematest.New("string")}},
				{Definitions: map[string]*schema.Schema{"foo": schematest.New("integer")}},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, "[string, integer]", result.Definitions["foo"].Type.String())
			},
		},
		{
			name: "patch $defs",
			schemas: []*schema.Schema{
				{},
				{Defs: map[string]*schema.Schema{"foo": schematest.New("string")}},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, "string", result.Defs["foo"].Type.String())
			},
		},
		{
			name: "patch overwrite $defs",
			schemas: []*schema.Schema{
				{Defs: map[string]*schema.Schema{"foo": schematest.New("string")}},
				{Defs: map[string]*schema.Schema{"foo": schematest.New("integer")}},
			},
			test: func(t *testing.T, result *schema.Schema) {
				require.Equal(t, "[string, integer]", result.Defs["foo"].Type.String())
			},
		},
	}

	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			s := tc.schemas[0]
			for _, p := range tc.schemas[1:] {
				s.Patch(p)
			}
			tc.test(t, s)
		})
	}
}

func TestSchema_Patch_DoesNotShareWithPatch(t *testing.T) {
	newPatch := func() *schema.Schema {
		return schematest.New("object",
			schematest.WithProperty("foo", schematest.New("string")),
			schematest.WithItemsNew(schematest.New("string")),
			schematest.WithAdditionalProperties(schematest.New("string")),
			schematest.WithContentSchema(schematest.New("object", schematest.WithProperty("id", schematest.New("integer")))),
			schematest.WithRequired("foo"),
			func(s *schema.Schema) {
				s.Definitions = map[string]*schema.Schema{"def": schematest.New("string")}
				s.Defs = map[string]*schema.Schema{"def": schematest.New("string")}
			},
		)
	}
	// changes everything the patch could share with the result
	change := func(s *schema.Schema) {
		s.Type[0] = "changed"
		s.Items.Type[0] = "changed"
		s.Properties.Get("foo").Type[0] = "changed"
		s.Properties.Set("added", schematest.New("string"))
		s.AdditionalProperties.Type[0] = "changed"
		s.ContentSchema.Type[0] = "changed"
		s.ContentSchema.Properties.Get("id").Type[0] = "changed"
		s.Required[0] = "changed"
		s.Definitions["def"].Type[0] = "changed"
		s.Definitions["added"] = schematest.New("string")
		s.Defs["def"].Type[0] = "changed"
		s.Defs["added"] = schematest.New("string")
	}

	testcases := []struct {
		name   string
		target *schema.Schema
	}{
		{name: "patch is adopted by an empty schema", target: &schema.Schema{}},
		{
			name: "patch adds to a schema that has other values",
			target: schematest.New("object",
				schematest.WithProperty("other", schematest.New("string")),
				schematest.WithItemsNew(schematest.New("string")),
				schematest.WithAdditionalProperties(schematest.New("string")),
				schematest.WithContentSchema(schematest.New("object", schematest.WithProperty("other", schematest.New("string")))),
				func(s *schema.Schema) {
					s.Definitions = map[string]*schema.Schema{"other": schematest.New("string")}
					s.Defs = map[string]*schema.Schema{"other": schematest.New("string")}
				},
			),
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			patch := newPatch()

			tc.target.Patch(patch)
			change(tc.target)

			require.Equal(t, newPatch(), patch)
		})
	}
}

func TestSchemas_Patch_DoesNotShareWithPatch(t *testing.T) {
	newPatch := func() *schema.Schemas {
		s := &schema.Schemas{}
		s.Set("foo", schematest.New("string"))
		return s
	}
	target := &schema.Schemas{}
	target.Set("other", schematest.New("string"))
	patch := newPatch()

	target.Patch(patch)
	target.Get("foo").Type[0] = "changed"

	require.Equal(t, newPatch(), patch)
}

// newCyclicNode builds the graph Parse leaves behind for a schema that refers to
// itself (node.properties.child: $ref node): the resolved reference shares the
// properties of node, so node.Properties -> child -> child.Properties == node.Properties.
func newCyclicNode() *schema.Schema {
	props := &schema.Schemas{}
	props.Set("name", schematest.New("string"))
	node := schematest.New("object", schematest.WithTitle("node"))
	node.Properties = props
	props.Set("child", &schema.Schema{Type: schema.Types{"object"}, Properties: props})
	return node
}

// Two files with the same title that both define the same recursive schema are merged.
// Until this is fixed, Patch recurses forever: fatal error "stack overflow" (not recoverable,
// it aborts the whole test binary).
func TestSchema_Patch_CyclicSchemaIntoCyclicSchema(t *testing.T) {
	s := newCyclicNode()

	s.Patch(newCyclicNode())

	child := s.Properties.Get("child")
	require.NotNil(t, child)
	require.Equal(t, "string", s.Properties.Get("name").Type.String())
	require.Same(t, s.Properties, child.Properties)
}

// The target cycles over one schema, the patch over two, both with the same keys:
// the pairs (node, a) and (node, b) recur. The properties of the longer cycle must
// still reach the target.
func TestSchema_Patch_CyclesOfDifferentLength(t *testing.T) {
	s := newCyclicNode()

	aProps := &schema.Schemas{}
	a := &schema.Schema{Type: schema.Types{"object"}, Properties: aProps}
	bProps := &schema.Schemas{}
	b := &schema.Schema{Type: schema.Types{"object"}, Properties: bProps}
	aProps.Set("name", schematest.New("string"))
	aProps.Set("child", b)
	bProps.Set("extra", schematest.New("integer"))
	bProps.Set("child", a)

	s.Patch(a)

	require.Equal(t, "string", s.Properties.Get("name").Type.String())
	require.Equal(t, "integer", s.Properties.Get("extra").Type.String())
	require.NotNil(t, s.Properties.Get("child"))
}
