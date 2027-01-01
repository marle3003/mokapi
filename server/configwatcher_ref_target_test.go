package server_test

import (
	"fmt"
	"io"
	"mokapi/config/dynamic"
	"mokapi/config/static"
	"mokapi/providers/asyncapi3"
	"mokapi/providers/openapi"
	"mokapi/providers/openapi/schema"
	"mokapi/providers/swagger"
	jsonSchema "mokapi/schema/json/schema"
	"mokapi/server"
	"mokapi/version"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A file that a $ref points into needs no header of its own: its top-level names are the
// targets of the pointer. The watcher reads it with the type of the referring file as hint.

// watchFiles returns a watcher that reads the files like the file provider does. The names are paths
// without a leading slash.
func watchFiles(files map[string]string) *server.ConfigWatcher {
	logrus.SetOutput(io.Discard)
	dynamic.Register("openapi", dynamic.AnyVersion, &openapi.Config{})
	dynamic.Register("swagger", dynamic.AnyVersion, &swagger.Config{})
	dynamic.Register("asyncapi", func(v version.Version) bool { return v.Major == 3 }, &asyncapi3.Config{})

	configs := map[string]*dynamic.Config{}
	for name, raw := range files {
		configs["/"+name] = &dynamic.Config{Info: dynamic.ConfigInfo{Url: mustParse("/" + name)}, Raw: []byte(raw)}
	}
	w := server.NewConfigWatcher(&static.Config{})
	w.AddProvider("", &testproviderMap{files: configs})
	return w
}

// openApiWithSchemas is an API with the operation GET /p<i> for each reference, which answers with the schema it leads to.
func openApiWithSchemas(refs ...string) string {
	api := "openapi: 3.0.1\ninfo:\n  title: pets\npaths:\n"
	for i, ref := range refs {
		api += fmt.Sprintf(`  /p%d:
    get:
      responses:
        200:
          description: ok
          content:
            application/json:
              schema:
                $ref: '%s'
`, i, ref)
	}
	return api
}

func readFile(t *testing.T, w *server.ConfigWatcher, path string, typeHint any) *dynamic.Config {
	t.Helper()
	c, err := w.Read(mustParse(path), typeHint)
	require.NoError(t, err)
	return c
}

// schemaOfOperation returns the schema of the response of GET /p<i> and the errors of the operation.
func schemaOfOperation(c *dynamic.Config, i int) (*schema.Schema, []openapi.Error) {
	op := c.Data().(*openapi.Config).Paths.Lookup(fmt.Sprintf("/p%d", i)).Value.Get
	return op.Responses.GetResponse(200).Content["application/json"].Schema, op.Errors
}

const petsAndCategory = `
Pet:
  type: object
  properties:
    name:
      type: string
    category:
      $ref: '#/Category'
Category:
  type: string`

func TestConfigWatcher_RefIntoFileWithoutHeader(t *testing.T) {
	testcases := []struct {
		name string
		// file is the name of the referenced file, its extension decides how it is parsed
		file string
		raw  string
		// refs are the fragments of the references, types the type of the schema each one leads to
		refs  []string
		types []string
	}{
		{
			name: "names at the top level",
			file: "schemas/pet.yaml", raw: petsAndCategory,
			refs: []string{"/Pet", "/Category"}, types: []string{"object", "string"},
		},
		{
			name: "names at the top level in JSON",
			file: "schemas/pet.json",
			raw:  `{"Pet": {"type": "object", "properties": {"category": {"$ref": "#/Category"}}}, "Category": {"type": "string"}}`,
			refs: []string{"/Pet", "/Category"}, types: []string{"object", "string"},
		},
		{
			name: "names below schemas",
			file: "schemas.yaml", raw: "schemas:\n  Pet:\n    type: object\n",
			refs: []string{"/schemas/Pet"}, types: []string{"object"},
		},
		{
			name: "names below definitions",
			file: "defs.yaml", raw: "definitions:\n  Pet:\n    type: object\n",
			refs: []string{"/definitions/Pet"}, types: []string{"object"},
		},
		{
			name: "names below $defs",
			file: "defs.yaml", raw: "$defs:\n  Pet:\n    type: object\n",
			refs: []string{"/$defs/Pet"}, types: []string{"object"},
		},
		{
			name: "a schema file",
			file: "pet.yaml", raw: "type: object\nproperties:\n  name:\n    type: string\n",
			refs: []string{"/properties/name"}, types: []string{"string"},
		},
		{
			name: "keys next to the names",
			file: "pets.yaml", raw: "description: shared by all APIs\nx-owner: team\ntags: [a, b]\n" + petsAndCategory,
			refs: []string{"/Pet"}, types: []string{"object"},
		},
		{
			name: "names that are fields of an OpenAPI document",
			file: "fields.yaml", raw: "id:\n  type: integer\ntype:\n  type: string\ntitle:\n  type: boolean\ninfo:\n  type: object\ntags:\n  type: array\n",
			refs: []string{"/id", "/type", "/title", "/info", "/tags"}, types: []string{"integer", "string", "boolean", "object", "array"},
		},
		{
			name: "file without extension",
			file: "pet", raw: petsAndCategory,
			refs: []string{"/Pet"}, types: []string{"object"},
		},
		{
			name: "name with a slash",
			file: "pets.yaml", raw: "a/b:\n  type: string\n",
			refs: []string{"/a~1b"}, types: []string{"string"},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			refs := make([]string, len(tc.refs))
			for i, fragment := range tc.refs {
				refs[i] = "./" + tc.file + "#" + fragment
			}
			w := watchFiles(map[string]string{"root.yml": openApiWithSchemas(refs...), tc.file: tc.raw})

			c := readFile(t, w, "/root.yml", nil)

			for i, typ := range tc.types {
				s, errs := schemaOfOperation(c, i)
				require.Empty(t, errs, tc.refs[i])
				require.Equal(t, typ, s.Type.String(), tc.refs[i])
			}
		})
	}
}

// A reference inside the file leads to a name of the same file.
func TestConfigWatcher_RefIntoFileWithoutHeader_ReferenceInTheFile(t *testing.T) {
	for _, file := range []string{"pet.yaml", "pet.json"} {
		t.Run(file, func(t *testing.T) {
			raw := petsAndCategory
			if file == "pet.json" {
				raw = `{"Pet": {"type": "object", "properties": {"category": {"$ref": "#/Category"}}}, "Category": {"type": "string"}}`
			}
			w := watchFiles(map[string]string{"root.yml": openApiWithSchemas("./" + file + "#/Pet"), file: raw})

			c := readFile(t, w, "/root.yml", nil)

			s, errs := schemaOfOperation(c, 0)
			require.Empty(t, errs)
			require.Equal(t, "object", s.Type.String())
			require.Equal(t, "string", s.Properties.Get("category").Type.String())
		})
	}
}

func TestConfigWatcher_RefIntoFileWithoutHeader_KindsOfTargets(t *testing.T) {
	root := `
openapi: 3.0.1
info:
  title: kinds
paths:
  /a:
    $ref: 'shared.yaml#/APath'
  /b:
    post:
      parameters:
        - $ref: 'shared.yaml#/Id'
      requestBody:
        $ref: 'shared.yaml#/Body'
      responses:
        200:
          $ref: 'shared.yaml#/Ok'
`
	shared := `
APath:
  get:
    responses:
      200:
        $ref: '#/Ok'
Id:
  name: id
  in: query
  schema:
    $ref: '#/Pet'
Body:
  content:
    application/json:
      schema:
        $ref: '#/Pet'
Ok:
  description: all fine
  content:
    application/json:
      schema:
        $ref: '#/Pet'
      examples:
        sample:
          $ref: '#/Sample'
Sample:
  value: foo
Pet:
  type: string`
	w := watchFiles(map[string]string{"root.yml": root, "shared.yaml": shared})

	c := readFile(t, w, "/root.yml", nil)

	api := c.Data().(*openapi.Config)
	pathItem := api.Paths.Lookup("/a").Value
	require.Empty(t, pathItem.Get.Errors)
	require.Equal(t, "all fine", pathItem.Get.Responses.GetResponse(200).Description)

	post := api.Paths.Lookup("/b").Value.Post
	require.Empty(t, post.Errors)
	require.Equal(t, "string", post.Parameters[0].Value.Schema.Type.String(), "parameter")
	require.Equal(t, "string", post.RequestBody.Value.Content["application/json"].Schema.Type.String(), "request body")
	response := post.Responses.GetResponse(200)
	require.Equal(t, "all fine", response.Description)
	require.Equal(t, "string", response.Content["application/json"].Schema.Type.String(), "response")
	require.Equal(t, "foo", response.Content["application/json"].Examples["sample"].Value.Value, "example")
}

func TestConfigWatcher_RefIntoFileWithoutHeader_ReferrerTypes(t *testing.T) {
	swaggerApi := `
swagger: '2.0'
info:
  title: swagger
paths:
  /a:
    get:
      responses:
        200:
          description: ok
          schema:
            $ref: 'p.yaml#/%s'`
	asyncApi := `
asyncapi: 3.0.0
info:
  title: async
  version: '1'
channels:
  a:
    messages:
      m:
        payload:
          $ref: 'p.yaml#/%s'`
	jsonSchemaFile := "type: object\nproperties:\n  a:\n    $ref: 'p.yaml#/%s'\n"
	shared := petsAndCategory + "\ndefinitions:\n  Dog:\n    type: object\n"

	for _, name := range []string{"Pet", "definitions/Dog"} {
		t.Run(name, func(t *testing.T) {
			files := map[string]string{
				"swagger.yml": fmt.Sprintf(swaggerApi, name),
				"async.yml":   fmt.Sprintf(asyncApi, name),
				"schema.yml":  fmt.Sprintf(jsonSchemaFile, name),
				"openapi.yml": openApiWithSchemas("p.yaml#/" + name),
				"p.yaml":      shared,
			}

			t.Run("OpenAPI", func(t *testing.T) {
				c := readFile(t, watchFiles(files), "/openapi.yml", nil)
				s, errs := schemaOfOperation(c, 0)
				require.Empty(t, errs)
				require.Equal(t, "object", s.Type.String())
			})
			t.Run("Swagger 2.0", func(t *testing.T) {
				c := readFile(t, watchFiles(files), "/swagger.yml", nil)
				// the parse of a Swagger file converts it to OpenAPI
				get := c.Data().(*openapi.Config).Paths.Lookup("/a").Value.Get
				require.Empty(t, get.Errors)
				require.Equal(t, "object", get.Responses.GetResponse(200).Content["application/json"].Schema.Type.String())
			})
			t.Run("AsyncAPI 3", func(t *testing.T) {
				c := readFile(t, watchFiles(files), "/async.yml", nil)
				payload, err := c.Data().(*asyncapi3.Config).Channels["a"].Value.Messages["m"].Value.Payload.JsonSchema()
				require.NoError(t, err)
				require.Equal(t, "object", payload.Type.String())
			})
			t.Run("JSON schema", func(t *testing.T) {
				c := readFile(t, watchFiles(files), "/schema.yml", &jsonSchema.Schema{})
				require.Equal(t, "object", c.Data().(*jsonSchema.Schema).Properties.Get("a").Type.String())
			})
		})
	}
}

// A file is published once, so what an earlier reference has read must not decide what a later one gets.
func TestConfigWatcher_RefIntoFileWithoutHeader_AnyOrder(t *testing.T) {
	petSchema := "type: object\nproperties:\n  name:\n    type: string\n"
	testcases := []struct {
		name string
		raw  string
		// first is read before second, in both orders
		first, second refTarget
	}{
		{
			name:  "whole file and a pointer into it",
			raw:   petSchema,
			first: refTarget{ref: "p.yaml", typ: "object"}, second: refTarget{ref: "p.yaml#/properties/name", typ: "string"},
		},
		{
			name:  "two names",
			raw:   petsAndCategory,
			first: refTarget{ref: "p.yaml#/Pet", typ: "object"}, second: refTarget{ref: "p.yaml#/Category", typ: "string"},
		},
		{
			name:  "a name and a name inside it",
			raw:   petsAndCategory,
			first: refTarget{ref: "p.yaml#/Pet", typ: "object"}, second: refTarget{ref: "p.yaml#/Pet/properties/name", typ: "string"},
		},
		{
			name:  "components and a name",
			raw:   "components:\n  schemas:\n    Cat:\n      type: integer\n" + petsAndCategory,
			first: refTarget{ref: "p.yaml#/components/schemas/Cat", typ: "integer"}, second: refTarget{ref: "p.yaml#/Pet", typ: "object"},
		},
	}

	for _, tc := range testcases {
		for _, reversed := range []bool{false, true} {
			first, second := tc.first, tc.second
			if reversed {
				first, second = second, first
			}
			t.Run(fmt.Sprintf("%v, %v then %v", tc.name, first.ref, second.ref), func(t *testing.T) {
				w := watchFiles(map[string]string{
					"first.yml":  openApiWithSchemas(first.ref),
					"second.yml": openApiWithSchemas(second.ref),
					"p.yaml":     tc.raw,
				})

				for i, target := range []refTarget{first, second} {
					c := readFile(t, w, []string{"/first.yml", "/second.yml"}[i], nil)
					s, errs := schemaOfOperation(c, 0)
					require.Empty(t, errs, target.ref)
					require.Equal(t, target.typ, s.Type.String(), target.ref)
				}
			})
		}
	}
}

// A name of the structure of the referring type is only part of it if the pointer goes below it, like
// #/components/schemas/Pet. A pointer to the name alone, e.g. #/info, is a value like every other name.
func TestConfigWatcher_RefIntoFileWithoutHeader_NameOfTheReferrerAlone(t *testing.T) {
	asyncApi := `
asyncapi: 3.0.0
info:
  title: async
  version: '1'
channels:
  a:
    messages:
      m:
        payload:
          $ref: 'p.yaml#/%s'`

	for _, name := range []string{"info", "paths", "webhooks", "components", "channels", "servers", "operations"} {
		raw := name + ":\n  type: string\nId: 1\n"
		t.Run("OpenAPI "+name, func(t *testing.T) {
			for _, refs := range [][]string{{"p.yaml#/" + name}, {"p.yaml#/Id", "p.yaml#/" + name}} {
				w := watchFiles(map[string]string{"root.yml": openApiWithSchemas(refs...), "p.yaml": raw})

				c := readFile(t, w, "/root.yml", nil)

				s, errs := schemaOfOperation(c, len(refs)-1)
				require.Empty(t, errs, refs)
				require.Equal(t, "string", s.Type.String(), refs)
			}
		})
		t.Run("AsyncAPI 3 "+name, func(t *testing.T) {
			w := watchFiles(map[string]string{"root.yml": fmt.Sprintf(asyncApi, name), "p.yaml": raw})

			c := readFile(t, w, "/root.yml", nil)

			payload, err := c.Data().(*asyncapi3.Config).Channels["a"].Value.Messages["m"].Value.Payload.JsonSchema()
			require.NoError(t, err)
			require.Equal(t, "string", payload.Type.String())
		})
	}
}

// A file can be read for a schema by one API and for a parameter by another, in any order.
func TestConfigWatcher_RefIntoFileWithoutHeader_TwoTypesInAnyOrder(t *testing.T) {
	parameterApi := `
openapi: 3.0.1
info:
  title: parameters
paths:
  /p0:
    get:
      parameters:
        - $ref: 'p.yaml#/Id'
      responses:
        200:
          description: ok
`
	const raw = "Pet:\n  type: object\nId:\n  name: id\n  in: query\n  schema:\n    type: string\n"

	for _, order := range [][]string{{"schema.yml", "parameter.yml"}, {"parameter.yml", "schema.yml"}} {
		t.Run(strings.Join(order, " then "), func(t *testing.T) {
			w := watchFiles(map[string]string{
				"schema.yml": openApiWithSchemas("p.yaml#/Pet"), "parameter.yml": parameterApi, "p.yaml": raw,
			})

			for _, file := range order {
				c := readFile(t, w, "/"+file, nil)
				if file == "schema.yml" {
					s, errs := schemaOfOperation(c, 0)
					require.Empty(t, errs, file)
					require.Equal(t, "object", s.Type.String())
					continue
				}
				get := c.Data().(*openapi.Config).Paths.Lookup("/p0").Value.Get
				require.Empty(t, get.Errors, file)
				require.Equal(t, "id", get.Parameters[0].Value.Name)
				require.Equal(t, "string", get.Parameters[0].Value.Schema.Type.String())
			}
		})
	}
}

type refTarget struct {
	ref string
	typ string
}

// A mistake inside the referenced part makes the operation invalid. Its error names the mistake and the
// line of the file, like it does for a file with components.
func TestConfigWatcher_RefIntoFileWithoutHeader_Errors(t *testing.T) {
	testcases := []struct {
		name string
		file string
		raw  string
		ref  string
		// message is a part of the error of the operation
		message string
	}{
		{
			name: "name is missing", file: "p.yaml", raw: petsAndCategory, ref: "#/Cat",
			message: "path element 'Cat' not found",
		},
		{
			name: "name below is missing", file: "p.yaml", raw: petsAndCategory, ref: "#/Pet/properties/foo",
			message: "path element 'foo' not found",
		},
		{
			name: "name in the file is missing", file: "p.yaml", raw: "Pet:\n  $ref: '#/Cat'\n", ref: "#/Pet",
			message: "path element 'Cat' not found",
		},
		{
			name: "wrong keyword in YAML", file: "p.yaml", raw: "A: 1\nPet:\n  type: object\n  minLength: abc\n", ref: "#/Pet",
			message: "line 4: cannot unmarshal !!str `abc` into int",
		},
		{
			name: "wrong keyword in JSON", file: "p.json", raw: "{\n \"A\": 1,\n \"Pet\": {\n  \"minLength\": \"abc\"\n }\n}", ref: "#/Pet",
			message: "at line 4, column 15",
		},
		{
			name: "value is null", file: "p.yaml", raw: "Pet:\n", ref: "#/Pet",
			message: "value is null",
		},
		{
			name: "value is text", file: "p.yaml", raw: "Pet: hello\n", ref: "#/Pet",
			message: "cannot unmarshal !!str `hello`",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			w := watchFiles(map[string]string{"root.yml": openApiWithSchemas("./" + tc.file + tc.ref), tc.file: tc.raw})

			c := readFile(t, w, "/root.yml", nil)

			_, errs := schemaOfOperation(c, 0)
			require.Len(t, errs, 1)
			require.Contains(t, errs[0].Message, tc.message)
			require.Contains(t, errs[0].Message, tc.file+tc.ref)
		})
	}
}

// A file that can't be read is the error of the file, whatever refers to it.
func TestConfigWatcher_RefIntoFileWithoutHeader_ErrorsOfTheFile(t *testing.T) {
	for _, tc := range []struct{ name, file, raw string }{
		{name: "syntax of YAML", file: "p.yaml", raw: "Pet: {\n"},
		{name: "syntax of JSON", file: "p.json", raw: `{"Pet": `},
		{name: "duplicate name", file: "p.yaml", raw: "Pet: {type: string}\nPet: {type: object}\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := watchFiles(map[string]string{"root.yml": openApiWithSchemas("./" + tc.file + "#/Pet"), tc.file: tc.raw})

			c := readFile(t, w, "/root.yml", nil)

			_, errs := schemaOfOperation(c, 0)
			require.Len(t, errs, 1)
			require.Contains(t, errs[0].Message, tc.file)
		})
	}
}

func TestConfigWatcher_RefIntoFileWithoutHeader_ErrorOfAnAsyncApiSchema(t *testing.T) {
	async := "asyncapi: 3.0.0\ninfo: {title: x, version: '1'}\nchannels:\n  a:\n    messages:\n      m:\n        payload:\n          $ref: 'p.yaml#/Pet'\n"
	w := watchFiles(map[string]string{"async.yml": async, "p.yaml": "Pet:\n  type: object\n  minLength: abc\n"})

	_, err := w.Read(mustParse("/async.yml"), nil)

	require.ErrorContains(t, err, "line 3: cannot unmarshal !!str `abc` into int")
}

// circleInTheFile is a file with names that refer to each other, used by two APIs.
var circleInTheFile = cycleFiles{
	"first.yml":  openApiWithSchemas("p.yaml#/Pet", "p.yaml#/Pet/properties/category"),
	"second.yml": openApiWithSchemas("p.yaml#/Pet"),
	"p.yaml": `description: names that refer to each other
Pet:
  type: object
  properties:
    category: {$ref: '#/Category'}
Category:
  type: object
  properties:
    pet: {$ref: '#/Pet'}
    pets: {type: array, items: {$ref: '#/Pet'}}
`,
}

// circleOverAThirdFile is the same, but the pet also refers to a file that refers back to it.
var circleOverAThirdFile = cycleFiles{
	"first.yml":  circleInTheFile["first.yml"],
	"second.yml": circleInTheFile["second.yml"],
	"p.yaml": strings.Replace(circleInTheFile["p.yaml"], "    category: {$ref: '#/Category'}\n",
		"    category: {$ref: '#/Category'}\n    third: {$ref: 'third.yaml#/Third'}\n", 1),
	"third.yaml": "Third:\n  type: object\n  properties:\n    pet: {$ref: 'p.yaml#/Pet'}\n",
}

func (f cycleFiles) copy() cycleFiles {
	c := cycleFiles{}
	for name, raw := range f {
		c[name] = raw
	}
	return c
}

// requireCircle expects that the schema of the first operation of both APIs is a Pet of the given type
// at every depth, when it is followed by the properties, and leads back to a Pet.
func requireCircle(cw *cycleWatcher, typ string, back ...string) func() bool {
	return func() bool {
		for _, name := range []string{"first.yml", "second.yml"} {
			c := cw.config(name)
			if c == nil {
				return false
			}
			s, errs := schemaOfOperation(c, 0)
			if len(errs) > 0 {
				return false
			}
			for i := 0; i < 5; i++ {
				if s == nil || s.Type.String() != typ {
					return false
				}
				s = reach(s, back...)
			}
		}
		return true
	}
}

var (
	backInTheFile     = []string{"category", "pets", "[]"}
	backOverThirdFile = []string{"third", "pet"}
)

var inAnyOrder = map[string][]string{
	"the file before the references":  {"p.yaml", "first.yml", "second.yml"},
	"the file after the references":   {"first.yml", "second.yml", "p.yaml"},
	"the file between the references": {"first.yml", "p.yaml", "second.yml"},
}

func TestConfigWatcher_RefIntoFileWithoutHeader_CircleAndReload(t *testing.T) {
	const wait = 3 * time.Second
	for name, order := range inAnyOrder {
		t.Run(name, func(t *testing.T) {
			cw := newCycleWatcher(t, circleInTheFile.copy())
			for _, file := range order {
				cw.send(file)
			}
			require.Eventually(t, requireCircle(cw, "object", backInTheFile...), wait, 10*time.Millisecond)

			cw.update("p.yaml", strings.Replace(cw.files["p.yaml"], "Pet:\n  type: object", "Pet:\n  type: [object, 'null']", 1))
			require.Eventually(t, requireCircle(cw, "[object, null]", backInTheFile...), wait, 10*time.Millisecond, "changed")

			cw.update("p.yaml", "Pet: {\n")
			cw.update("p.yaml", strings.Replace(circleInTheFile["p.yaml"], "Pet:\n  type: object", "Pet:\n  type: string", 1))
			require.Eventually(t, requireCircle(cw, "string", backInTheFile...), wait, 10*time.Millisecond, "broken, then fixed with another content")
		})
	}
}

// The file that the circle leads over is read through a value of the first one. It is reloaded when it changes,
// and also when the first file does, which the load of the file itself can't tell.
func TestConfigWatcher_RefIntoFileWithoutHeader_CircleOverAThirdFile(t *testing.T) {
	const wait = 3 * time.Second
	for name, order := range inAnyOrder {
		order = append(order, "third.yaml")
		t.Run(name, func(t *testing.T) {
			cw := newCycleWatcher(t, circleOverAThirdFile.copy())
			for _, file := range order {
				cw.send(file)
			}
			require.Eventually(t, requireCircle(cw, "object", backOverThirdFile...), wait, 10*time.Millisecond)
			requireReferences := func() {
				require.Eventually(t, func() bool {
					third := cw.config("third.yaml")
					if third == nil {
						return false
					}
					refs := third.Refs.List(false)
					return len(refs) == 1 && refs[0].Info.Path() == "foo:///p.yaml"
				}, wait, 10*time.Millisecond, "third.yaml refers to p.yaml through its value")
			}
			requireReferences()

			cw.update("third.yaml", "Third: {\n")
			cw.update("third.yaml", "x: 1\n"+circleOverAThirdFile["third.yaml"])
			require.Eventually(t, requireCircle(cw, "object", backOverThirdFile...), wait, 10*time.Millisecond, "broken and fixed")
			requireReferences()
		})
	}
}

// What a value of a file without header refers to is kept for the file, because the load of the file doesn't decode
// the value. It is dropped when the file changes, and the files that read the value add what it needs.
func TestConfigWatcher_RefIntoFileWithoutHeader_LastingReferences(t *testing.T) {
	const wait = 3 * time.Second
	pOf := func(cw *cycleWatcher) *dynamic.Config {
		if third := cw.config("third.yaml"); third != nil {
			for _, ref := range third.Refs.List(false) {
				return ref
			}
		}
		return nil
	}
	refsOfP := func(cw *cycleWatcher) []string {
		var paths []string
		if p := pOf(cw); p != nil {
			for _, ref := range p.Refs.List(false) {
				paths = append(paths, ref.Info.Path())
			}
		}
		return paths
	}
	start := func(t *testing.T) *cycleWatcher {
		cw := newCycleWatcher(t, circleOverAThirdFile.copy())
		for _, file := range []string{"first.yml", "second.yml", "p.yaml", "third.yaml"} {
			cw.send(file)
		}
		require.Eventually(t, requireCircle(cw, "object", backOverThirdFile...), wait, 10*time.Millisecond)
		require.Eventually(t, func() bool { return len(refsOfP(cw)) > 0 }, wait, 10*time.Millisecond)
		return cw
	}
	petWithoutThird := strings.Replace(circleOverAThirdFile["p.yaml"], "    third: {$ref: 'third.yaml#/Third'}\n", "", 1)

	t.Run("a reference that the value doesn't have anymore is dropped", func(t *testing.T) {
		cw := start(t)
		require.Contains(t, refsOfP(cw), "foo:///third.yaml")

		cw.update("p.yaml", petWithoutThird)

		require.Eventually(t, func() bool { return len(refsOfP(cw)) == 0 }, wait, 10*time.Millisecond)
		require.Eventually(t, requireCircle(cw, "object", backInTheFile...), wait, 10*time.Millisecond)
	})

	t.Run("a reference that the value still has is added again", func(t *testing.T) {
		cw := start(t)

		cw.update("p.yaml", strings.Replace(circleOverAThirdFile["p.yaml"], "description: names that refer to each other", "description: changed", 1))

		require.Eventually(t, requireCircle(cw, "object", backOverThirdFile...), wait, 10*time.Millisecond)
		require.Eventually(t, func() bool { return strings.Join(refsOfP(cw), ",") == "foo:///third.yaml" }, wait, 10*time.Millisecond)
	})

	t.Run("a change of the file that the value no longer refers to leaves the file alone", func(t *testing.T) {
		cw := start(t)
		cw.update("p.yaml", petWithoutThird)
		require.Eventually(t, func() bool { return len(refsOfP(cw)) == 0 }, wait, 10*time.Millisecond)
		require.Eventually(t, requireCircle(cw, "object", backInTheFile...), wait, 10*time.Millisecond)
		before := cw.notifications("first.yml")

		cw.update("third.yaml", "Third:\n  type: string\n")

		time.Sleep(200 * time.Millisecond)
		require.Equal(t, before, cw.notifications("first.yml"), "the APIs that read the value are not loaded again")
	})
}

// A file that a header is added to is a specification then, and its names are gone.
func TestConfigWatcher_RefIntoFileWithoutHeader_HeaderAdded(t *testing.T) {
	cw := newCycleWatcher(t, cycleFiles{"root.yml": openApiWithSchemas("p.yaml#/Pet"), "p.yaml": petsAndCategory})
	cw.send("root.yml")
	cw.send("p.yaml")
	require.Eventually(t, func() bool {
		c := cw.config("root.yml")
		if c == nil {
			return false
		}
		_, errs := schemaOfOperation(c, 0)
		return len(errs) == 0
	}, 3*time.Second, 10*time.Millisecond)

	cw.update("p.yaml", "openapi: 3.0.1\ninfo: {title: foo}\n"+petsAndCategory)

	require.Eventually(t, func() bool { _, errs := schemaOfOperation(cw.config("root.yml"), 0); return len(errs) > 0 }, 3*time.Second, 10*time.Millisecond)
}

// The schema of a file that earlier loads have completed is the one that later loads share, and they can
// read it at the same time.
func TestConfigWatcher_RefIntoFileWithoutHeader_SharedByLaterLoads(t *testing.T) {
	files := map[string]string{"p.yaml": petsAndCategory}
	for i := 0; i < 30; i++ {
		files[fmt.Sprintf("r%d.yml", i)] = openApiWithSchemas("p.yaml#/Pet", "p.yaml#/Category")
	}
	w := watchFiles(files)

	var shared []*schema.Schema
	for i := 0; i < 4; i++ {
		c := readFile(t, w, fmt.Sprintf("/r%d.yml", i), nil)
		s, errs := schemaOfOperation(c, 0)
		require.Empty(t, errs)
		shared = append(shared, s.Sub)
	}
	// the first load parses it in place, the second completes it for the file and the others read it
	require.Same(t, shared[1], shared[2])
	require.Same(t, shared[1], shared[3])

	var wg sync.WaitGroup
	for i := 4; i < 30; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, err := w.Read(mustParse(fmt.Sprintf("/r%d.yml", i)), nil)
			if !assert.NoError(t, err) {
				return
			}
			s, errs := schemaOfOperation(c, 0)
			assert.Empty(t, errs)
			assert.Equal(t, "string", s.Properties.Get("category").Type.String())
		}()
	}
	wg.Wait()
}

// A value that is decoded from a file without header is parsed on a view of the file, and what it refers to in
// the typed part of the file is published data that an API may be reading. A reload of a file that the
// referenced file refers back to must not write it.
func TestConfigWatcher_RefIntoFileWithoutHeader_DoesNotWritePublishedData(t *testing.T) {
	const pNames = `
components:
  schemas:
    Name:
      type: string
    Cat:
      type: object
      properties:
        name: {$ref: '#/components/schemas/Name'}
        owner: {$ref: '%s'}
Pet:
  type: object
  properties:
    cat: {$ref: '#/components/schemas/Cat'}
%s`
	rootWith := func(comment string, refs ...string) string {
		return openApiWithSchemas(refs...) +
			"components:\n  schemas:\n    Owner:\n      type: string\n" + comment
	}
	// the file without header isn't delivered to the services, root refers to it
	pOf := func(cw *cycleWatcher) *dynamic.Config {
		root := cw.config("root.yml")
		if root == nil {
			return nil
		}
		for _, ref := range root.Refs.List(false) {
			if ref.Info.Path() == "foo:///p.yaml" {
				return ref
			}
		}
		return nil
	}
	ownerOfCat := func(cw *cycleWatcher) *schema.Schema {
		cat := pOf(cw).Data().(*openapi.Config).Components.Schemas.Get("Cat")
		return cat.Properties.Get("owner")
	}

	for name, p := range map[string]string{
		// a load that the file refers back to completes values on a copy only that load has
		"the file refers back to the root": fmt.Sprintf(pNames, "root.yml#/components/schemas/Owner", ""),
		// the value that uses a $dynamicRef depends on the place of the reference, so every use completes it on a copy
		"the value uses a $dynamicRef": fmt.Sprintf(pNames, "#/components/schemas/Name",
			"    other: {$dynamicRef: '#/components/schemas/Name'}\n"),
	} {
		reference := "p.yaml#/Pet"
		t.Run(name, func(t *testing.T) {
			cw := newCycleWatcher(t, cycleFiles{"root.yml": rootWith("", "p.yaml#/components/schemas/Cat"), "p.yaml": p})
			cw.send("root.yml")
			require.Eventually(t, func() bool { return pOf(cw) != nil }, 3*time.Second, 10*time.Millisecond)
			published := pOf(cw)
			owner := ownerOfCat(cw)
			before := owner.Sub

			// a reader of the published schema, as an API request is
			stop := make(chan struct{})
			done := make(chan struct{})
			go func() {
				defer close(done)
				for {
					select {
					case <-stop:
						return
					default:
						_ = owner.Sub
						_ = published.Data().(*openapi.Config).Components.Schemas.Get("Cat").Sub
					}
				}
			}()

			for i := 1; i <= 3; i++ {
				cw.update("root.yml", rootWith(fmt.Sprintf("# change %d\n", i), reference))
			}
			require.Eventually(t, func() bool { return cw.notifications("root.yml") >= 4 }, 3*time.Second, 10*time.Millisecond)
			close(stop)
			<-done

			require.Same(t, before, owner.Sub, "the schema of the published file is written by a later load")
		})
	}
}
