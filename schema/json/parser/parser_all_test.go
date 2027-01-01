package parser_test

import (
	"mokapi/schema/json/parser"
	"mokapi/schema/json/schema"
	"mokapi/schema/json/schema/schematest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParser_ParseAll(t *testing.T) {
	testcases := []struct {
		name   string
		data   any
		schema *schema.Schema
		test   func(t *testing.T, v any, err error)
	}{
		{
			name:   "AllOf empty",
			data:   12,
			schema: schematest.NewAllOf(),
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, int64(12), v)
			},
		},
		{
			name:   "AllOf with one matching type",
			data:   12,
			schema: schematest.NewAllOf(schematest.New("integer")),
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, int64(12), v)
			},
		},
		{
			name: "AllOf with two matching type",
			data: 12,
			schema: schematest.NewAllOf(
				schematest.New("integer"),
				schematest.New("integer", schematest.WithMaximum(12)),
			),
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, int64(12), v)
			},
		},
		{
			name: "AllOf with two types one is empty",
			data: 12,
			schema: schematest.NewAllOf(
				schematest.New("integer"),
				schematest.NewTypes(nil),
			),
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, int64(12), v)
			},
		},
		{
			name: "AllOf with two matching type but not valid",
			data: 12,
			schema: schematest.NewAllOf(
				schematest.New("integer"),
				schematest.New("integer", schematest.WithMaximum(11)),
			),
			test: func(t *testing.T, v any, err error) {
				require.EqualError(t, err, "1 validation error:\n\t- /: does not match all schema (allOf)\n\t\t- /: integer 12 exceeds maximum value of 11 (maximum)")
			},
		},
		{
			name: "AllOf with two NOT matching type",
			data: 12,
			schema: schematest.NewAllOf(
				schematest.New("integer"),
				schematest.New("string"),
			),
			test: func(t *testing.T, v any, err error) {
				require.EqualError(t, err, "1 validation error:\n\t- /: does not match all schema (allOf)\n\t\t- /: invalid type, expected string but got integer (type)")
			},
		},
		{
			name: "object with nil schema",
			data: map[string]any{"foo": "bar"},
			schema: schematest.NewAllOf(
				nil,
				schematest.New("object", schematest.WithProperty("foo", schematest.New("string"))),
			),
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"foo": "bar"}, v)
			},
		},
		{
			name: "object with empty schema",
			data: map[string]any{"foo": "bar"},
			schema: schematest.NewAllOf(
				&schema.Schema{},
				schematest.New("object", schematest.WithProperty("foo", schematest.New("string"))),
			),
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"foo": "bar"}, v)
			},
		},
		{
			name: "object and integer",
			data: map[string]any{"foo": "bar"},
			schema: schematest.NewAllOf(
				schematest.New("integer"),
				schematest.New("object", schematest.WithProperty("foo", schematest.New("string"))),
			),
			test: func(t *testing.T, v any, err error) {
				require.EqualError(t, err, "1 validation error:\n\t- /: does not match all schema (allOf)\n\t\t- /: invalid type, expected integer but got object (type)")
			},
		},
		{
			name: "AllOf with two objects",
			data: map[string]any{
				"name": "carol",
				"age":  28,
			},
			schema: schematest.NewAllOf(
				schematest.New("object", schematest.WithProperty("name", schematest.New("string"))),
				schematest.New("object", schematest.WithProperty("age", schematest.New("integer"))),
			),
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"age": int64(28), "name": "carol"}, v)
			},
		},
		{
			name: "AllOf with two objects, one defines a property without type",
			data: map[string]any{
				"name": "carol",
				"age":  28,
			},
			schema: schematest.NewAllOf(
				schematest.New("object", schematest.WithProperty("name", schematest.New("string")), schematest.WithProperty("age", schematest.New(""))),
				schematest.New("object", schematest.WithProperty("age", schematest.New("integer"))),
			),
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"age": int64(28), "name": "carol"}, v)
			},
		},
		{
			name: "AllOf with two objects free-form false",
			data: map[string]any{
				"name": "foo",
				"age":  28,
			},
			schema: schematest.NewAllOf(
				schematest.New("object", schematest.WithProperty("name", schematest.New("string")), schematest.WithFreeForm(false)),
				schematest.New("object", schematest.WithProperty("age", schematest.New("integer")), schematest.WithFreeForm(false)),
			),
			test: func(t *testing.T, v any, err error) {
				require.EqualError(t, err, "1 validation error:\n\t- /: does not match all schema (allOf)\n\t\t- /age: property 'age' not defined and the schema does not allow additional properties (additionalProperties)\n\t\t- /name: property 'name' not defined and the schema does not allow additional properties (additionalProperties)")
			},
		},
		{
			name: "AllOf with two objects free-form false and errors - error message should contain free-form=false",
			data: map[string]any{
				"name": 12,
				"age":  "28",
			},
			schema: schematest.NewAllOf(
				schematest.New("object", schematest.WithProperty("name", schematest.New("string")), schematest.WithFreeForm(false)),
				schematest.New("object", schematest.WithProperty("age", schematest.New("integer")), schematest.WithFreeForm(false)),
			),
			test: func(t *testing.T, v any, err error) {
				require.EqualError(t, err, "1 validation error:\n\t- /: does not match all schema (allOf)\n\t\t- /name: invalid type, expected string but got integer (type)\n\t\t- /age: property 'age' not defined and the schema does not allow additional properties (additionalProperties)\n\t\t- /age: invalid type, expected integer but got string (type)\n\t\t- /name: property 'name' not defined and the schema does not allow additional properties (additionalProperties)")
			},
		},
		{
			name: "unevaluatedProperties",
			data: map[string]any{
				"name": "carol",
				"age":  28,
			},
			schema: schematest.NewAllOf(
				schematest.New("object",
					schematest.WithProperty("name", schematest.New("string")),
					schematest.WithUnevaluatedProperties(&schema.Schema{Boolean: toBoolP(false)}),
				),
				schematest.New("object", schematest.WithProperty("age", schematest.New("integer"))),
			),
			test: func(t *testing.T, v any, err error) {
				require.EqualError(t, err, "1 validation error:\n\t- /: does not match all schema (allOf)\n\t\t- /age: property age not successfully evaluated and schema does not allow unevaluated properties (unevaluatedProperties)")
			},
		},
		{
			name: "AllOf example from Spec: extending closed schema",
			schema: schematest.New("object",
				schematest.WithAllOf(
					schematest.New("object",
						schematest.WithProperty("street_address", schematest.New("string")),
						schematest.WithProperty("city", schematest.New("string")),
						schematest.WithProperty("state", schematest.New("string")),
						schematest.WithRequired("street_address", "city", "state"),
						schematest.WithFreeForm(false),
					),
				),
				schematest.WithProperty("type", schematest.NewTypes(nil, schematest.WithEnum([]any{"residential", "business"}))),
				schematest.WithRequired("type"),
			),
			data: map[string]any{
				"street_address": "1600 Pennsylvania Avenue NW",
				"city":           "Washington",
				"state":          "DC",
				"type":           "business",
			},
			test: func(t *testing.T, v any, err error) {
				require.EqualError(t, err, "1 validation error:\n\t- /: does not match all schema (allOf)\n\t\t- /type: property 'type' not defined and the schema does not allow additional properties (additionalProperties)")
			},
		},
		{
			name: "AllOf example from Spec: UnevaluatedProperties error",
			schema: schematest.New("object",
				schematest.WithAllOf(
					schematest.New("object",
						schematest.WithProperty("street_address", schematest.New("string")),
						schematest.WithProperty("city", schematest.New("string")),
						schematest.WithProperty("state", schematest.New("string")),
						schematest.WithRequired("street_address", "city", "state"),
					),
				),
				schematest.WithProperty("type", schematest.NewTypes(nil, schematest.WithEnum([]any{"residential", "business"}))),
				schematest.WithRequired("type"),
				schematest.WithUnevaluatedProperties(&schema.Schema{Boolean: toBoolP(false)}),
			),
			data: map[string]any{
				"street_address":                "1600 Pennsylvania Avenue NW",
				"city":                          "Washington",
				"state":                         "DC",
				"type":                          "business",
				"something that doesn't belong": "hi!",
			},
			test: func(t *testing.T, v any, err error) {
				require.EqualError(t, err, "1 validation error:\n\t- /something that doesn't belong: property something that doesn't belong not successfully evaluated and schema does not allow unevaluated properties (unevaluatedProperties)")
			},
		},
		{
			name: "AllOf example from Spec: UnevaluatedProperties",
			schema: schematest.New("object",
				schematest.WithAllOf(
					schematest.New("object",
						schematest.WithProperty("street_address", schematest.New("string")),
						schematest.WithProperty("city", schematest.New("string")),
						schematest.WithProperty("state", schematest.New("string")),
						schematest.WithRequired("street_address", "city", "state"),
					),
				),
				schematest.WithProperty("type", schematest.NewTypes(nil, schematest.WithEnum([]any{"residential", "business"}))),
				schematest.WithRequired("type"),
				schematest.WithUnevaluatedProperties(&schema.Schema{Boolean: toBoolP(false)}),
			),
			data: map[string]any{
				"street_address": "1600 Pennsylvania Avenue NW",
				"city":           "Washington",
				"state":          "DC",
				"type":           "business",
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
			},
		},
		{
			name: "UnevaluatedProperties must be string",
			schema: schematest.New("object",
				schematest.WithAllOf(
					schematest.New("object",
						schematest.WithProperty("street_address", schematest.New("string")),
						schematest.WithProperty("city", schematest.New("string")),
						schematest.WithProperty("state", schematest.New("string")),
						schematest.WithRequired("street_address", "city", "state"),
					),
				),
				schematest.WithProperty("type", schematest.NewTypes(nil, schematest.WithEnum([]any{"residential", "business"}))),
				schematest.WithRequired("type"),
				schematest.WithUnevaluatedProperties(schematest.New("string")),
			),
			data: map[string]any{
				"street_address":                "1600 Pennsylvania Avenue NW",
				"city":                          "Washington",
				"state":                         "DC",
				"type":                          "business",
				"something that doesn't belong": "hi!",
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"city": "Washington", "something that doesn't belong": "hi!", "state": "DC", "street_address": "1600 Pennsylvania Avenue NW", "type": "business"}, v)
			},
		},
		{
			name: "json-schema.org extending closed schema",
			schema: schematest.NewTypes(nil,
				schematest.WithAllOf(
					schematest.New("object",
						schematest.WithProperty("street_address", schematest.New("string")),
						schematest.WithProperty("city", schematest.New("string")),
						schematest.WithProperty("state", schematest.New("string")),
						schematest.WithRequired("street_address", "city", "state"),
						schematest.WithFreeForm(false),
					),
				),
				schematest.WithProperty("type", schematest.New("string", schematest.WithEnumValues("residential", "business"))),
				schematest.WithRequired("type"),
			),
			data: map[string]any{
				"street_address": "1600 Pennsylvania Avenue NW",
				"city":           "Washington",
				"state":          "DC",
				"type":           "residential",
			},
			test: func(t *testing.T, v any, err error) {
				require.EqualError(t, err, "1 validation error:\n\t- /: does not match all schema (allOf)\n\t\t- /type: property 'type' not defined and the schema does not allow additional properties (additionalProperties)")
			},
		},
		{
			name: "issue 1353",
			/*
				allOf:
					- type: object
					  properties:
						status:
							type: string
					  required:
						- status
					- type: object
					  oneOf:
						- type: object
						  properties:
							output:
								type: object
								properties:
									array:
										type: array
										minItems: 1
			*/
			schema: schematest.NewTypes(nil,
				schematest.WithAllOf(
					schematest.New("object",
						schematest.WithProperty("status", schematest.New("string")),
						schematest.WithRequired("status"),
					),
					schematest.New("object",
						schematest.WithOneOf(
							schematest.New("object",
								schematest.WithProperty("output", schematest.New("object",
									schematest.WithProperty("array",
										schematest.New("array",
											schematest.WithMinItems(1),
										),
									),
								)),
							),
						),
					),
				),
			),
			data: map[string]any{
				"status": "hello",
				"output": map[string]any{
					"array": []any{},
				},
			},
			test: func(t *testing.T, v any, err error) {
				require.Error(t, err)
				require.EqualError(t, err, "1 validation error:\n\t- /: does not match all schema (allOf)\n\t\t- /: valid against no schemas (oneOf)\n\t\t\t- /output/array: item count 0 is less than minimum count of 1 (minItems)")
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			p := &parser.Parser{Schema: tc.schema, ValidateAdditionalProperties: true}
			v, err := p.Parse(tc.data)
			tc.test(t, v, err)
		})
	}
}

func TestParser_AllOf_If_Then(t *testing.T) {
	// examples from https://json-schema.org/understanding-json-schema/reference/conditionals
	s := schematest.New("object",
		schematest.WithProperty("street_address", schematest.New("string")),
		schematest.WithProperty("country", schematest.NewTypes(nil,
			schematest.WithDefault("United States of America"),
			schematest.WithEnum([]any{"United States of America", "Canada", "Netherlands"}),
		)),
		schematest.WithAllOf(
			schematest.NewTypes(nil,
				schematest.WithIf(schematest.NewTypes(nil,
					schematest.WithProperty("country", schematest.NewTypes(nil, schematest.WithConst("United States of America"))),
				)),
				schematest.WithThen(schematest.NewTypes(nil,
					schematest.WithProperty("postal_code", schematest.NewTypes(nil, schematest.WithPattern("[0-9]{5}(-[0-9]{4})?"))),
				)),
			),
			schematest.NewTypes(nil,
				schematest.WithIf(schematest.NewTypes(nil,
					schematest.WithProperty("country", schematest.NewTypes(nil, schematest.WithConst("Canada"))),
				)),
				schematest.WithThen(schematest.NewTypes(nil,
					schematest.WithProperty("postal_code", schematest.NewTypes(nil, schematest.WithPattern("[A-Z][0-9][A-Z] [0-9][A-Z][0-9]"))),
				)),
			),
			schematest.NewTypes(nil,
				schematest.WithIf(schematest.NewTypes(nil,
					schematest.WithProperty("country", schematest.NewTypes(nil, schematest.WithConst("Netherlands"))),
				)),
				schematest.WithThen(schematest.NewTypes(nil,
					schematest.WithProperty("postal_code", schematest.NewTypes(nil, schematest.WithPattern("[0-9]{4} [A-Z]{2}"))),
				)),
			),
		),
	)

	testcases := []struct {
		name string
		d    any
		test func(t *testing.T, v any, err error)
	}{
		{
			name: "USA",
			d: map[string]any{
				"street_address": "1600 Pennsylvania Avenue NW",
				"country":        "United States of America",
				"postal_code":    "20500",
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
			},
		},
		{
			name: "no country",
			d: map[string]any{
				"street_address": "1600 Pennsylvania Avenue NW",
				"postal_code":    "20500",
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
			},
		},
		{
			name: "Canada",
			d: map[string]any{
				"street_address": "24 Sussex Drive",
				"country":        "Canada",
				"postal_code":    "K1M 1M4",
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
			},
		},
		{
			name: "Canada error",
			d: map[string]any{
				"street_address": "24 Sussex Drive",
				"country":        "Canada",
				"postal_code":    "10000",
			},
			test: func(t *testing.T, v any, err error) {
				require.EqualError(t, err, "1 validation error:\n\t- /: does not match all schema (allOf)\n\t\t- /postal_code: does not match schema: string '10000' does not match regex pattern '[A-Z][0-9][A-Z] [0-9][A-Z][0-9]' (pattern)")
			},
		},
		{
			name: "Netherlands",
			d: map[string]any{
				"street_address": "Adriaan Goekooplaan",
				"country":        "Netherlands",
				"postal_code":    "2517 JX",
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
			},
		},
		{
			name: "default error",
			d: map[string]any{
				"street_address": "1600 Pennsylvania Avenue NW",
				"postal_code":    "K1M 1M4",
			},
			test: func(t *testing.T, v any, err error) {
				require.EqualError(t, err, "1 validation error:\n\t- /: does not match all schema (allOf)\n\t\t- /postal_code: does not match schema: string 'K1M 1M4' does not match regex pattern '[0-9]{5}(-[0-9]{4})?' (pattern)")
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			p := &parser.Parser{Schema: s, ValidateAdditionalProperties: true}
			v, err := p.Parse(tc.d)
			tc.test(t, v, err)
		})
	}
}
