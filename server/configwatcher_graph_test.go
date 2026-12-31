package server_test

import (
	"fmt"
	"math/rand"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/providers/openapi/schema"
	"mokapi/providers/openapi/schema/schematest"
	"mokapi/schema/json/parser"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// Schemas that refer to each other in any way a mock developer writes them are as complete at every depth when
// the watcher loads them, whether they are in one file or a file for each of them, and in whatever order the files
// are found: the schema of the path is compared with what the graph says it has to be.
func TestConfigWatcher_GraphsOfSchemas(t *testing.T) {
	layouts := []struct {
		name  string
		files func(g *dynamictest.Graph) cycleFiles
		// order returns the files in the order Mokapi finds them
		order func(g *dynamictest.Graph, rnd *rand.Rand) []string
	}{
		{
			name: "one file",
			files: func(g *dynamictest.Graph) cycleFiles {
				components := "components:\n  schemas:\n"
				for _, j := range g.Order {
					components += fmt.Sprintf("    S%d: %v\n", j, g.Def(j, func(t int) string { return fmt.Sprintf("#/components/schemas/S%d", t) }))
				}
				return cycleFiles{"api.yaml": circleApi("api", "/ring", fmt.Sprintf("#/components/schemas/S%d", g.Start), components)}
			},
			order: func(*dynamictest.Graph, *rand.Rand) []string { return []string{"api.yaml"} },
		},
		{
			name: "names in one file",
			files: func(g *dynamictest.Graph) cycleFiles {
				names := "description: names without a header\n"
				for _, j := range g.Order {
					names += fmt.Sprintf("S%d: %v\n", j, g.Def(j, func(t int) string { return fmt.Sprintf("#/S%d", t) }))
				}
				return cycleFiles{"api.yaml": circleApi("api", "/ring", fmt.Sprintf("names.yaml#/S%d", g.Start), ""), "names.yaml": names}
			},
			order: func(_ *dynamictest.Graph, rnd *rand.Rand) []string {
				// the file with the names is found before or after the API, or not at all
				return [][]string{{"api.yaml"}, {"names.yaml", "api.yaml"}, {"api.yaml", "names.yaml"}}[rnd.Intn(3)]
			},
		},
		{
			name: "a file for each schema",
			files: func(g *dynamictest.Graph) cycleFiles {
				files := cycleFiles{"api.yaml": circleApi("api", "/ring", fmt.Sprintf("s%d.yaml", g.Start), "")}
				for j := range g.Defs {
					files[fmt.Sprintf("s%d.yaml", j)] = g.Def(j, func(t int) string { return fmt.Sprintf("s%d.yaml", t) })
				}
				return files
			},
			order: func(g *dynamictest.Graph, rnd *rand.Rand) []string {
				names := []string{"api.yaml"}
				for j := range g.Defs {
					names = append(names, fmt.Sprintf("s%d.yaml", j))
				}
				rnd.Shuffle(len(names), func(i, j int) { names[i], names[j] = names[j], names[i] })
				// the files that nothing else needs are read too, so a part of the files is configured
				return names[:1+rnd.Intn(len(names))]
			},
		},
	}

	for _, seed := range dynamictest.GraphSeeds() {
		for _, layout := range layouts {
			t.Run(fmt.Sprintf("seed %d, %v", seed, layout.name), func(t *testing.T) {
				g := dynamictest.NewGraph(seed)
				cw := newCycleWatcher(t, layout.files(g))
				for _, name := range layout.order(g, rand.New(rand.NewSource(seed))) {
					cw.send(name)
				}
				if cw.config("api.yaml") == nil {
					cw.send("api.yaml")
				}
				require.Eventually(t, func() bool { return cw.config("api.yaml") != nil }, 5*time.Second, time.Millisecond, "%v", g)

				s := pathSchema(cw.config("api.yaml"), "/ring")

				require.Empty(t, dynamictest.DiffShape(g.Expected(dynamictest.GraphDepth), schematest.ShapeOf(s, dynamictest.GraphDepth), ""), "%v", g)
				value, deepest := g.Expected(dynamictest.GraphDepth).Value()
				p := &parser.Parser{Schema: schema.ConvertToJsonSchema(s)}
				_, err := p.Parse(value)
				require.NoError(t, err, "%v", g)
				deepest["id"] = 5
				_, err = p.Parse(value)
				require.Error(t, err, "the wrong id at the deepest level: %v", g)
			})
		}
	}
}
