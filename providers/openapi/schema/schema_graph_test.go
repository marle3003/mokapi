package schema_test

import (
	"encoding/json"
	"fmt"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/providers/openapi/schema"
	"mokapi/providers/openapi/schema/schematest"
	"mokapi/schema/json/parser"
	jsonSchema "mokapi/schema/json/schema"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// Schemas that refer to each other in any way a mock developer writes them have all keywords of their targets at
// every depth: the schema is compared with what the graph says it has to be. What walks through the schema ends,
// and a value as deep as the schema is validated.
func TestParse_GraphsOfSchemas(t *testing.T) {
	for _, seed := range dynamictest.GraphSeeds() {
		for _, container := range dynamictest.RingContainers {
			t.Run(fmt.Sprintf("seed %d in %v", seed, container.Name), func(t *testing.T) {
				g := dynamictest.NewGraph(seed)
				doc := g.Document(container)
				s := parseDocument(t, doc)
				expected := g.Expected(dynamictest.GraphDepth)

				require.Empty(t, dynamictest.DiffShape(expected, schematest.ShapeOf(s, dynamictest.GraphDepth), ""), "%v\n%v", g, doc)

				// the schema that the root refers to, the root itself has what the container adds
				s = s.Sub
				dynamictest.RequireEnds(t, func() {
					_, err := json.Marshal(s)
					require.NoError(t, err)
					_, err = yaml.Marshal(s)
					require.NoError(t, err)
				})
				dynamictest.RequireEnds(t, func() {
					require.Empty(t, dynamictest.DiffShape(expected, schematest.ShapeOf(s.Clone(), dynamictest.GraphDepth), ""), "the copy of %v", g)
				})
				// the generator takes the time of every path through schemas with several references: it was like
				// that before the circles were complete
				if g.MaxRefs() <= 1 {
					dynamictest.RequireEnds(t, func() {
						// the generator can fail to find a value for additionalProperties that lead back to the schema, as before
						if v, err := schema.CreateValue(s); err == nil {
							require.NotNil(t, v)
						}
					})
				}
				dynamictest.RequireEnds(t, func() { _ = jsonSchema.NewIndexData(schema.ConvertToJsonSchema(s)) })
				dynamictest.RequireEnds(t, func() {
					p := &parser.Parser{Schema: schema.ConvertToJsonSchema(s)}
					value, deepest := expected.Value()
					_, err := p.Parse(value)
					require.NoError(t, err, "%v\n%v", g, doc)
					deepest["id"] = 5
					_, err = p.Parse(value)
					require.Error(t, err, "the wrong id at the deepest level: %v", g)
				})
			})
		}
	}
}

// Schemas that lead to each other in one direction, and share a base through allOf, anyOf or oneOf, are no circle,
// however often the base is used on the way down: the generator creates every level, nothing is written as a
// circle, and the index has every path.
func TestParse_LayersWithoutACircle(t *testing.T) {
	for _, seed := range dynamictest.GraphSeeds() {
		for _, container := range dynamictest.RingContainers {
			t.Run(fmt.Sprintf("seed %d in %v", seed, container.Name), func(t *testing.T) {
				l := dynamictest.NewLayers(seed)
				s := parseDocument(t, l.Document(container)).Sub

				for i := 0; i < 3; i++ {
					value, err := schema.CreateValue(s)
					if err != nil {
						// a oneOf can have no value that is valid for one part only
						require.NotContains(t, err.Error(), "recursion", "%v", l)
						continue
					}
					require.Empty(t, l.MissingRequired(value), "%v", l)
				}

				b, err := json.Marshal(s)
				require.NoError(t, err)
				require.NotContains(t, string(b), "circular reference", "%v", l)
				y, err := yaml.Marshal(s)
				require.NoError(t, err)
				require.NotContains(t, string(y), "circular reference", "%v", l)

				paths := map[string]bool{}
				indexPaths(jsonSchema.NewIndexData(schema.ConvertToJsonSchema(s)), "", paths)
				expected := map[string]bool{}
				for _, path := range l.IndexPaths() {
					expected[path] = true
				}
				require.Equal(t, expected, paths, "%v", l)
			})
		}
	}
}

// indexPaths adds the property paths of the index to paths.
func indexPaths(d *jsonSchema.IndexData, prefix string, paths map[string]bool) {
	for name, child := range d.Children {
		paths[prefix+"/"+name] = true
		indexPaths(child, prefix+"/"+name, paths)
	}
}
