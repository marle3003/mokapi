package schema_test

import (
	"encoding/json"
	"fmt"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/schema/json/generator"
	"mokapi/schema/json/parser"
	"mokapi/schema/json/schema"
	"mokapi/schema/json/schema/schematest"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestParse(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T)
	}{
		{
			name: "recursion",
			test: func(t *testing.T) {
				s := schematest.New("object",
					schematest.WithDescription("root"),
					schematest.WithProperty("name", schematest.New("string")),
					schematest.WithProperty("children",
						schematest.New("array", schematest.WithItemsRef("#")),
					),
				)

				err := s.Parse(dynamictest.NewConfig(s), &dynamictest.Reader{})

				require.NoError(t, err)
				children := s.Properties.Get("children")
				require.Equal(t, s.Description, children.Items.Description)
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
			name: "$ref inside contentSchema is resolved",
			test: func(t *testing.T) {
				s := parse(t, `
type: string
contentMediaType: application/json
contentSchema:
  $ref: '#/$defs/chunk'
$defs:
  chunk:
    type: object
    properties:
      content:
        type: string
`)

				require.Equal(t, "object", s.ContentSchema.Type.String())
				require.Equal(t, "string", s.ContentSchema.Properties.Get("content").Type.String())
			},
		},
		{
			name: "unresolvable $ref inside contentSchema returns error",
			test: func(t *testing.T) {
				s := schematest.New("string",
					schematest.WithContentMediaType("application/json"),
					schematest.WithContentSchema(&schema.Schema{
						Reference: dynamic.Reference[*schema.Schema]{Ref: "https://example.com/schemas/missing"},
					}),
				)

				err := s.Parse(dynamictest.NewConfig(s), &dynamictest.Reader{})
				require.Error(t, err)
				require.Contains(t, err.Error(), "https://example.com/schemas/missing")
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
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			tc.test(t)
		})
	}
}

// Schemas that refer to each other in a circle are as complete at every depth as at the first one,
// whatever the circle passes through.
func TestParse_CircleOfSchemas(t *testing.T) {
	for _, container := range dynamictest.RingContainers {
		for _, link := range dynamictest.RingLinks {
			for size := 1; size <= 4; size++ {
				t.Run(fmt.Sprintf("%v in %v, %v schemas", link, container.Name, size), func(t *testing.T) {
					s := parse(t, container.Document(link, size))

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
			s := parse(t, fmt.Sprintf(`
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
		{"search index", func(t *testing.T) {
			idx := schema.NewIndexData(a)
			require.Contains(t, idx.Children, "next")
			require.Contains(t, idx.Children["next"].Children, "next")
		}},
		{"generator", func(t *testing.T) {
			v, err := generator.New(&generator.Request{Schema: a})
			require.NoError(t, err)
			require.NotNil(t, v)
		}},
		{"validation of a value that is as deep as the schemas", func(t *testing.T) {
			p := &parser.Parser{Schema: a}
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
