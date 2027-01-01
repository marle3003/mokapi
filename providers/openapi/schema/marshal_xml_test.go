package schema_test

import (
	"mokapi/config/dynamic"
	"mokapi/media"
	"mokapi/providers/openapi/schema"
	"mokapi/providers/openapi/schema/schematest"
	"mokapi/sortedmap"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMarshal_Xml(t *testing.T) {
	testcases := []struct {
		name   string
		data   func() interface{}
		schema *schema.Schema
		test   func(t *testing.T, s string, err error)
	}{
		{
			name: "no schema",
			data: func() interface{} {
				return 4
			},
			schema: nil,
			test: func(t *testing.T, s string, err error) {
				require.EqualError(t, err, "failed to marshal XML: no schema provided")
			},
		},
		{
			name: "no xml name",
			data: func() interface{} {
				return 4
			},
			schema: schematest.New("integer"),
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, "<data>4</data>", s)
			},
		},
		{
			name: "root name from xml.name",
			data: func() interface{} {
				return 4
			},
			schema: schematest.New("integer", schematest.WithXml(&schema.Xml{Name: "foo"})),
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, "<foo>4</foo>", s)
			},
		},
		{
			name: "root name from reference name",
			data: func() interface{} {
				return 4
			},
			schema: &schema.Schema{Reference: dynamic.Reference[*schema.Schema]{Ref: "#/components/schemas/foo"}, Sub: schematest.New("integer")},
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, "<foo>4</foo>", s)
			},
		},
		{
			name: "root name from $id",
			data: func() interface{} {
				return 4
			},
			schema: schematest.New("integer", schematest.WithId("/foo")),
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, "<foo>4</foo>", s)
			},
		},
		{
			name: "namespace",
			data: func() interface{} {
				return 4
			},
			schema: schematest.New("integer",
				schematest.WithXml(&schema.Xml{
					Name:      "foo",
					Namespace: "https://foo.bar",
				})),
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, `<foo xmlns="https://foo.bar">4</foo>`, s)
			},
		},
		{
			name: "prefix",
			data: func() interface{} {
				return 4
			},
			schema: schematest.New("integer",
				schematest.WithXml(&schema.Xml{
					Name:      "foo",
					Prefix:    "ns",
					Namespace: "https://foo.bar",
				})),
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, `<ns:foo xmlns:ns="https://foo.bar">4</ns:foo>`, s)
			},
		},
		{
			name: "prefix & namespace",
			data: func() interface{} {
				return 4
			},
			schema: schematest.New("integer",
				schematest.WithXml(&schema.Xml{
					Name:   "foo",
					Prefix: "ns",
				})),
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, `<ns:foo>4</ns:foo>`, s)
			},
		},
		{
			name: "wrapped but not array",
			data: func() interface{} {
				return 4
			},
			schema: schematest.New("integer",
				schematest.WithXml(&schema.Xml{
					Name:    "foo",
					Wrapped: new(true),
				})),
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, `<foo>4</foo>`, s)
			},
		},
		{
			name: "string",
			data: func() interface{} {
				return "bar"
			},
			schema: schematest.New("string",
				schematest.WithXml(&schema.Xml{
					Name: "foo",
				})),
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, `<foo>bar</foo>`, s)
			},
		},
		{
			name: "string escape",
			data: func() interface{} {
				return "<bar>"
			},
			schema: schematest.New("string",
				schematest.WithXml(&schema.Xml{
					Name: "foo",
				})),
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, `<foo>&lt;bar&gt;</foo>`, s)
			},
		},
		{
			name: "number",
			data: func() interface{} {
				return 4.7
			},
			schema: schematest.New("number",
				schematest.WithXml(&schema.Xml{
					Name: "foo",
				})),
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, `<foo>4.7</foo>`, s)
			},
		},
		{
			name: "integer",
			data: func() interface{} {
				return 4
			},
			schema: schematest.New("integer",
				schematest.WithXml(&schema.Xml{
					Name: "foo",
				})),
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, `<foo>4</foo>`, s)
			},
		},
		{
			name: "boolean",
			data: func() interface{} {
				return true
			},
			schema: schematest.New("boolean",
				schematest.WithXml(&schema.Xml{
					Name: "foo",
				})),
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, `<foo>true</foo>`, s)
			},
		},
		{
			name: "array",
			data: func() interface{} {
				return []interface{}{1, 2, 3}
			},
			schema: schematest.New("array",
				schematest.WithItems("integer"),
				schematest.WithXml(&schema.Xml{
					Name:    "foo",
					Wrapped: new(true),
				})),
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, `<foo><foo>1</foo><foo>2</foo><foo>3</foo></foo>`, s)
			},
		},
		{
			name: "array without XML name",
			data: func() interface{} {
				return []interface{}{1, 2, 3}
			},
			schema: schematest.New("array",
				schematest.WithItems("integer", schematest.WithXml(&schema.Xml{Name: "item"})),
			),
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, `<data><item>1</item><item>2</item><item>3</item></data>`, s)
			},
		},
		{
			name: "array with different item name",
			data: func() interface{} {
				return []interface{}{1, 2, 3}
			},
			schema: schematest.New("array",
				schematest.WithItems("integer", schematest.WithXml(
					&schema.Xml{
						Name: "item",
					},
				)),
				schematest.WithXml(&schema.Xml{
					Name:    "foo",
					Wrapped: new(true),
				})),
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, `<foo><item>1</item><item>2</item><item>3</item></foo>`, s)
			},
		},
		{
			name: "data is not array",
			data: func() interface{} {
				return 4
			},
			schema: schematest.New("array",
				schematest.WithItems("integer"),
				schematest.WithXml(&schema.Xml{
					Name:    "foo",
					Wrapped: new(true),
				})),
			test: func(t *testing.T, s string, err error) {
				require.EqualError(t, err, "1 validation error:\n\t- /: expected array but got: 4 (type)")
			},
		},
		{
			name: "array items not defined",
			data: func() interface{} {
				return []interface{}{1, 2, 3}
			},
			schema: schematest.New("array",
				schematest.WithXml(&schema.Xml{
					Name:    "foo",
					Wrapped: new(true),
				})),
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, "<foo><foo>1</foo><foo>2</foo><foo>3</foo></foo>", s)
			},
		},
		{
			name: "array with nil item",
			data: func() interface{} {
				return []interface{}{"bar", nil}
			},
			schema: schematest.New("array",
				schematest.WithItems("string", schematest.IsNullable(true)),
				schematest.WithXml(&schema.Xml{
					Name:    "foo",
					Wrapped: new(true), // without wrapped results in invalid xml when on root
				})),
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, `<foo><foo>bar</foo></foo>`, s)
			},
		},
		{
			name: "array used in property",
			data: func() interface{} {
				return map[string]any{"foo": []any{1, 2, 3}}
			},
			schema: schematest.New("object",
				schematest.WithProperty("foo",
					schematest.New("array",
						schematest.WithItems("integer"),
					),
				),
			),
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, `<data><foo>1</foo><foo>2</foo><foo>3</foo></data>`, s)
			},
		},
		{
			name: "object from sortedmap",
			data: func() interface{} {
				m := sortedmap.NewLinkedHashMap()
				m.Set("id", 123)
				m.Set("title", "foo")
				m.Set("x", "2023")
				m.Set("author", "bar")
				return m
			},
			schema: schematest.New("object",
				schematest.WithXml(&schema.Xml{Name: "book"}),
				schematest.WithProperty("id", schematest.New("integer", schematest.WithXml(&schema.Xml{Attribute: new(true)}))),
				schematest.WithProperty("title", schematest.New("string",
					schematest.WithXml(&schema.Xml{
						Attribute: new(true),
						Prefix:    "ns",
					}),
				)),
				schematest.WithProperty("x", schematest.New("integer",
					schematest.WithXml(&schema.Xml{
						Attribute: new(true),
						Name:      "year",
					}),
				)),
				schematest.WithProperty("author", schematest.New("string"))),
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, `<book id="123" ns:title="foo" year="2023"><author>bar</author></book>`, s)
			},
		},
		{
			name: "object with map and empty schema",
			data: func() interface{} {
				var i interface{}
				i = map[string]interface{}{
					"id":     123,
					"title":  "foo",
					"x":      "2023",
					"author": "bar",
					"foo":    nil,
				}
				return []interface{}{i}
			},
			schema: schematest.New("", schematest.WithXml(&schema.Xml{Name: "root"})),
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Len(t, s, 74)
				require.True(t, strings.HasPrefix(s, "<root>"))
				require.True(t, strings.HasSuffix(s, "</root>"))
				require.Contains(t, s, "<id>123</id>")
				require.Contains(t, s, "<title>foo</title>")
				require.Contains(t, s, "<x>2023</x>")
				require.Contains(t, s, "<author>bar</author>")
			},
		},
		{
			name: "nil object",
			data: func() interface{} {
				return nil
			},
			schema: schematest.New("object",
				schematest.IsNullable(true),
				schematest.WithXml(&schema.Xml{Name: "book"}),
				schematest.WithProperty("id", schematest.New("integer", schematest.WithXml(&schema.Xml{Attribute: new(true)}))),
				schematest.WithProperty("title", schematest.New("string",
					schematest.WithXml(&schema.Xml{
						Attribute: new(true),
						Prefix:    "ns",
					}),
				)),
				schematest.WithProperty("author", schematest.New("string"))),
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, `<book></book>`, s)
			},
		},
		{
			name: "object with nil properties",
			data: func() interface{} {
				m := sortedmap.NewLinkedHashMap()
				m.Set("id", 123)
				m.Set("title", nil)
				m.Set("author", nil)
				return m
			},
			schema: schematest.New("object",
				schematest.WithXml(&schema.Xml{Name: "book"}),
				schematest.WithProperty("id", schematest.New("integer", schematest.WithXml(&schema.Xml{Attribute: new(true)}))),
				schematest.WithProperty("title", schematest.New("string", schematest.IsNullable(true),
					schematest.WithXml(&schema.Xml{
						Attribute: new(true),
						Prefix:    "ns",
					}),
				)),
				schematest.WithProperty("author", schematest.New("string", schematest.IsNullable(true)))),
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, `<book id="123"></book>`, s)
			},
		},
		{
			name: "additionalProperties with object schema",
			data: func() interface{} {
				return map[string]any{"foo": map[string]any{"bar": 1}}
			},
			schema: schematest.New("object",
				schematest.WithXml(&schema.Xml{Name: "root"}),
				schematest.WithAdditionalProperties(
					schematest.New("object", schematest.WithProperty("bar", schematest.New("integer"))),
				),
			),
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, `<root><foo><bar>1</bar></foo></root>`, s)
			},
		},
		{
			name: "free-form object without schema for nested object",
			data: func() interface{} {
				return map[string]any{"foo": map[string]any{"bar": 1}}
			},
			schema: schematest.New("object", schematest.WithXml(&schema.Xml{Name: "root"})),
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, `<root><foo><bar>1</bar></foo></root>`, s)
			},
		},
		{
			name: "free-form object with array of objects without schema",
			data: func() interface{} {
				return map[string]any{"foo": []any{map[string]any{"bar": 1}}}
			},
			schema: schematest.New("object", schematest.WithXml(&schema.Xml{Name: "root"})),
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, `<root><foo><bar>1</bar></foo></root>`, s)
			},
		},
		{
			name: "array of objects without items schema",
			data: func() interface{} {
				return map[string]any{"foo": []any{map[string]any{"bar": 1}}}
			},
			schema: schematest.New("object",
				schematest.WithXml(&schema.Xml{Name: "root"}),
				schematest.WithProperty("foo", schematest.New("array")),
			),
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, `<root><foo><bar>1</bar></foo></root>`, s)
			},
		},
		{
			name: "additionalProperties with array of objects",
			data: func() interface{} {
				return map[string]any{"foo": []any{map[string]any{"bar": 1}}}
			},
			schema: schematest.New("object",
				schematest.WithXml(&schema.Xml{Name: "root"}),
				schematest.WithAdditionalProperties(
					schematest.New("array", schematest.WithItems("object", schematest.WithProperty("bar", schematest.New("integer")))),
				),
			),
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, `<root><foo><bar>1</bar></foo></root>`, s)
			},
		},
		{
			name: "nested object defined in allOf",
			data: func() interface{} {
				return map[string]any{"foo": map[string]any{"bar": 1}}
			},
			schema: schematest.New("object",
				schematest.WithXml(&schema.Xml{Name: "root"}),
				schematest.AllOf(schematest.New("object", schematest.WithProperty("foo", schematest.New("object", schematest.WithProperty("bar", schematest.New("integer")))))),
			),
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, `<root><foo><bar>1</bar></foo></root>`, s)
			},
		},
		{
			name: "nested object defined in anyOf",
			data: func() interface{} {
				return map[string]any{"foo": map[string]any{"bar": 1}}
			},
			schema: schematest.New("object",
				schematest.WithXml(&schema.Xml{Name: "root"}),
				schematest.Any(schematest.New("object", schematest.WithProperty("foo", schematest.New("object", schematest.WithProperty("bar", schematest.New("integer")))))),
			),
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, `<root><foo><bar>1</bar></foo></root>`, s)
			},
		},
		{
			name: "nested object defined in oneOf",
			data: func() interface{} {
				return map[string]any{"foo": map[string]any{"bar": 1}}
			},
			schema: schematest.New("object",
				schematest.WithXml(&schema.Xml{Name: "root"}),
				schematest.OneOf(schematest.New("object", schematest.WithProperty("foo", schematest.New("object", schematest.WithProperty("bar", schematest.New("integer")))))),
			),
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, `<root><foo><bar>1</bar></foo></root>`, s)
			},
		},
		{
			name: "additionalProperties with xml name",
			data: func() interface{} {
				return map[string]any{"foo": map[string]any{"bar": 1}}
			},
			schema: schematest.New("object",
				schematest.WithXml(&schema.Xml{Name: "root"}),
				schematest.WithAdditionalProperties(
					schematest.New("object",
						schematest.WithXml(&schema.Xml{Name: "entry"}),
						schematest.WithProperty("bar", schematest.New("integer")),
					),
				),
			),
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, `<root><entry><bar>1</bar></entry></root>`, s)
			},
		},
		{
			name: "additionalProperties with xml attribute",
			data: func() interface{} {
				return map[string]any{"foo": "v"}
			},
			schema: schematest.New("object",
				schematest.WithXml(&schema.Xml{Name: "root"}),
				schematest.WithAdditionalProperties(
					schematest.New("string", schematest.WithXml(&schema.Xml{Attribute: new(true)})),
				),
			),
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, `<root foo="v"></root>`, s)
			},
		},
		{
			name: "additionalProperties with wrapped array",
			data: func() interface{} {
				return map[string]any{"foo": []any{1, 2}}
			},
			schema: schematest.New("object",
				schematest.WithXml(&schema.Xml{Name: "root"}),
				schematest.WithAdditionalProperties(
					schematest.New("array",
						schematest.WithItems("integer"),
						schematest.WithXml(&schema.Xml{Wrapped: new(true)}),
					),
				),
			),
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, `<root><foo><foo>1</foo><foo>2</foo></foo></root>`, s)
			},
		},
		{
			name: "property keeps its own schema when additionalProperties has one",
			data: func() interface{} {
				return map[string]any{"foo": 1}
			},
			schema: schematest.New("object",
				schematest.WithXml(&schema.Xml{Name: "root"}),
				schematest.WithProperty("foo", schematest.New("integer", schematest.WithXml(&schema.Xml{Name: "own"}))),
				schematest.WithAdditionalProperties(
					schematest.New("integer", schematest.WithXml(&schema.Xml{Name: "fallback"})),
				),
			),
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, `<root><own>1</own></root>`, s)
			},
		},
		{
			name: "property that matches patternProperties is not an additional property",
			data: func() interface{} {
				return map[string]any{"x-foo": map[string]any{"bar": 1}}
			},
			schema: schematest.New("object",
				schematest.WithXml(&schema.Xml{Name: "root"}),
				schematest.WithPatternProperty("^x-",
					schematest.New("object", schematest.WithProperty("bar", schematest.New("integer"))),
				),
				schematest.WithAdditionalProperties(
					schematest.New("string", schematest.WithXml(&schema.Xml{Attribute: new(true)})),
				),
			),
			test: func(t *testing.T, s string, err error) {
				require.NoError(t, err)
				require.Equal(t, `<root><x-foo><bar>1</bar></x-foo></root>`, s)
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			b, err := tc.schema.Marshal(tc.data(), media.ParseContentType("application/xml"))
			tc.test(t, string(b), err)
		})
	}
}
