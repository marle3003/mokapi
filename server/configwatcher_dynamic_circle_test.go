package server_test

import (
	"fmt"
	"mokapi/config/dynamic"
	"mokapi/providers/asyncapi3"
	"mokapi/providers/openapi"
	"mokapi/providers/openapi/schema"
	"mokapi/schema/json/parser"
	jsonSchema "mokapi/schema/json/schema"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// A schema whose $dynamicRef leads back to the schema that has it, like the tree of the JSON Schema specification,
// contains itself after it is parsed. A file that is parsed again, because two paths use the schema or because the file
// is reloaded, must not end Mokapi with a stack overflow in Schema.Parse. Each test runs in a process of its own, because
// a stack overflow ends the whole test binary.

const treeSchema = `    Tree:
      $dynamicAnchor: node
      type: object
      properties:
        data: {}
        children:
          type: array
          items:
            $dynamicRef: '#node'
`

// oasWithPaths is an OpenAPI file whose paths return the schema of the same name in the components.
func oasWithPaths(title, schemaName string, paths int, schemas string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "openapi: 3.1.0\ninfo:\n  title: %v\n  version: '1.0'\npaths:\n", title)
	for i := 0; i < paths; i++ {
		fmt.Fprintf(&b, `  /%[1]v%[2]v:
    get:
      responses:
        "200":
          description: ok
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/%[1]v'
`, schemaName, i)
	}
	b.WriteString("components:\n  schemas:\n" + schemas)
	return b.String()
}

func schemaOfPath(c *dynamic.Config, path string) *schema.Schema {
	return c.Data().(*openapi.Config).Paths.Lookup(path).Value.Get.Responses.GetResponse(200).Content["application/json"].Schema
}

// requireTree expects the children of a tree down to the given depth.
func requireTree(t *testing.T, s *schema.Schema, depth int) {
	t.Helper()
	for i := 0; i < depth; i++ {
		require.NotNil(t, s, "level %v", i)
		require.NotNil(t, s.Properties.Get("data"), "level %v has no properties", i)
		children := s.Properties.Get("children")
		require.NotNil(t, children, "level %v", i)
		s = children.Items
	}
}

func requireLoaded(t *testing.T, cw *cycleWatcher, name string) *dynamic.Config {
	t.Helper()
	require.Eventually(t, func() bool { return cw.config(name) != nil }, cycleTimeout, 10*time.Millisecond, name)
	return cw.config(name)
}

// Two paths return the same tree.
func TestConfigWatcher_RecursiveSchemaWithDynamicRefUsedByTwoPaths(t *testing.T) {
	if !runInChildProcess(t) {
		return
	}
	cw := newCycleWatcher(t, cycleFiles{"api.yaml": oasWithPaths("api", "Tree", 2, treeSchema)})

	cw.send("api.yaml")

	c := requireLoaded(t, cw, "api.yaml")
	requireTree(t, schemaOfPath(c, "/Tree0"), 4)
	requireTree(t, schemaOfPath(c, "/Tree1"), 4)
}

// An API that has one path with a tree is changed, so a second path returns it. The load of the new version
// parses the tree twice. The first version stays in use until the new one is complete.
func TestConfigWatcher_ReloadOfFileThatGetsASecondUseOfRecursiveSchema(t *testing.T) {
	if !runInChildProcess(t) {
		return
	}
	cw := newCycleWatcher(t, cycleFiles{"api.yaml": oasWithPaths("api", "Tree", 1, treeSchema)})
	cw.send("api.yaml")
	requireLoaded(t, cw, "api.yaml")

	cw.update("api.yaml", oasWithPaths("api", "Tree", 2, treeSchema))

	require.Eventually(t, func() bool { return cw.notifications("api.yaml") == 2 }, cycleTimeout, 10*time.Millisecond)
	c := cw.config("api.yaml")
	requireTree(t, schemaOfPath(c, "/Tree0"), 4)
	requireTree(t, schemaOfPath(c, "/Tree1"), 4)
}

// A file that is only saved again is loaded from its text, and the tree that one path uses is complete again. This ends
// today and has to stay so.
func TestConfigWatcher_ReloadOfFileWithRecursiveSchemaThatOnePathUses(t *testing.T) {
	if !runInChildProcess(t) {
		return
	}
	cw := newCycleWatcher(t, cycleFiles{"api.yaml": oasWithPaths("api", "Tree", 1, treeSchema)})
	cw.send("api.yaml")
	requireLoaded(t, cw, "api.yaml")

	cw.update("api.yaml", oasWithPaths("api", "Tree", 1, treeSchema)+"\n# saved again\n")

	require.Eventually(t, func() bool { return cw.notifications("api.yaml") == 2 }, cycleTimeout, 10*time.Millisecond)
	requireTree(t, schemaOfPath(cw.config("api.yaml"), "/Tree0"), 4)
}

// A page of pets whose item is a page of another type: a generic Page with a $dynamicAnchor for the type of its items, a
// use of it for pets and a use of it for pages of pets. $dynamicRef takes the outermost use, so the items of
// a page of pages are pages of pages again, and a path returns it twice.
func TestConfigWatcher_PageOfPagesUsedByTwoPaths(t *testing.T) {
	if !runInChildProcess(t) {
		return
	}
	cw := newCycleWatcher(t, cycleFiles{"api.yaml": oasWithPaths("api", "PetPagePage", 2, `    Page:
      $defs: {item: {$dynamicAnchor: T, not: true}}
      type: object
      properties:
        total: {type: integer}
        items: {type: array, items: {$dynamicRef: '#T'}}
    Pet: {type: object, properties: {name: {type: string}}}
    PetPage: {$id: /petpage, $ref: '#/components/schemas/Page', $defs: {item: {$dynamicAnchor: T, $ref: '#/components/schemas/Pet'}}}
    PetPagePage: {$id: /petpagepage, $ref: '#/components/schemas/Page', $defs: {item: {$dynamicAnchor: T, $ref: '#/components/schemas/PetPage'}}}
`)})

	cw.send("api.yaml")

	c := requireLoaded(t, cw, "api.yaml")
	for _, path := range []string{"/PetPagePage0", "/PetPagePage1"} {
		s := schemaOfPath(c, path)
		require.NotNil(t, s.Properties.Get("total"), path)
		items := s.Properties.Get("items")
		require.NotNil(t, items, path)
		require.NotNil(t, items.Items, path)
		require.NotNil(t, items.Items.Properties.Get("items"), "an item is a page, not a pet: %v", path)
	}
}

// A schema file with the pages of pets and the pages of pages of pets in its $defs, which the root refers to, and two paths
// use it. The $defs are parsed with the file and once more through the root. The result of the $dynamicRef in a file
// whose root has the anchor of the template is the one of the file, so only that the load ends is checked.
func TestConfigWatcher_SchemaFileWithTemplateUsedByTwoPaths(t *testing.T) {
	const types = `{
  "$defs": {
    "Page": {"$defs": {"item": {"$dynamicAnchor": "T", "not": true}}, "type": "object",
      "properties": {"total": {"type": "integer"}, "items": {"type": "array", "items": {"$dynamicRef": "#T"}}}},
    "Pet": {"type": "object", "properties": {"name": {"type": "string"}}},
    "PetPage": {"$id": "/petpage", "$ref": "#/$defs/Page", "$defs": {"item": {"$dynamicAnchor": "T", "$ref": "#/$defs/Pet"}}},
    "PetPagePage": {"$id": "/petpagepage", "$ref": "#/$defs/Page", "$defs": {"item": {"$dynamicAnchor": "T", "$ref": "#/$defs/PetPage"}}}
  },
  "$ref": "#/$defs/PetPage"
}`
	const api = `
openapi: 3.1.0
info:
  title: api
  version: '1.0'
paths:
  /a:
    get:
      responses:
        "200":
          description: ok
          content:
            application/json:
              schema:
                $ref: 'types.json'
  /b:
    get:
      responses:
        "200":
          description: ok
          content:
            application/json:
              schema:
                $ref: 'types.json'
`
	for _, order := range [][]string{{"api.yaml", "types.json"}, {"types.json", "api.yaml"}} {
		t.Run(fmt.Sprintf("loaded in the order %v", strings.Join(order, " then ")), func(t *testing.T) {
			if !runInChildProcess(t) {
				return
			}
			cw := newCycleWatcher(t, cycleFiles{"api.yaml": api, "types.json": types})

			for _, name := range order {
				cw.send(name)
			}
			// the watcher takes the next file when it is done with the previous one, and with the reload of the files that
			// refer to it
			cw.send("types.json")

			c := requireLoaded(t, cw, "api.yaml")
			require.NotNil(t, schemaOfPath(c, "/a").Properties.Get("items"))
			require.NotNil(t, schemaOfPath(c, "/b").Properties.Get("items"))
		})
	}
}

// An AsyncAPI file whose message has a tree and two channels use the message.
func TestConfigWatcher_AsyncApiRecursiveSchemaWithDynamicRefUsedByTwoChannels(t *testing.T) {
	if !runInChildProcess(t) {
		return
	}
	api := `
asyncapi: 3.0.0
info:
  title: api
  version: '1.0'
channels:
  first:
    address: first
    messages:
      msg: {payload: {$ref: '#/components/schemas/Tree'}}
  second:
    address: second
    messages:
      msg: {payload: {$ref: '#/components/schemas/Tree'}}
components:
  schemas:
` + treeSchema
	cw := newCycleWatcher(t, cycleFiles{"api.yaml": api})

	cw.send("api.yaml")

	c := requireLoaded(t, cw, "api.yaml")
	tree := c.Data().(*asyncapi3.Config).Components.Schemas["Tree"].Value.(*jsonSchema.Schema)
	require.NotNil(t, tree.Properties.Get("children").Items.Properties.Get("children"))
}

// Two files use the same template, and the schema that fills in the template in each file is the schema of the other
// file. The files are in a circle, and so are the templates.
func TestConfigWatcher_FilesWhoseTemplatesLeadToEachOther(t *testing.T) {
	const common = `
openapi: 3.1.0
components:
  schemas:
    Wrap:
      $defs: {t: {$dynamicAnchor: T, not: true}}
      anyOf: [{$dynamicRef: '#T'}, {type: string}]
`
	fileWith := func(title, name, other string) string {
		return oasWithPaths(title, name, 2, fmt.Sprintf(`    %[1]v:
      $id: /%[1]v
      $ref: 'common.yaml#/components/schemas/Wrap'
      $defs: {t: {$dynamicAnchor: T, $ref: '%[2]v.yaml#/components/schemas/%[3]v'}}
`, name, strings.ToLower(other), other))
	}

	for _, order := range [][]string{{"common.yaml", "a.yaml", "b.yaml"}, {"b.yaml", "a.yaml", "common.yaml"}} {
		t.Run(fmt.Sprintf("loaded in the order %v", strings.Join(order, " then ")), func(t *testing.T) {
			if !runInChildProcess(t) {
				return
			}
			cw := newCycleWatcher(t, cycleFiles{"common.yaml": common, "a.yaml": fileWith("a", "A", "B"), "b.yaml": fileWith("b", "B", "A")})

			for _, name := range order {
				cw.send(name)
			}
			cw.send(order[0])

			for _, name := range []string{"a.yaml", "b.yaml"} {
				c := requireLoaded(t, cw, name)
				// $dynamicRef takes the outermost use, so the schema of the other file is used, which leads back to the first.
				// The integer is not valid, and the string is, as in the template.
				p := &parser.Parser{Schema: schema.ConvertToJsonSchema(schemaOf(c, strings.ToUpper(name[:1])))}
				_, err := p.Parse("x")
				require.NoError(t, err, name)
				_, err = p.Parse(1)
				require.Error(t, err, name)
			}
		})
	}
}

// A file that has a template is loaded again with another type for its items: the new type is used. This ends today and
// has to stay so.
func TestConfigWatcher_ReloadOfFileWithTemplateChangesTheType(t *testing.T) {
	if !runInChildProcess(t) {
		return
	}
	withType := func(itemType string) string {
		return oasWithPaths("api", "Strings", 2, fmt.Sprintf(`    List:
      $defs: {item: {$dynamicAnchor: T, not: true}}
      type: array
      items: {$dynamicRef: '#T'}
    Strings:
      $id: /strings
      $ref: '#/components/schemas/List'
      $defs: {item: {$dynamicAnchor: T, type: %v}}
`, itemType))
	}
	cw := newCycleWatcher(t, cycleFiles{"api.yaml": withType("string")})
	cw.send("api.yaml")
	c := requireLoaded(t, cw, "api.yaml")
	require.Equal(t, "string", schemaOfPath(c, "/Strings0").Items.Type.String())

	cw.update("api.yaml", withType("integer"))

	require.Eventually(t, func() bool { return cw.notifications("api.yaml") == 2 }, cycleTimeout, 10*time.Millisecond)
	c = cw.config("api.yaml")
	require.Equal(t, "integer", schemaOfPath(c, "/Strings0").Items.Type.String())
	require.Equal(t, "integer", schemaOfPath(c, "/Strings1").Items.Type.String())
}
