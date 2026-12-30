package schema_test

import (
	"encoding/json"
	"fmt"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/providers/openapi/schema"
	"mokapi/providers/openapi/schema/schematest"
	"mokapi/schema/json/parser"
	jsonSchema "mokapi/schema/json/schema"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestJson_Structuring(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T)
	}{
		{
			name: "JSON pointer",
			test: func(t *testing.T) {
				reader := &dynamictest.Reader{
					Data: map[string]*dynamic.Config{
						"https://example.com/schemas/address": dynamictest.NewConfig(schematest.New("object",
							schematest.WithProperty("street_address", schematest.New("string")),
						)),
					},
				}
				r := &dynamic.Reference[schema.Schema]{Ref: "https://example.com/schemas/address#/properties/street_address"}
				s, err := r.Resolve(dynamictest.NewConfig(&schema.Schema{}), reader)
				require.NoError(t, err)
				require.Equal(t, "string", s.Type.String())
			},
		},
		{
			name: "$anchor",
			test: func(t *testing.T) {
				reader := &dynamictest.Reader{
					Data: map[string]*dynamic.Config{
						"https://example.com/schemas/address": dynamictest.NewConfig(schematest.New("object",
							schematest.WithProperty("street_address",
								schematest.New("string", schematest.WithAnchor("street_address"))),
						), dynamictest.WithInfo(dynamictest.NewConfigInfo(dynamictest.WithUrl("https://example.com/schemas/address")))),
					},
				}

				person := dynamictest.NewConfig(&schema.Schema{Reference: dynamic.Reference[*schema.Schema]{Ref: "https://example.com/schemas/address#street_address"}}, dynamictest.WithInfo(dynamictest.NewConfigInfo(dynamictest.WithUrl("https://example.com/schemas/person"))))
				person.OpenScope("")

				err := person.Data().(*schema.Schema).Parse(person, reader)
				require.NoError(t, err)

				require.NoError(t, err)
				require.Equal(t, "string", person.Data().(*schema.Schema).Type.String())
			},
		},
		{
			name: "$anchor with $id",
			test: func(t *testing.T) {
				reader := &dynamictest.Reader{
					Data: map[string]*dynamic.Config{
						"https://example.com/schema/billing-address": dynamictest.NewConfig(schematest.New("object",
							schematest.WithId("https://example.com/schema/address"),
							schematest.WithProperty("street_address",
								schematest.New("string", schematest.WithAnchor("street_address"))),
						), dynamictest.WithInfo(dynamictest.NewConfigInfo(dynamictest.WithUrl("https://example.com/schema/billing-address")))),
					},
				}

				person := dynamictest.NewConfig(&schema.Schema{Reference: dynamic.Reference[*schema.Schema]{Ref: "https://example.com/schema/billing-address#street_address"}}, dynamictest.WithInfo(dynamictest.NewConfigInfo(dynamictest.WithUrl("https://example.com/schema/billing-address"))))

				err := person.Data().(*schema.Schema).Parse(person, reader)
				require.NoError(t, err)

				require.NoError(t, err)
				require.Equal(t, "string", person.Data().(*schema.Schema).Type.String())
			},
		},
		{
			name: "$anchor not in same scope",
			test: func(t *testing.T) {
				reader := &dynamictest.Reader{}

				person := dynamictest.NewConfig(schematest.New("object",
					schematest.WithId("https://example.com/schemas/person"),
					schematest.WithPropertyRef("foo", "#foo"),
					schematest.WithDef("foo",
						schematest.New("string",
							schematest.WithId("https://example.com/schemas/foo"),
							schematest.WithAnchor("foo"),
						),
					),
				), dynamictest.WithInfo(dynamictest.NewConfigInfo(dynamictest.WithUrl("https://example.com/schemas/person"))))

				err := person.Data().(*schema.Schema).Parse(person, reader)

				require.EqualError(t, err, "parse schema 'foo' failed: resolve reference '#foo' failed: name 'foo' not found in scope 'https://example.com/schemas/person'")
			},
		},
		{
			name: "relative to $id",
			test: func(t *testing.T) {
				reader := &dynamictest.Reader{
					Data: map[string]*dynamic.Config{
						"https://example.com/schemas/address": dynamictest.NewConfig(schematest.New("object",
							schematest.WithProperty("street_address", schematest.New("string")),
						)),
					},
				}

				cfg := dynamictest.NewConfig(&schema.Schema{Id: "https://example.com/schemas/customer"})

				r := &dynamic.Reference[schema.Schema]{Ref: "/schemas/address"}
				s, err := r.Resolve(cfg, reader)
				require.NoError(t, err)
				require.NotNil(t, r)
				require.Equal(t, "object", s.Type.String())
			},
		},
		{
			name: "$defs",
			test: func(t *testing.T) {
				s := schematest.New("object",
					schematest.WithPropertyRef("first_name", "#/$defs/name"),
					schematest.WithDef("name", schematest.New("string")),
				)

				err := s.Parse(dynamictest.NewConfig(s), &dynamictest.Reader{})

				require.NoError(t, err)
				require.Equal(t, "string", s.Properties.Get("first_name").Type.String())
			},
		},
		{
			name: "$ref using in referenced file",
			test: func(t *testing.T) {
				reader := &dynamictest.Reader{
					Data: map[string]*dynamic.Config{
						"/bar.json": {
							Info: dynamictest.NewConfigInfo(dynamictest.WithUrl("/bar.json")),
							Raw: []byte(`{
"$defs": { "items": { "type": "integer" } },
"type": "array",
"items": { "$ref": "#/$defs/items" }
}`),
						},
					},
				}

				foo := dynamictest.NewConfig(&schema.Schema{
					Reference: dynamic.Reference[*schema.Schema]{Ref: "/bar.json"},
				}, dynamictest.WithInfo(dynamictest.NewConfigInfo(dynamictest.WithUrl("/foo.json"))))

				err := foo.Data().(*schema.Schema).Parse(foo, reader)
				require.NoError(t, err)

				require.NoError(t, err)
				require.Equal(t, "integer", foo.Data().(*schema.Schema).Items.Type.String())
			},
		},
		{
			name: "recursion",
			test: func(t *testing.T) {
				s := schematest.New("object",
					schematest.WithProperty("name", schematest.New("string")),
					schematest.WithProperty("children",
						schematest.New("array", schematest.WithItemsRef("#")),
					),
				)

				err := s.Parse(dynamictest.NewConfig(s), &dynamictest.Reader{})

				require.NoError(t, err)
				children := s.Properties.Get("children")
				require.Equal(t, s, children.Items.Sub)
			},
		},
		{
			name: "recursion using $def",
			test: func(t *testing.T) {
				data := `
$defs:
  a:
    $ref: #/$defs/b
  b:
    $ref: '#'
$ref: '#/$defs/a'
`
				var s *schema.Schema
				err := yaml.Unmarshal([]byte(data), &s)
				require.NoError(t, err)

				err = s.Parse(dynamictest.NewConfig(s), &dynamictest.Reader{})
				require.NoError(t, err)
				require.Equal(t, "empty schema", s.String())
			},
		},
		{
			name: "self-recursion",
			test: func(t *testing.T) {
				data := `
$defs:
  a:
    properties:
      part:
        $ref: '#/$defs/a'
$ref: '#/$defs/a'
`
				var s *schema.Schema
				err := yaml.Unmarshal([]byte(data), &s)
				require.NoError(t, err)

				err = s.Parse(dynamictest.NewConfig(s), &dynamictest.Reader{})
				require.NoError(t, err)
				require.Equal(t, "schema properties=[part]", s.String())
			},
		},
		{
			name: "generic list of strings",
			test: func(t *testing.T) {
				reader := &dynamictest.Reader{
					Data: map[string]*dynamic.Config{
						"https://example.com/schemas/list-of-t": {
							Info: dynamictest.NewConfigInfo(dynamictest.WithUrl("https://example.com/schemas/list-of-t")),
							Raw: []byte(`{
"$defs": { "content": { "$dynamicAnchor": "T", "not": true } },
"type": "array",
"items": { "$dynamicRef": "#T" }
}`),
						},
					},
				}

				person := dynamictest.NewConfig(&schema.Schema{
					Defs: map[string]*schema.Schema{
						"string-items": {
							DynamicAnchor: "T",
							Type:          jsonSchema.Types{"string"},
						},
					},
					Reference: dynamic.Reference[*schema.Schema]{Ref: "https://example.com/schemas/list-of-t"},
				}, dynamictest.WithInfo(dynamictest.NewConfigInfo(dynamictest.WithUrl("https://example.com/schemas/list-of-string"))))

				err := person.Data().(*schema.Schema).Parse(person, reader)
				require.NoError(t, err)

				require.NoError(t, err)
				require.Equal(t, "string", person.Data().(*schema.Schema).Items.Type.String())
			},
		},
		{
			name: "parsing twice with $refs",
			test: func(t *testing.T) {
				reader := &dynamictest.Reader{
					Data: map[string]*dynamic.Config{
						"https://example.com/schemas/foo": {
							Info: dynamictest.NewConfigInfo(dynamictest.WithUrl("https://example.com/schemas/foo")),
							Raw: []byte(`{
"$defs": { "items": { "type": "integer" } },
"type": "array",
"items": { "$ref": "#/$defs/items" },
}`),
						},
					},
				}

				person := dynamictest.NewConfig(&schema.Schema{
					Reference: dynamic.Reference[*schema.Schema]{Ref: "https://example.com/schemas/foo"},
				}, dynamictest.WithInfo(dynamictest.NewConfigInfo(dynamictest.WithUrl("https://example.com/schemas/bar"))))

				// 1. parsing
				err := person.Data().(*schema.Schema).Parse(person, reader)
				require.NoError(t, err)

				// 2. parsing
				err = person.Data().(*schema.Schema).Parse(person, reader)

				require.NoError(t, err)
				require.Equal(t, "integer", person.Data().(*schema.Schema).Items.Type.String())
			},
		},
		{
			name: "oneOf with $ref is resolved",
			test: func(t *testing.T) {
				reader := &dynamictest.Reader{
					Data: map[string]*dynamic.Config{
						"https://example.com/schemas/address": dynamictest.NewConfig(schematest.New("string")),
					},
				}

				cfg := dynamictest.NewConfig(&schema.Schema{
					OneOf: []*schema.Schema{
						{Reference: dynamic.Reference[*schema.Schema]{Ref: "https://example.com/schemas/address"}},
						schematest.New("integer"),
					},
				})

				err := cfg.Data().(*schema.Schema).Parse(cfg, reader)
				require.NoError(t, err)

				oneOf := cfg.Data().(*schema.Schema).OneOf
				require.Equal(t, "string", oneOf[0].Type.String())
				require.Equal(t, "integer", oneOf[1].Type.String())
			},
		},
		{
			name: "$ref inside contentSchema is resolved",
			test: func(t *testing.T) {
				cfg := dynamictest.NewConfig(schematest.New("string",
					schematest.WithContentMediaType("application/json"),
					schematest.WithContentSchema(&schema.Schema{
						Reference: dynamic.Reference[*schema.Schema]{Ref: "#/$defs/chunk"},
					}),
					func(s *schema.Schema) {
						s.Defs = map[string]*schema.Schema{"chunk": schematest.New("object")}
					},
				))

				err := cfg.Data().(*schema.Schema).Parse(cfg, &dynamictest.Reader{})
				require.NoError(t, err)
				require.Equal(t, "object", cfg.Data().(*schema.Schema).ContentSchema.Type.String())
			},
		},
		{
			name: "unresolvable $ref inside contentSchema returns error",
			test: func(t *testing.T) {
				cfg := dynamictest.NewConfig(schematest.New("string",
					schematest.WithContentMediaType("application/json"),
					schematest.WithContentSchema(&schema.Schema{
						Reference: dynamic.Reference[*schema.Schema]{Ref: "https://example.com/schemas/missing"},
					}),
				))

				err := cfg.Data().(*schema.Schema).Parse(cfg, &dynamictest.Reader{})
				require.Error(t, err)
				require.Contains(t, err.Error(), "https://example.com/schemas/missing")
			},
		},
		{
			name: "oneOf with unresolvable $ref returns error",
			test: func(t *testing.T) {
				cfg := dynamictest.NewConfig(&schema.Schema{
					OneOf: []*schema.Schema{
						{Reference: dynamic.Reference[*schema.Schema]{Ref: "https://example.com/schemas/missing"}},
					},
				})

				err := cfg.Data().(*schema.Schema).Parse(cfg, &dynamictest.Reader{})
				require.Error(t, err)
				require.Contains(t, err.Error(), "https://example.com/schemas/missing")
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tc.test(t)
		})
	}
}

// parseDocument parses a schema file as the parse hook of a file does.
func parseDocument(t *testing.T, data string) *schema.Schema {
	t.Helper()
	var s *schema.Schema
	require.NoError(t, yaml.Unmarshal([]byte(data), &s))
	require.NoError(t, s.Parse(dynamictest.NewConfig(s), &dynamictest.Reader{}))
	return s
}

// Schemas that refer to each other in a circle are as complete at every depth as at the first one,
// whatever the circle passes through.
func TestParse_CircleOfSchemas(t *testing.T) {
	for _, container := range dynamictest.RingContainers {
		for _, link := range dynamictest.RingLinks {
			for size := 1; size <= 4; size++ {
				t.Run(fmt.Sprintf("%v in %v, %v schemas", link, container.Name, size), func(t *testing.T) {
					s := parseDocument(t, container.Document(link, size))

					schematest.RequireRing(t, s, link)
				})
			}
		}
	}
}

// A circle can lead through a name for a schema: the schema that refers to the name is as complete as the
// others, although the name has its schema applied only after the circle is closed.
func TestParse_CircleThroughAName(t *testing.T) {
	for _, link := range dynamictest.RingLinks {
		t.Run(string(link), func(t *testing.T) {
			s := parseDocument(t, fmt.Sprintf(`
not:
  properties:
    Name: {$ref: '#/not/properties/Schema'}
    Schema: %v
$ref: '#/not/properties/Name'
`, link.Schema("#/not/properties/Name")))

			schematest.RequireRing(t, s, link)
		})
	}
}

// What walks through a schema ends if the schemas refer to each other in a circle, and each depth is as
// complete as the first one. A circle of two schemas passes through the properties, which a copy of a schema
// used to cut off after a few levels.
func TestSchema_CircleOfTwoSchemasEndsEveryWalker(t *testing.T) {
	const link = dynamictest.LinkProperty
	a := schematest.NewRing(link, 2)

	testcases := []struct {
		name string
		test func(t *testing.T)
	}{
		{"String", func(t *testing.T) {
			require.Equal(t, "schema type=object properties=[id, next]", a.String())
		}},
		{"JSON", func(t *testing.T) {
			b, err := json.Marshal(a)
			require.NoError(t, err)
			require.Contains(t, string(b), "circular reference")
		}},
		{"YAML", func(t *testing.T) {
			b, err := yaml.Marshal(a)
			require.NoError(t, err)
			require.Contains(t, string(b), "circular reference")
		}},
		{"conversion to a JSON schema", func(t *testing.T) {
			c := schema.ConvertToJsonSchema(a)
			require.Equal(t, "schema type=object properties=[id, next]", c.String())
			_, err := json.Marshal(c)
			require.NoError(t, err)
		}},
		{"Clone", func(t *testing.T) {
			schematest.RequireRing(t, a.Clone(), link)
		}},
		{"Patch into an empty schema", func(t *testing.T) {
			s := &schema.Schema{}
			s.Patch(a)
			schematest.RequireRing(t, s, link)
		}},
		{"Patch into a copy of itself", func(t *testing.T) {
			s := a.Clone()
			s.Patch(a)
			schematest.RequireRing(t, s, link)
		}},
		{"generator", func(t *testing.T) {
			v, err := schema.CreateValue(a)
			require.NoError(t, err)
			require.NotNil(t, v)
		}},
		{"validation of a value that is as deep as the schemas", func(t *testing.T) {
			p := &parser.Parser{Schema: schema.ConvertToJsonSchema(a)}
			node := func(id any, next map[string]any) map[string]any { return map[string]any{"id": id, "next": next} }
			deep := node("1", node("2", node("3", node("4", node("5", node("6", node("7", nil)))))))

			_, err := p.Parse(deep)
			require.NoError(t, err)

			deep["next"].(map[string]any)["next"].(map[string]any)["next"].(map[string]any)["next"].(map[string]any)["id"] = 5
			_, err = p.Parse(deep)
			require.Error(t, err, "the wrong id five levels deep")
		}},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			dynamictest.RequireEnds(t, func() { tc.test(t) })
		})
	}
}
