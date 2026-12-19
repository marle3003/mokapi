package parser_test

import (
	"mokapi/js/mokapi"
	"mokapi/schema/json/parser"
	"mokapi/schema/json/schema"
	"mokapi/schema/json/schema/schematest"
	"mokapi/sortedmap"
	"testing"

	"github.com/dop251/goja"
	"github.com/stretchr/testify/require"
)

func TestParser_ParseObject(t *testing.T) {
	testcases := []struct {
		name   string
		data   any
		schema *schema.Schema
		test   func(t *testing.T, v any, err error)
	}{
		{
			name:   "expect object but got integer",
			data:   12,
			schema: schematest.New("object"),
			test: func(t *testing.T, v any, err error) {
				require.EqualError(t, err, "Validation error count 1:\n\t- #/type: invalid type, expected object but got integer")
			},
		},
		{
			name:   "null but not nullable",
			data:   nil,
			schema: schematest.New("object"),
			test: func(t *testing.T, v any, err error) {
				require.EqualError(t, err, "Validation error count 1:\n\t- #/type: invalid type, expected object but got null")
			},
		},
		{
			name:   "property invalid type",
			data:   map[string]any{"foo": 1234},
			schema: schematest.New("object", schematest.WithProperty("foo", schematest.New("string"))),
			test: func(t *testing.T, v any, err error) {
				require.EqualError(t, err, "Validation error count 1:\n\t- #/foo/type: invalid type, expected string but got integer")
			},
		},
		{
			name: "two properties invalid type",
			data: map[string]any{"foo": 1234, "bar": 1234},
			schema: schematest.New("object",
				schematest.WithProperty("foo", schematest.New("string")),
				schematest.WithProperty("bar", schematest.New("string")),
			),
			test: func(t *testing.T, v any, err error) {
				require.EqualError(t, err, "Validation error count 2:\n\t- #/foo/type: invalid type, expected string but got integer\n\t- #/bar/type: invalid type, expected string but got integer")
			},
		},
		{
			name: "string property not present",
			data: map[string]any{},
			schema: schematest.New("object",
				schematest.WithProperty("foo", schematest.New("string")),
			),
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
			},
		},
		{
			name: "property with default",
			data: map[string]any{},
			schema: schematest.New("object",
				schematest.WithProperty("foo", schematest.New("string", schematest.WithDefault("bar"))),
			),
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"foo": "bar"}, v)
			},
		},
		{
			name: "pattern properties error",
			data: map[string]any{"S_25": 1234},
			schema: schematest.New("object",
				schematest.WithPatternProperty("^S_", schematest.New("string")),
			),
			test: func(t *testing.T, v any, err error) {
				require.EqualError(t, err, "Validation error count 1:\n\t- #/patternProperties/^S_/type: invalid type, expected string but got integer")
			},
		},
		{
			name: "pattern properties",
			data: map[string]any{"S_25": "foo"},
			schema: schematest.New("object",
				schematest.WithPatternProperty("^S_", schematest.New("string")),
			),
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"S_25": "foo"}, v)
			},
		},
		{
			name: "pattern properties with additional properties false should return error when not matching",
			data: map[string]any{"foo": "bar"},
			schema: schematest.New("object",
				schematest.WithPatternProperty("^S_", schematest.New("string")),
				schematest.WithFreeForm(false),
			),
			test: func(t *testing.T, v any, err error) {
				require.EqualError(t, err, "Validation error count 1:\n\t- #/additionalProperties: property 'foo' not defined and the schema does not allow additional properties")
			},
		},
		{
			name: "pattern properties with additional properties valid",
			data: map[string]any{"S_123": "bar"},
			schema: schematest.New("object",
				schematest.WithPatternProperty("^S_", schematest.New("string")),
				schematest.WithFreeForm(false),
			),
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"S_123": "bar"}, v)
			},
		},
		{
			name: "additional properties true",
			data: map[string]any{"foo": "bar"},
			schema: schematest.New("object",
				schematest.WithFreeForm(true),
			),
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"foo": "bar"}, v)
			},
		},
		{
			name: "additional properties string error",
			data: map[string]any{"number2": 1234},
			schema: schematest.New("object",
				schematest.WithProperty("number", schematest.New("number")),
				schematest.WithAdditionalProperties(schematest.New("string")),
			),
			test: func(t *testing.T, v any, err error) {
				require.EqualError(t, err, "Validation error count 1:\n\t- #/additionalProperties/number2/type: invalid type, expected string but got integer")
			},
		},
		{
			name: "additional properties string",
			data: map[string]any{"foo": "bar"},
			schema: schematest.New("object",
				schematest.WithProperty("number", schematest.New("number")),
				schematest.WithAdditionalProperties(schematest.New("string")),
			),
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"foo": "bar"}, v)
			},
		},
		{
			name: "additional properties combination with properties and patternProperties",
			data: map[string]any{"builtin": 42},
			schema: schematest.New("object",
				schematest.WithProperty("builtin", schematest.New("number")),
				schematest.WithPatternProperty("^S_", schematest.New("string")),
				schematest.WithPatternProperty("^I_", schematest.New("integer")),
				schematest.WithAdditionalProperties(schematest.New("string")),
			),
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"builtin": float64(42)}, v)
			},
		},
		{
			name: "additional properties combination with properties and patternProperties, not match regex but string",
			data: map[string]any{"keyword": "value"},
			schema: schematest.New("object",
				schematest.WithProperty("builtin", schematest.New("number")),
				schematest.WithPatternProperty("^S_", schematest.New("string")),
				schematest.WithPatternProperty("^I_", schematest.New("integer")),
				schematest.WithAdditionalProperties(schematest.New("string")),
			),
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"keyword": "value"}, v)
			},
		},
		{
			name: "additional properties combination with properties and patternProperties, must be a string",
			data: map[string]any{"keyword": 42},
			schema: schematest.New("object",
				schematest.WithProperty("builtin", schematest.New("number")),
				schematest.WithPatternProperty("^S_", schematest.New("string")),
				schematest.WithPatternProperty("^I_", schematest.New("integer")),
				schematest.WithAdditionalProperties(schematest.New("string")),
			),
			test: func(t *testing.T, v any, err error) {
				require.EqualError(t, err, "Validation error count 1:\n\t- #/additionalProperties/keyword/type: invalid type, expected string but got integer")
			},
		},
		{
			name: "required string error",
			data: map[string]any{},
			schema: schematest.New("object",
				schematest.WithProperty("foo", schematest.New("string")),
				schematest.WithRequired("foo")),
			test: func(t *testing.T, v any, err error) {
				require.EqualError(t, err, "Validation error count 1:\n\t- #/required: required properties are missing: foo")
			},
		},
		{
			name: "required string but it is empty",
			data: map[string]any{"foo": ""},
			schema: schematest.New("object",
				schematest.WithProperty("foo", schematest.New("string")),
				schematest.WithRequired("foo")),
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"foo": ""}, v)
			},
		},
		{
			name: "propertyNames error",
			data: map[string]any{"1_foo": ""},
			schema: schematest.New("object",
				schematest.WithPropertyNames(schematest.NewTypes(nil, schematest.WithPattern("^[a-z]+"))),
			),
			test: func(t *testing.T, v any, err error) {
				require.EqualError(t, err, "Validation error count 1:\n\t- #/propertyNames/pattern: string '1_foo' does not match regex pattern '^[a-z]+'")
			},
		},
		{
			name: "propertyNames",
			data: map[string]any{"foo": ""},
			schema: schematest.New("object",
				schematest.WithPropertyNames(schematest.NewTypes(nil, schematest.WithPattern("^[a-z]+"))),
			),
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"foo": ""}, v)
			},
		},
		{
			name: "minProperties error",
			data: map[string]any{"foo": ""},
			schema: schematest.New("object",
				schematest.WithMinProperties(2),
			),
			test: func(t *testing.T, v any, err error) {
				require.EqualError(t, err, "Validation error count 1:\n\t- #/minProperties: property count 1 is less than minimum count of 2")
			},
		},
		{
			name: "minProperties",
			data: map[string]any{"foo": ""},
			schema: schematest.New("object",
				schematest.WithMinProperties(1),
			),
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"foo": ""}, v)
			},
		},
		{
			name: "maxProperties error",
			data: map[string]any{"foo": "", "bar": ""},
			schema: schematest.New("object",
				schematest.WithMaxProperties(1),
			),
			test: func(t *testing.T, v any, err error) {
				require.EqualError(t, err, "Validation error count 1:\n\t- #/maxProperties: property count 2 exceeds maximum count of 1")
			},
		},
		{
			name: "maxProperties",
			data: map[string]any{"foo": ""},
			schema: schematest.New("object",
				schematest.WithMaxProperties(1),
			),
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"foo": ""}, v)
			},
		},
		{
			name:   "const error",
			schema: schematest.New("object", schematest.WithConst(map[string]any{"foo": "bar"})),
			data:   map[string]any{"foo": "foobar"},
			test: func(t *testing.T, v any, err error) {
				require.EqualError(t, err, "Validation error count 1:\n\t- #/const: value '{foo: foobar}' does not match const '{foo: bar}'")
			},
		},
		{
			name:   "const",
			schema: schematest.New("object", schematest.WithConst(map[string]any{"foo": "bar"})),
			data:   map[string]any{"foo": "bar"},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"foo": "bar"}, v)
			},
		},
		{
			name:   "dependentRequired error",
			schema: schematest.New("object", schematest.WithDependentRequired("foo", "bar")),
			data:   map[string]any{"foo": "foobar"},
			test: func(t *testing.T, v any, err error) {
				require.EqualError(t, err, "Validation error count 1:\n\t- #/dependentRequired: dependencies for property 'foo' failed: missing required keys: bar.")
			},
		},
		{
			name:   "dependentRequired",
			schema: schematest.New("object", schematest.WithDependentRequired("foo", "bar")),
			data:   map[string]any{"foo": "foobar", "bar": 12},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"foo": "foobar", "bar": 12}, v)
			},
		},
		{
			name: "dependentSchemas error",
			schema: schematest.New("object",
				schematest.WithDependentSchemas("foo",
					schematest.NewTypes(nil,
						schematest.WithProperty("bar", schematest.New("string")),
						schematest.WithRequired("bar"),
					),
				),
			),
			data: map[string]any{"foo": "foobar"},
			test: func(t *testing.T, v any, err error) {
				require.EqualError(t, err, "Validation error count 1:\n\t- #/dependentSchemas/foo/required: required properties are missing: bar")
			},
		},
		{
			name: "dependentSchemas",
			schema: schematest.New("object",
				schematest.WithDependentSchemas("foo",
					schematest.NewTypes(nil,
						schematest.WithProperty("bar", schematest.New("string")),
						schematest.WithRequired("bar"),
					),
				),
			),
			data: map[string]any{"foo": "foobar", "bar": "123"},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"foo": "foobar", "bar": "123"}, v)
			},
		},
		{
			name: "if-then then error",
			schema: schematest.New("object",
				schematest.WithIf(
					schematest.NewTypes(nil,
						schematest.WithProperty("foo", schematest.NewTypes(nil, schematest.WithConst("bar"))),
					),
				),
				schematest.WithThen(
					schematest.NewTypes(nil,
						schematest.WithProperty("bar", schematest.New("string", schematest.WithPattern("[0-9]+"))),
					),
				),
			),
			data: map[string]any{"foo": "bar", "bar": "abc"},
			test: func(t *testing.T, v any, err error) {
				require.EqualError(t, err, "Validation error count 1:\n\t- #/then/bar/pattern: does not match schema: string 'abc' does not match regex pattern '[0-9]+'")
			},
		},
		{
			name: "if-then if=false",
			schema: schematest.New("object",
				schematest.WithIf(
					schematest.NewTypes(nil,
						schematest.WithProperty("foo", schematest.NewTypes(nil, schematest.WithConst("bar"))),
					),
				),
				schematest.WithThen(
					schematest.NewTypes(nil,
						schematest.WithProperty("bar", schematest.New("string", schematest.WithPattern("[0-9]+"))),
					),
				),
			),
			data: map[string]any{"foo": "bar2", "bar": "abc"},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"foo": "bar2", "bar": "abc"}, v)
			},
		},
		{
			name: "if-then",
			schema: schematest.New("object",
				schematest.WithIf(
					schematest.NewTypes(nil,
						schematest.WithProperty("foo", schematest.NewTypes(nil, schematest.WithConst("bar"))),
					),
				),
				schematest.WithThen(
					schematest.NewTypes(nil,
						schematest.WithProperty("bar", schematest.New("string", schematest.WithPattern("[0-9]+"))),
					),
				),
			),
			data: map[string]any{"foo": "bar", "bar": "123"},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"foo": "bar", "bar": "123"}, v)
			},
		},
		{
			name: "if-else else error",
			schema: schematest.New("object",
				schematest.WithIf(
					schematest.NewTypes(nil,
						schematest.WithProperty("foo", schematest.NewTypes(nil, schematest.WithConst("bar"))),
					),
				),
				schematest.WithElse(
					schematest.NewTypes(nil,
						schematest.WithProperty("zzz", schematest.New("string", schematest.WithPattern("[0-9]+"))),
					),
				),
			),
			data: map[string]any{"foo": "bar2", "zzz": "abc"},
			test: func(t *testing.T, v any, err error) {
				require.EqualError(t, err, "Validation error count 1:\n\t- #/else/zzz/pattern: does not match schema: string 'abc' does not match regex pattern '[0-9]+'")
			},
		},
		{
			name: "if-then if=true",
			schema: schematest.New("object",
				schematest.WithIf(
					schematest.NewTypes(nil,
						schematest.WithProperty("foo", schematest.NewTypes(nil, schematest.WithConst("bar"))),
					),
				),
				schematest.WithElse(
					schematest.NewTypes(nil,
						schematest.WithProperty("bar", schematest.New("string", schematest.WithPattern("[0-9]+"))),
					),
				),
			),
			data: map[string]any{"foo": "bar", "bar": "abc"},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"foo": "bar", "bar": "abc"}, v)
			},
		},
		{
			name: "if-else if=true",
			schema: schematest.New("object",
				schematest.WithIf(
					schematest.NewTypes(nil,
						schematest.WithProperty("foo", schematest.NewTypes(nil, schematest.WithConst("bar"))),
					),
				),
				schematest.WithElse(
					schematest.NewTypes(nil,
						schematest.WithProperty("bar", schematest.New("string", schematest.WithPattern("[0-9]+"))),
					),
				),
			),
			data: map[string]any{"foo": "bar", "bar": "abc"},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"foo": "bar", "bar": "abc"}, v)
			},
		},
		{
			name: "unevaluatedProperties",
			schema: schematest.NewTypes(nil,
				schematest.WithAllOf(
					schematest.New("object",
						schematest.WithAllOf(schematest.New("object",
							schematest.WithProperty("city", schematest.New("string")),
						)),
					),
				),
				schematest.WithProperty("type", schematest.NewTypes(nil, schematest.WithEnumValues("residential", "business"))),
				schematest.WithRequired("type"),
				schematest.WithUnevaluatedProperties(schematest.NewBool(false)),
			),
			data: map[string]any{"type": "residential", "city": "Washington"},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
			},
		},
		{
			name: "parse from JavaScript shared value",
			schema: schematest.NewTypes(nil,
				schematest.WithProperty("type", schematest.NewTypes(nil, schematest.WithEnumValues("residential", "business"))),
				schematest.WithRequired("type"),
			),
			data: func() any {
				vm := goja.New()
				v := vm.ToValue(map[string]any{"type": "residential"})
				return mokapi.NewSharedValue(v, vm)
			}(),
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"type": "residential"}, v)
			},
		},
		{
			name: "parse struct with private fields",
			schema: schematest.NewTypes(nil,
				schematest.WithProperty("bar", schematest.New("string")),
				schematest.WithRequired("bar"),
			),
			data: func() any {
				return &struct {
					foo string
					Bar string
				}{
					foo: "bar",
					Bar: "abc",
				}
			}(),
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"bar": "abc"}, v)
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			p := &parser.Parser{Schema: tc.schema, ValidateAdditionalProperties: true}

			// test as map and as sorted map if data is a map
			if m, ok := tc.data.(map[string]any); ok {

				t.Run("map", func(t *testing.T) {
					v, err := p.Parse(tc.data)
					tc.test(t, v, err)
				})

				t.Run("sorted map", func(t *testing.T) {
					sm := sortedmap.NewLinkedHashMap()
					for key, val := range m {
						sm.Set(key, val)
					}
					v, err := p.Parse(sm)
					tc.test(t, v, err)
				})
			} else {
				v, err := p.Parse(tc.data)
				tc.test(t, v, err)
			}
		})
	}
}

func TestParser_PartialObjects(t *testing.T) {
	person := func(opts ...schematest.SchemaOptions) *schema.Schema {
		return schematest.New("object", append([]schematest.SchemaOptions{
			schematest.WithProperty("name", schematest.New("string")),
			schematest.WithProperty("age", schematest.New("integer")),
			schematest.WithRequired("name", "age"),
		}, opts...)...)
	}

	testcases := []struct {
		name    string
		partial bool
		schema  *schema.Schema
		data    map[string]any
		err     string
	}{
		{
			name:    "top level required is skipped",
			partial: true,
			schema:  person(),
			data:    map[string]any{"name": "Rex"},
		},
		{
			name:   "strict mode reports missing required",
			schema: person(),
			data:   map[string]any{"name": "Rex"},
			err:    "Validation error count 1:\n\t- #/required: required properties are missing: age",
		},
		{
			name:    "wrong type is still reported",
			partial: true,
			schema:  person(),
			data:    map[string]any{"name": 12},
			err:     "Validation error count 1:\n\t- #/name/type: invalid type, expected string but got integer",
		},
		{
			name:    "enum is still validated",
			partial: true,
			schema: schematest.New("object",
				schematest.WithProperty("status", schematest.New("string", schematest.WithEnumValues("open", "closed"))),
				schematest.WithRequired("status", "id"),
			),
			data: map[string]any{"status": "pending"},
			err:  "Validation error count 1:\n\t- #/status/enum: value 'pending' does not match one in the enumeration [open, closed]",
		},
		{
			name:    "type error in nested array item",
			partial: true,
			schema: schematest.New("object",
				schematest.WithProperty("items", schematest.New("array",
					schematest.WithItemsNew(schematest.New("object",
						schematest.WithProperty("qty", schematest.New("integer")),
						schematest.WithRequired("qty", "sku"),
					)))),
			),
			data: map[string]any{"items": []any{map[string]any{"qty": "two"}}},
			err:  "Validation error count 1:\n\t- #/items/items/0/qty/type: invalid type, expected integer but got string",
		},
		{
			name:    "additional properties are still reported",
			partial: true,
			schema:  person(schematest.WithFreeForm(false)),
			data:    map[string]any{"name": "Rex", "foo": 1},
			err:     "Validation error count 1:\n\t- #/additionalProperties: property 'foo' not defined and the schema does not allow additional properties",
		},
		{
			name:    "nested object",
			partial: true,
			schema:  schematest.New("object", schematest.WithProperty("owner", person()), schematest.WithRequired("owner")),
			data:    map[string]any{"owner": map[string]any{"name": "Jane"}},
		},
		{
			name:    "object in array",
			partial: true,
			schema:  schematest.New("array", schematest.WithItemsNew(person())),
		},
		{
			name:    "allOf",
			partial: true,
			schema: schematest.NewAllOf(
				person(),
				schematest.New("object", schematest.WithProperty("id", schematest.New("integer")), schematest.WithRequired("id")),
			),
			data: map[string]any{"name": "Rex"},
		},
		{
			name:    "anyOf",
			partial: true,
			schema:  schematest.NewAny(person()),
			data:    map[string]any{"name": "Rex"},
		},
		{
			name:    "dependentRequired is skipped",
			partial: true,
			schema:  schematest.New("object", schematest.WithDependentRequired("foo", "bar")),
			data:    map[string]any{"foo": "foobar"},
		},
		{
			name:   "strict mode reports dependentRequired",
			schema: schematest.New("object", schematest.WithDependentRequired("foo", "bar")),
			data:   map[string]any{"foo": "foobar"},
			err:    "Validation error count 1:\n\t- #/dependentRequired: dependencies for property 'foo' failed: missing required keys: bar.",
		},
		{
			name:    "required in if stays a condition",
			partial: true,
			schema: schematest.New("object",
				schematest.WithIf(schematest.New("object", schematest.WithRequired("a"))),
				schematest.WithThen(schematest.New("object", schematest.WithProperty("b", schematest.New("string")), schematest.WithRequired("b"))),
			),
			data: map[string]any{},
		},
		{
			name:    "then is relaxed",
			partial: true,
			schema: schematest.New("object",
				schematest.WithIf(schematest.New("object", schematest.WithRequired("a"))),
				schematest.WithThen(schematest.New("object", schematest.WithRequired("b"))),
			),
			data: map[string]any{"a": 1},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			p := &parser.Parser{Schema: tc.schema, ValidateAdditionalProperties: true, PartialObjects: tc.partial}

			var data any = tc.data
			if tc.schema.Type.IsArray() {
				data = []any{map[string]any{"name": "Rex"}, map[string]any{"age": 3}}
			}
			_, err := p.Parse(data)
			if tc.err == "" {
				require.NoError(t, err)
			} else {
				require.EqualError(t, err, tc.err)
			}
		})
	}
}
