package schema_test

import (
	"encoding/json"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/providers/openapi/schema"
	"mokapi/schema/json/generator"
	jsonschema "mokapi/schema/json/schema"
	"testing"

	"github.com/brianvoe/gofakeit/v7"
	"github.com/stretchr/testify/require"
)

// A schema that is its own child is converted once. A stack overflow can't be recovered from, so each case runs
// in a process of its own.
func TestConvertToJsonSchema_SchemaThatIsItsOwnChild(t *testing.T) {
	testcases := []struct {
		keyword string
		link    func(s *schema.Schema)
		child   func(s *jsonschema.Schema) *jsonschema.Schema
	}{
		{"items", func(s *schema.Schema) { s.Items = s }, func(s *jsonschema.Schema) *jsonschema.Schema { return s.Items }},
		{"unevaluatedItems", func(s *schema.Schema) { s.UnevaluatedItems = s }, func(s *jsonschema.Schema) *jsonschema.Schema { return s.UnevaluatedItems }},
		{"contains", func(s *schema.Schema) { s.Contains = s }, func(s *jsonschema.Schema) *jsonschema.Schema { return s.Contains }},
		{"unevaluatedProperties", func(s *schema.Schema) { s.UnevaluatedProperties = s }, func(s *jsonschema.Schema) *jsonschema.Schema { return s.UnevaluatedProperties }},
		{"propertyNames", func(s *schema.Schema) { s.PropertyNames = s }, func(s *jsonschema.Schema) *jsonschema.Schema { return s.PropertyNames }},
		{"not", func(s *schema.Schema) { s.Not = s }, func(s *jsonschema.Schema) *jsonschema.Schema { return s.Not }},
		{"contentSchema", func(s *schema.Schema) { s.ContentSchema = s }, func(s *jsonschema.Schema) *jsonschema.Schema { return s.ContentSchema }},
		{"if", func(s *schema.Schema) { s.If = s }, func(s *jsonschema.Schema) *jsonschema.Schema { return s.If }},
		{"then", func(s *schema.Schema) { s.Then = s }, func(s *jsonschema.Schema) *jsonschema.Schema { return s.Then }},
		{"else", func(s *schema.Schema) { s.Else = s }, func(s *jsonschema.Schema) *jsonschema.Schema { return s.Else }},
	}

	for _, tc := range testcases {
		t.Run(tc.keyword, func(t *testing.T) {
			if !dynamictest.RunInChildProcess(t) {
				return
			}
			s := &schema.Schema{}
			tc.link(s)

			js := schema.ConvertToJsonSchema(s)

			require.Same(t, js, tc.child(js))
		})
	}
}

// $defs and definitions are converted like any other child.
func TestConvertToJsonSchema_SchemaThatIsItsOwnDefinition(t *testing.T) {
	testcases := []struct {
		keyword string
		link    func(s *schema.Schema)
		child   func(s *jsonschema.Schema) *jsonschema.Schema
	}{
		{"definitions", func(s *schema.Schema) { s.Definitions = map[string]*schema.Schema{"self": s} }, func(s *jsonschema.Schema) *jsonschema.Schema { return s.Definitions["self"] }},
		{"defs", func(s *schema.Schema) { s.Defs = map[string]*schema.Schema{"self": s} }, func(s *jsonschema.Schema) *jsonschema.Schema { return s.Defs["self"] }},
	}

	for _, tc := range testcases {
		t.Run(tc.keyword, func(t *testing.T) {
			if !dynamictest.RunInChildProcess(t) {
				return
			}
			s := &schema.Schema{}
			tc.link(s)

			js := schema.ConvertToJsonSchema(s)

			require.Same(t, js, tc.child(js))
		})
	}
}

// A converted schema is the schema it was converted from: when a property leads back to it, the JSON output and
// the index stop there, as for a JSON schema, and not one level later.
func TestConvertToJsonSchema_RecursiveSchemaStopsWhereItReturns(t *testing.T) {
	const doc = "    A: {type: object, properties: {name: {type: string}, child: {$ref: '#/not/properties/A'}}}\n"
	js := schema.ConvertToJsonSchema(parseDocument(t, circleDocument(doc, "A")).Sub)

	t.Run("json", func(t *testing.T) {
		b, err := json.Marshal(js)

		require.NoError(t, err)
		require.JSONEq(t, `{"type":"object","properties":{"name":{"type":"string"},"child":{"$ref":"#/not/properties/A","description":"circular reference"}}}`, string(b))
	})

	t.Run("index", func(t *testing.T) {
		d := jsonschema.NewIndexData(js)

		require.Len(t, d.Children, 2)
		require.Empty(t, d.Children["child"].Children)
	})
}

// An array that refers to itself in a file ends the generation, as it does for a JSON schema. The circle leaves
// the items out. If the array needs items, there is no finite value.
func TestGenerator_ArrayThatRefersToItself(t *testing.T) {
	const a = "{$ref: '#/not/properties/A'}"
	const wrapped = "{allOf: [" + a + ", {description: x}]}"
	testcases := []struct {
		name   string
		schema string
		test   func(t *testing.T, v any, err error)
	}{
		{"items", "{type: array, items: " + a + "}", requireNestedArrays},
		{"items in allOf with a description", "{type: array, items: " + wrapped + "}", requireNestedArrays},
		{"minItems", "{type: array, minItems: 1, items: " + a + "}", requireRecursionError},
		{"minItems and items in allOf with a description", "{type: array, minItems: 1, items: " + wrapped + "}", requireRecursionError},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			if !dynamictest.RunInChildProcess(t) {
				return
			}
			s := parseDocument(t, circleDocument("    A: "+tc.schema+"\n", "A")).Sub
			// with this seed the array isn't empty
			gofakeit.Seed(1)
			generator.Seed(1)

			var v any
			var err error
			dynamictest.RequireEnds(t, func() {
				v, err = schema.CreateValue(s)
			})

			tc.test(t, v, err)
		})
	}
}

func requireNestedArrays(t *testing.T, v any, err error) {
	require.NoError(t, err)
	require.IsType(t, []any{}, v)
	require.NotEmpty(t, v)
	for _, item := range v.([]any) {
		require.Equal(t, []any{}, item)
	}
}

func requireRecursionError(t *testing.T, _ any, err error) {
	require.ErrorContains(t, err, "recursion in object path found but schema does not allow null")
}

// The copies of a schema are the same schema, other schemas are not, whatever else the conversion changes.
func TestConvertToJsonSchema_Identity(t *testing.T) {
	const doc = "    A: {type: object, properties: {name: {type: string}}}\n    B: {type: object, properties: {name: {type: string}}}\n"
	root := parseDocument(t, circleDocument(doc, "A")).Sub
	other := parseDocument(t, circleDocument(doc, "B")).Sub

	t.Run("copy", func(t *testing.T) {
		require.Equal(t, schema.ConvertToJsonSchema(root).Identity(), schema.ConvertToJsonSchema(root.Clone()).Identity())
	})

	t.Run("another schema", func(t *testing.T) {
		require.NotEqual(t, schema.ConvertToJsonSchema(root).Identity(), schema.ConvertToJsonSchema(other).Identity())
	})

	t.Run("nullable", func(t *testing.T) {
		nullable := root.Clone()
		nullable.Nullable = toBoolP(true)

		require.Equal(t, schema.ConvertToJsonSchema(root).Identity(), schema.ConvertToJsonSchema(nullable).Identity())
	})
}
