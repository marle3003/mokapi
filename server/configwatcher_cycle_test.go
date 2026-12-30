package server_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/config/static"
	"mokapi/providers/asyncapi3"
	"mokapi/providers/openapi"
	"mokapi/providers/openapi/schema"
	"mokapi/providers/openapi/schema/schematest"
	"mokapi/runtime"
	"mokapi/safe"
	jsonSchema "mokapi/schema/json/schema"
	"mokapi/server"
	"mokapi/version"
	"net/url"
	"os"
	"os/exec"
	"runtime/debug"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

// cycleFiles are files that reference each other, served like the file provider would do. The
// names are the paths below foo:///.
type cycleFiles map[string]string

// cycleWatcher is a watcher with a provider for the files. send delivers a file like the directory
// walk of the file provider does at startup, config and notifications tell what the services got.
type cycleWatcher struct {
	t     *testing.T
	ch    chan dynamic.ConfigEvent
	w     *server.ConfigWatcher
	files cycleFiles
	pool  *safe.Pool
	// beforeRead is called when the provider reads a file, a test can hold the load there
	beforeRead func(path string)
	// m guards the files, which a test changes while the watcher reads them, and what the services got
	m        sync.Mutex
	loaded   map[string]*dynamic.Config
	notified map[string]int
}

func newCycleWatcher(t *testing.T, files cycleFiles) *cycleWatcher {
	t.Helper()
	logrus.SetOutput(io.Discard)
	dynamic.Register("openapi", dynamic.AnyVersion, &openapi.Config{})
	dynamic.Register("asyncapi", func(v version.Version) bool { return v.Major == 3 }, &asyncapi3.Config{})

	cw := &cycleWatcher{
		t: t, w: server.NewConfigWatcher(&static.Config{}), files: files,
		loaded: map[string]*dynamic.Config{}, notified: map[string]int{},
	}
	cw.w.AddProvider("foo", &testprovider{
		read: func(u *url.URL) (*dynamic.Config, error) {
			if cw.beforeRead != nil {
				cw.beforeRead(u.Path)
			}
			return cw.newConfig(u.Path)
		},
		start: func(ch chan dynamic.ConfigEvent, _ *safe.Pool) error {
			cw.ch = ch
			return nil
		},
	})
	cw.w.AddListener(func(e dynamic.ConfigEvent) {
		cw.m.Lock()
		defer cw.m.Unlock()
		cw.loaded[e.Config.Info.Url.Path] = e.Config
		cw.notified[e.Config.Info.Url.Path]++
	})
	cw.pool = safe.NewPool(context.Background())
	require.NoError(t, cw.w.Start(cw.pool))
	// a watcher that waits for its own lock never ends, so the pool can't be waited for
	t.Cleanup(func() { go cw.pool.Stop() })
	return cw
}

func (cw *cycleWatcher) newConfig(path string) (*dynamic.Config, error) {
	cw.m.Lock()
	defer cw.m.Unlock()
	raw, ok := cw.files[strings.TrimPrefix(path, "/")]
	if !ok {
		return nil, fmt.Errorf("not found: %v", path)
	}
	return &dynamic.Config{
		Info: dynamic.ConfigInfo{Url: &url.URL{Scheme: "foo", Path: path}, Checksum: []byte(raw)},
		Raw:  []byte(raw),
	}, nil
}

// send delivers a file as the provider does at startup. The watcher takes the next one when it
// is done with the previous one.
func (cw *cycleWatcher) send(name string) {
	cw.t.Helper()
	cw.deliver(dynamic.Create, name)
}

// update changes the content of a file as the provider does when it is saved.
func (cw *cycleWatcher) update(name, raw string) {
	cw.t.Helper()
	cw.m.Lock()
	cw.files[name] = raw
	cw.m.Unlock()
	cw.deliver(dynamic.Update, name)
}

func (cw *cycleWatcher) deliver(event dynamic.Event, name string) {
	cw.t.Helper()
	c, err := cw.newConfig("/" + name)
	require.NoError(cw.t, err)
	select {
	case cw.ch <- dynamic.ConfigEvent{Event: event, Config: c, Name: c.Info.Url.String()}:
	case <-time.After(cycleTimeout):
		require.Fail(cw.t, "the watcher doesn't take "+name+", it is stuck in an earlier file")
	}
}

func (cw *cycleWatcher) config(name string) *dynamic.Config {
	cw.m.Lock()
	defer cw.m.Unlock()
	return cw.loaded["/"+name]
}

func (cw *cycleWatcher) notifications(name string) int {
	cw.m.Lock()
	defer cw.m.Unlock()
	return cw.notified["/"+name]
}

const cycleTimeout = 2 * time.Second

// oas is an OpenAPI file with a path that returns its own schema. The schema has an id and a
// property "other" that refers to another schema.
func oas(title, schema, otherRef string) string {
	return fmt.Sprintf(`
openapi: 3.0.1
info:
  title: %[1]v
paths:
  /%[1]v:
    get:
      responses:
        "200":
          description: ok
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/%[2]v'
components:
  schemas:
    %[2]v:
      type: object
      properties:
        id:
          type: string
        other:
          $ref: '%[3]v'
`, title, schema, otherRef)
}

// part is the part of an OpenAPI file that has no title, so it is no specification of its own.
func part(schema, otherRef string) string {
	return fmt.Sprintf(`
openapi: 3.0.1
components:
  schemas:
    %v:
      type: object
      properties:
        id:
          type: string
        other:
          $ref: '%v'
`, schema, otherRef)
}

// oasJson is oas written as JSON.
func oasJson(title, schema, otherRef string) string {
	return fmt.Sprintf(`{"openapi":"3.0.1","info":{"title":%[1]q},
"paths":{"/%[1]v":{"get":{"responses":{"200":{"description":"ok","content":{"application/json":{"schema":{"$ref":"#/components/schemas/%[2]v"}}}}}}}},
"components":{"schemas":{%[2]q:{"type":"object","properties":{"id":{"type":"string"},"other":{"$ref":%[3]q}}}}}}`,
		title, schema, otherRef)
}

// api is an OpenAPI file that uses the schema file Pet.yaml.
const api = `
openapi: 3.0.1
info:
  title: api
paths:
  /pets:
    get:
      responses:
        "200":
          description: ok
          content:
            application/json:
              schema:
                $ref: 'Pet.yaml%v'
components:
  schemas:
    Pet:
      $ref: 'Pet.yaml%v'
`

// asyncapi is an AsyncAPI file whose message has the schema of another file.
func asyncapi(title, schema, otherRef string) string {
	return fmt.Sprintf(`
asyncapi: 3.0.0
info:
  title: %[1]v
  version: '1.0'
channels:
  %[1]v:
    address: %[1]v
    messages:
      msg:
        payload:
          $ref: '#/components/schemas/%[2]v'
components:
  schemas:
    %[2]v:
      type: object
      properties:
        id:
          type: string
        other:
          $ref: '%[3]v'
`, title, schema, otherRef)
}

// reach follows the properties of a schema, "[]" is the items of an array.
func reach(s *schema.Schema, names ...string) *schema.Schema {
	for _, name := range names {
		if s == nil {
			return nil
		}
		if name == "[]" {
			s = s.Items
		} else {
			s = s.Properties.Get(name)
		}
	}
	return s
}

func schemaOf(c *dynamic.Config, name string) *schema.Schema {
	return c.Data().(*openapi.Config).Components.Schemas.Get(name)
}

// requireRecursive expects that the schema, followed by the properties, has the property "id" of
// the schema it refers to.
func requireRecursive(t *testing.T, s *schema.Schema, names ...string) {
	t.Helper()
	r := reach(s, names...)
	require.NotNil(t, r, "properties %v", names)
	require.NotNil(t, r.Properties.Get("id"), "schema at %v has no properties", names)
}

const (
	petFile = `
type: object
properties:
  id:
    type: string
  owner:
    $ref: 'Owner.yaml'
`
	ownerFile = `
type: object
properties:
  id:
    type: string
  pets:
    type: array
    items:
      $ref: 'Pet.yaml'
`
)

// requirePetsAndOwners expects that the pet the api returns has its owner, the owner has its pets
// and these have their owner again.
func requirePetsAndOwners(t *testing.T, cw *cycleWatcher) {
	t.Helper()
	pet := cw.config("api.yaml").Data().(*openapi.Config).Paths.Lookup("/pets").Value.Get.Responses.GetResponse(200).Content["application/json"].Schema
	requireRecursive(t, pet, "owner")
	requireRecursive(t, pet, "owner", "pets", "[]")
	requireRecursive(t, pet, "owner", "pets", "[]", "owner")
}

func requireAAndB(t *testing.T, cw *cycleWatcher) {
	t.Helper()
	requireRecursive(t, schemaOf(cw.config("a.yaml"), "A"), "other")
	requireRecursive(t, schemaOf(cw.config("a.yaml"), "A"), "other", "other")
}

func TestConfigWatcher_FilesThatReferenceEachOther(t *testing.T) {
	selfRef := func(ref string) string {
		return oas("a", "A", ref+"#/components/schemas/B") + `
    B:
      type: object
      properties:
        id:
          type: string
`
	}

	testcases := []struct {
		name  string
		files cycleFiles
		// configured are the files Mokapi finds, in this order
		configured []string
		// specs are the files that become a specification of a service
		specs []string
		check func(t *testing.T, cw *cycleWatcher)
	}{
		// files that work today
		{
			name: "control: a part of a specification that doesn't refer back",
			files: cycleFiles{
				"a.yaml": oas("a", "A", "b.yaml#/components/schemas/B"),
				"b.yaml": part("B", "#/components/schemas/B"),
			},
			configured: []string{"a.yaml", "b.yaml"},
			specs:      []string{"a.yaml"},
			check: func(t *testing.T, cw *cycleWatcher) {
				requireRecursive(t, schemaOf(cw.config("a.yaml"), "A"), "other")
				requireRecursive(t, schemaOf(cw.config("a.yaml"), "A"), "other", "other")
			},
		},
		{
			name: "control: a schema that refers to itself in the same file",
			files: cycleFiles{
				"a.yaml": oas("a", "A", "#/components/schemas/A"),
			},
			configured: []string{"a.yaml"},
			specs:      []string{"a.yaml"},
			check: func(t *testing.T, cw *cycleWatcher) {
				requireRecursive(t, schemaOf(cw.config("a.yaml"), "A"), "other", "other")
			},
		},
		// files that refer to each other
		{
			name: "two OpenAPI files in a directory",
			files: cycleFiles{
				"a.yaml": oas("a", "A", "b.yaml#/components/schemas/B"),
				"b.yaml": oas("b", "B", "a.yaml#/components/schemas/A"),
			},
			configured: []string{"a.yaml", "b.yaml"},
			specs:      []string{"a.yaml", "b.yaml"},
			check: func(t *testing.T, cw *cycleWatcher) {
				requireRecursive(t, schemaOf(cw.config("a.yaml"), "A"), "other")
				requireRecursive(t, schemaOf(cw.config("b.yaml"), "B"), "other")
			},
		},
		{
			name: "two OpenAPI files, only one is configured",
			files: cycleFiles{
				"a.yaml": oas("a", "A", "b.yaml#/components/schemas/B"),
				"b.yaml": oas("b", "B", "a.yaml#/components/schemas/A"),
			},
			configured: []string{"a.yaml"},
			specs:      []string{"a.yaml"},
			check:      func(t *testing.T, cw *cycleWatcher) { requireAAndB(t, cw) },
		},
		{
			name: "two JSON files",
			files: cycleFiles{
				"a.json": oasJson("a", "A", "b.json#/components/schemas/B"),
				"b.json": oasJson("b", "B", "a.json#/components/schemas/A"),
			},
			configured: []string{"a.json", "b.json"},
			specs:      []string{"a.json", "b.json"},
			check: func(t *testing.T, cw *cycleWatcher) {
				requireRecursive(t, schemaOf(cw.config("a.json"), "A"), "other")
				requireRecursive(t, schemaOf(cw.config("b.json"), "B"), "other")
			},
		},
		{
			name: "three OpenAPI files in a ring",
			files: cycleFiles{
				"a.yaml": oas("a", "A", "b.yaml#/components/schemas/B"),
				"b.yaml": oas("b", "B", "c.yaml#/components/schemas/C"),
				"c.yaml": oas("c", "C", "a.yaml#/components/schemas/A"),
			},
			configured: []string{"a.yaml", "b.yaml", "c.yaml"},
			specs:      []string{"a.yaml", "b.yaml", "c.yaml"},
			check: func(t *testing.T, cw *cycleWatcher) {
				requireRecursive(t, schemaOf(cw.config("a.yaml"), "A"), "other", "other")
			},
		},
		{
			name: "OpenAPI file and the part of a specification",
			files: cycleFiles{
				"a.yaml": oas("a", "A", "b.yaml#/components/schemas/B"),
				"b.yaml": part("B", "a.yaml#/components/schemas/A"),
			},
			configured: []string{"a.yaml", "b.yaml"},
			specs:      []string{"a.yaml"},
			check:      func(t *testing.T, cw *cycleWatcher) { requireAAndB(t, cw) },
		},
		{
			name: "the part of a specification is found before the file",
			files: cycleFiles{
				"a.yaml": oas("a", "A", "b.yaml#/components/schemas/B"),
				"b.yaml": part("B", "a.yaml#/components/schemas/A"),
			},
			configured: []string{"b.yaml", "a.yaml"},
			specs:      []string{"a.yaml"},
			check:      func(t *testing.T, cw *cycleWatcher) { requireAAndB(t, cw) },
		},
		{
			name: "schema files of an OpenAPI file that refer to each other",
			files: cycleFiles{
				"api.yaml":   fmt.Sprintf(api, "", ""),
				"Pet.yaml":   petFile,
				"Owner.yaml": ownerFile,
			},
			configured: []string{"Owner.yaml", "Pet.yaml", "api.yaml"},
			specs:      []string{"api.yaml"},
			check:      requirePetsAndOwners,
		},
		{
			name: "schema files of an OpenAPI file that refer to each other, only the OpenAPI file is configured",
			files: cycleFiles{
				"api.yaml":   fmt.Sprintf(api, "", ""),
				"Pet.yaml":   petFile,
				"Owner.yaml": ownerFile,
			},
			configured: []string{"api.yaml"},
			specs:      []string{"api.yaml"},
			check:      requirePetsAndOwners,
		},
		{
			name: "OpenAPI file that refers to its own file name",
			files: cycleFiles{
				"a.yaml": selfRef("a.yaml"),
			},
			configured: []string{"a.yaml"},
			specs:      []string{"a.yaml"},
			check: func(t *testing.T, cw *cycleWatcher) {
				requireRecursive(t, schemaOf(cw.config("a.yaml"), "A"), "other")
			},
		},
		{
			name: "OpenAPI file that refers to its own file name with a relative path",
			files: cycleFiles{
				"a.yaml": selfRef("./a.yaml"),
			},
			configured: []string{"a.yaml"},
			specs:      []string{"a.yaml"},
			check: func(t *testing.T, cw *cycleWatcher) {
				requireRecursive(t, schemaOf(cw.config("a.yaml"), "A"), "other")
			},
		},
		{
			name: "OpenAPI file that refers to its own URL",
			files: cycleFiles{
				"a.yaml": selfRef("foo:///a.yaml"),
			},
			configured: []string{"a.yaml"},
			specs:      []string{"a.yaml"},
			check: func(t *testing.T, cw *cycleWatcher) {
				requireRecursive(t, schemaOf(cw.config("a.yaml"), "A"), "other")
			},
		},
		{
			name: "two AsyncAPI files",
			files: cycleFiles{
				"a.yaml": asyncapi("a", "A", "b.yaml#/components/schemas/B"),
				"b.yaml": asyncapi("b", "B", "a.yaml#/components/schemas/A"),
			},
			configured: []string{"a.yaml", "b.yaml"},
			specs:      []string{"a.yaml", "b.yaml"},
			check: func(t *testing.T, cw *cycleWatcher) {
				for _, name := range []string{"a.yaml", "b.yaml"} {
					s := cw.config(name).Data().(*asyncapi3.Config).Components.Schemas[strings.ToUpper(name[:1])].Value.(*jsonSchema.Schema)
					require.NotNil(t, s.Properties.Get("other").Properties.Get("id"), name)
				}
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			cw := newCycleWatcher(t, tc.files)
			for _, name := range tc.configured {
				cw.send(name)
			}

			require.Eventually(t, func() bool {
				for _, name := range tc.specs {
					if cw.config(name) == nil {
						return false
					}
				}
				return true
			}, cycleTimeout, 10*time.Millisecond, "not all specifications are loaded, the load is stuck")
			if tc.check != nil {
				tc.check(t, cw)
			}
		})
	}
}

// runInChildProcess runs the calling test again in a process of its own and reports whether it is that
// process. A parent test returns right after the call. It is for failures that Go can't recover from,
// like a stack overflow or concurrent map writes: they end the whole test binary.
func runInChildProcess(t *testing.T) (isChild bool) {
	t.Helper()
	const child = "MOKAPI_TEST_CHILD_PROCESS"
	if os.Getenv(child) != "" {
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^"+t.Name()+"$")
	cmd.Env = append(os.Environ(), child+"=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		lines := strings.Split(string(out), "\n")
		require.NoError(t, err, strings.Join(lines[:min(len(lines), 6)], "\n"))
	}
	return false
}

// Two files that refer to each other are reloaded when one of them changes. A reload that never ends
// overflows the stack, so the test runs in a process of its own.
func TestConfigWatcher_ReloadOfFilesThatReferenceEachOther(t *testing.T) {
	if !runInChildProcess(t) {
		return
	}
	debug.SetMaxStack(64 << 20)

	files := cycleFiles{
		"a.yaml": oas("a", "A", "b.yaml#/components/schemas/B"),
		"b.yaml": oas("b", "B", "#/components/schemas/B"),
	}
	cw := newCycleWatcher(t, files)
	cw.send("a.yaml")
	cw.send("b.yaml")
	require.Eventually(t, func() bool { return cw.notifications("b.yaml") == 1 }, cycleTimeout, 10*time.Millisecond)

	// b now refers back to a, so a is loaded again because it refers to b
	cw.update("b.yaml", oas("b", "B", "a.yaml#/components/schemas/A"))

	require.Eventually(t, func() bool { return cw.notifications("a.yaml") == 2 }, cycleTimeout, 10*time.Millisecond)
	requireRecursive(t, schemaOf(cw.config("a.yaml"), "A"), "other")
	requireRecursive(t, schemaOf(cw.config("b.yaml"), "B"), "other")
}

// Two goroutines read the two files at the same time, e.g. a reload that was triggered by a change
// and a script that opens a file. Each one has to wait for the other to be done, never for itself.
func TestConfigWatcher_ReadOfFilesThatReferenceEachOtherAtTheSameTime(t *testing.T) {
	files := cycleFiles{
		"a.yaml": oas("a", "A", "b.yaml#/components/schemas/B"),
		"b.yaml": oas("b", "B", "a.yaml#/components/schemas/A"),
	}
	for i := 0; i < 30; i++ {
		cw := newCycleWatcher(t, files)
		var wg sync.WaitGroup
		for _, name := range []string{"a.yaml", "b.yaml"} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, _ = cw.w.Read(&url.URL{Scheme: "foo", Path: "/" + name}, nil)
			}()
		}

		done := make(chan struct{})
		go func() { wg.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(cycleTimeout):
			require.FailNow(t, "reading both files at the same time is stuck", "round %v", i)
		}
	}
}

// commonSchemas is a part of a specification that several APIs use. The property refers to a schema
// again, so parsing it has to write into the schema, and "version" tells which save the data is from.
func commonSchemas(version int) string {
	return fmt.Sprintf(`
openapi: 3.0.1
components:
  schemas:
    X:
      type: object
      properties:
        version:
          type: string
          enum: [v%v]
        first:
          $ref: '#/components/schemas/Y'
        second:
          $ref: '#/components/schemas/Y'
    Y:
      type: object
      properties:
        id:
          type: string
        child:
          $ref: '#/components/schemas/Z'
    Z:
      type: object
      properties:
        id:
          type: string
`, version)
}

// Several files use one common file and it is saved again and again. Each save reloads the files in
// goroutines of their own, which must not write into the data of the common file at the same time.
// Concurrent map writes can't be recovered from, so the test runs in a process of its own.
func TestConfigWatcher_SeveralFilesUseOneCommonFileThatIsSavedAgainAndAgain(t *testing.T) {
	if !runInChildProcess(t) {
		return
	}

	files := cycleFiles{"common.yaml": commonSchemas(0)}
	apis := []string{"api1.yaml", "api2.yaml", "api3.yaml"}
	for i, name := range apis {
		files[name] = oas(fmt.Sprintf("api%v", i+1), "A", "common.yaml#/components/schemas/X")
	}
	cw := newCycleWatcher(t, files)
	cw.send("common.yaml")
	for _, name := range apis {
		cw.send(name)
	}

	const saves = 25
	for v := 1; v <= saves; v++ {
		cw.update("common.yaml", commonSchemas(v))
	}

	for _, name := range apis {
		require.Eventually(t, func() bool {
			c := cw.config(name)
			if c == nil {
				return false
			}
			version := reach(schemaOf(c, "A"), "other", "version")
			return version != nil && len(version.Enum) == 1 && fmt.Sprint(version.Enum[0]) == fmt.Sprintf("v%v", saves)
		}, 10*time.Second, 10*time.Millisecond, "%v doesn't have the last version of the common file", name)
	}
}

// ringOfParts are files that refer to the next one and to the one after it, so every file is
// connected with all others. A spec in api.yaml uses the first one.
func ringOfParts(n int) (files cycleFiles, names []string) {
	files = cycleFiles{}
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("part%02d.yaml", i)
		names = append(names, name)
		files[name] = fmt.Sprintf(`
openapi: 3.0.1
components:
  schemas:
    S:
      type: object
      properties:
        id:
          type: string
        next:
          $ref: 'part%02d.yaml#/components/schemas/S'
        skip:
          $ref: 'part%02d.yaml#/components/schemas/S'
`, (i+1)%n, (i+2)%n)
	}
	files["api.yaml"] = oas("api", "A", "part00.yaml#/components/schemas/S")
	return files, append(names, "api.yaml")
}

// Every reference of a file is resolved once per load. If it were resolved at every use, the effort
// would double with every file of the ring. Without the limit the stack overflows, which Go can't
// recover from, so the test runs in a process of its own.
func TestConfigWatcher_ManyFilesThatReferenceEachOther(t *testing.T) {
	if !runInChildProcess(t) {
		return
	}
	files, names := ringOfParts(60)
	cw := newCycleWatcher(t, files)

	for _, name := range names {
		cw.send(name)
	}
	require.Eventually(t, func() bool { return cw.config("api.yaml") != nil },
		5*time.Second, 10*time.Millisecond, "the files aren't loaded, the load is stuck or takes too long")

	requireRecursive(t, schemaOf(cw.config("api.yaml"), "A"), "other", "next")
	requireRecursive(t, schemaOf(cw.config("api.yaml"), "A"), "other", "next", "skip", "next")
}

// A file that has nothing to do with the files that refer to each other is loaded, whether it is found
// before or after them.
func TestConfigWatcher_FileThatIsNotPartOfTheCycleIsLoaded(t *testing.T) {
	files := cycleFiles{
		"before.yaml": oas("before", "Before", "#/components/schemas/Before"),
		"a.yaml":      oas("a", "A", "b.yaml#/components/schemas/B"),
		"b.yaml":      oas("b", "B", "a.yaml#/components/schemas/A"),
		"after.yaml":  oas("after", "After", "#/components/schemas/After"),
	}
	cw := newCycleWatcher(t, files)
	for _, name := range []string{"before.yaml", "a.yaml", "b.yaml", "after.yaml"} {
		cw.send(name)
	}

	require.Eventually(t, func() bool {
		return cw.config("before.yaml") != nil && cw.config("after.yaml") != nil
	}, cycleTimeout, 10*time.Millisecond, "a file that doesn't refer to the others isn't loaded")
}

// holdLoad lets the provider wait while it reads name, until release is called. held is closed when the
// provider waits, so the load that needs the file is running.
func (cw *cycleWatcher) holdLoad(name string) (held <-chan struct{}, release func()) {
	reading, gate := make(chan struct{}), make(chan struct{})
	var reached, released sync.Once
	cw.beforeRead = func(path string) {
		if path == "/"+name {
			reached.Do(func() { close(reading) })
			<-gate
		}
	}
	return reading, func() { released.Do(func() { close(gate) }) }
}

func (cw *cycleWatcher) requireHeld(held <-chan struct{}) {
	cw.t.Helper()
	select {
	case <-held:
	case <-time.After(cycleTimeout):
		require.Fail(cw.t, "the load doesn't read the file")
	}
}

// A file that is already parsed is returned at once, also while a load is running that waits for a
// slow source.
func TestConfigWatcher_ReadOfParsedFileDoesNotWaitForRunningLoad(t *testing.T) {
	files := cycleFiles{
		"done.yaml": oas("done", "Done", "#/components/schemas/Done"),
		"a.yaml":    oas("a", "A", "slow.yaml#/components/schemas/S"),
		"slow.yaml": part("S", "#/components/schemas/S"),
	}
	cw := newCycleWatcher(t, files)
	cw.send("done.yaml")
	require.Eventually(t, func() bool { return cw.config("done.yaml") != nil }, cycleTimeout, 10*time.Millisecond)

	held, release := cw.holdLoad("slow.yaml")
	defer release()
	cw.send("a.yaml")
	cw.requireHeld(held)

	read := make(chan error, 1)
	go func() {
		_, err := cw.w.Read(&url.URL{Scheme: "foo", Path: "/done.yaml"}, nil)
		read <- err
	}()
	select {
	case err := <-read:
		require.NoError(t, err)
	case <-time.After(cycleTimeout):
		require.Fail(t, "the read of a parsed file waits for the load")
	}
}

// A script that a load has started, e.g. by its listener, opens a file that no load has parsed yet. It
// waits for the next load but not for the one it comes from, because that has ended.
func TestConfigWatcher_ReadByListenerOfFilesThatReferenceEachOther(t *testing.T) {
	files := cycleFiles{
		"a.yaml": oas("a", "A", "b.yaml#/components/schemas/B"),
		"b.yaml": part("B", "a.yaml#/components/schemas/A"),
		"c.yaml": part("C", "d.yaml#/components/schemas/D"),
		"d.yaml": part("D", "c.yaml#/components/schemas/C"),
	}
	cw := newCycleWatcher(t, files)
	opened := make(chan error, 1)
	cw.w.AddListener(func(e dynamic.ConfigEvent) {
		if e.Config.Info.Url.Path != "/a.yaml" {
			return
		}
		_, err := cw.w.Read(&url.URL{Scheme: "foo", Path: "/c.yaml"}, nil)
		opened <- err
	})

	cw.send("a.yaml")

	select {
	case err := <-opened:
		require.NoError(t, err)
	case <-time.After(cycleTimeout):
		require.Fail(t, "the file opened by the listener isn't loaded")
	}
}

// The watcher is stopped while a load waits for a slow source. The load ends when the source answers,
// and nothing else waits for it.
func TestConfigWatcher_StopWhileLoadWaitsForSource(t *testing.T) {
	files := cycleFiles{
		"a.yaml":    oas("a", "A", "slow.yaml#/components/schemas/S"),
		"slow.yaml": part("S", "#/components/schemas/S"),
	}
	cw := newCycleWatcher(t, files)
	held, release := cw.holdLoad("slow.yaml")
	cw.send("a.yaml")
	cw.requireHeld(held)

	stopped := make(chan struct{})
	go func() {
		cw.pool.Stop()
		close(stopped)
	}()
	release()

	select {
	case <-stopped:
	case <-time.After(cycleTimeout):
		require.Fail(t, "the watcher doesn't stop after the load has ended")
	}
}

// sharedParts is a part of a specification with schemas that share other schemas through allOf,
// additionalProperties, anyOf and items. Completing the first one writes into the others.
const sharedParts = `
openapi: 3.0.1
components:
  schemas:
    X:
      type: object
      properties:
        list:
          type: array
          items:
            allOf:
              - $ref: '#/components/schemas/Y'
              - type: object
                additionalProperties:
                  $ref: '#/components/schemas/Y'
    Y:
      type: object
      additionalProperties:
        anyOf:
          - $ref: '#/components/schemas/Z'
    Z:
      type: object
      properties:
        n:
          type: string
        m:
          type: array
          items:
            $ref: '#/components/schemas/W'
    W:
      type: string
`

// requireNoWriteWhileInUse loads the first API, reads the schema of it all the time as an API in use does,
// and loads the other APIs meanwhile. The race detector or the runtime end the process if a load writes
// into what the first API reads. The crash can't be recovered from, so the callers run in a process of
// its own.
func requireNoWriteWhileInUse(t *testing.T, files cycleFiles, names []string, inUse func(c *dynamic.Config) *schema.Schema) *cycleWatcher {
	t.Helper()
	cw := newCycleWatcher(t, files)
	cw.send(names[0])
	require.Eventually(t, func() bool { return cw.config(names[0]) != nil }, cycleTimeout, 10*time.Millisecond)

	stop := make(chan struct{})
	var used sync.WaitGroup
	used.Add(1)
	go func() {
		defer used.Done()
		first := inUse(cw.config(names[0]))
		for {
			select {
			case <-stop:
				return
			default:
				_ = schema.ConvertToJsonSchema(first).String()
			}
		}
	}()

	for _, name := range names[1:] {
		cw.send(name)
	}
	require.Eventually(t, func() bool { return cw.config(names[len(names)-1]) != nil }, 10*time.Second, 10*time.Millisecond)
	close(stop)
	used.Wait()
	return cw
}

// manyApis returns the files of n APIs that are made by api and the names of them.
func manyApis(n int, common cycleFiles, api func(i int) string) (cycleFiles, []string) {
	files := common
	var names []string
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("api%v.yaml", i)
		names = append(names, name)
		files[name] = api(i)
	}
	return files, names
}

// An API is in use while other APIs that refer to the same schema of one common file are loaded. The
// first API completed the schema, so the others only read it.
func TestConfigWatcher_ApiInUseWhileOthersReferToTheSameSchema(t *testing.T) {
	if !runInChildProcess(t) {
		return
	}
	files, names := manyApis(30, cycleFiles{"common.yaml": sharedParts}, func(i int) string {
		return oas(fmt.Sprintf("api%v", i), "A", "common.yaml#/components/schemas/X")
	})

	requireNoWriteWhileInUse(t, files, names, func(c *dynamic.Config) *schema.Schema { return schemaOf(c, "A") })
}

// pathSchema is the schema of the response that the path of oas returns.
func pathSchema(c *dynamic.Config, path string) *schema.Schema {
	return c.Data().(*openapi.Config).Paths.Lookup(path).Value.Get.Responses.GetResponse(200).Content["application/json"].Schema
}

// The schema that the path of an API returns is in use, because the file has parsed it. Other files
// that refer to it don't parse it again.
func TestConfigWatcher_ApiInUseWhileOthersReferToItsPathSchema(t *testing.T) {
	if !runInChildProcess(t) {
		return
	}
	const pathRef = "api0.yaml#/paths/~1api0/get/responses/200/content/application~1json/schema"
	files, names := manyApis(30, cycleFiles{}, func(i int) string {
		if i == 0 {
			return oas("api0", "A", "#/components/schemas/A")
		}
		return oas(fmt.Sprintf("api%v", i), "A", pathRef)
	})

	cw := requireNoWriteWhileInUse(t, files, names, func(c *dynamic.Config) *schema.Schema { return pathSchema(c, "/api0") })

	requireRecursive(t, schemaOf(cw.config("api1.yaml"), "A"), "other")
}

// listOfItems is a schema of a common file whose items are what the referring schema names T.
const listOfItems = `
openapi: 3.0.1
components:
  schemas:
    List:
      type: array
      items:
        $dynamicRef: '#T'
`

// apiWithItems is an API whose schema refers to List and names the type of the items.
func apiWithItems(title, itemType string) string {
	return fmt.Sprintf(`
openapi: 3.0.1
info:
  title: %[1]v
paths:
  /%[1]v:
    get:
      responses:
        "200":
          description: ok
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/A'
components:
  schemas:
    A:
      $ref: 'common.yaml#/components/schemas/List'
      $defs:
        item:
          $dynamicAnchor: T
          type: %[2]v
`, title, itemType)
}

// The result of a $dynamicRef depends on the schema that refers to the common file, so each of them
// completes a copy, while the first API is in use.
func TestConfigWatcher_ApiInUseWhileOthersReferToSchemaWithDynamicRef(t *testing.T) {
	if !runInChildProcess(t) {
		return
	}
	itemType := func(i int) string { return []string{"string", "integer"}[i%2] }
	files, names := manyApis(30, cycleFiles{"common.yaml": listOfItems}, func(i int) string {
		return apiWithItems(fmt.Sprintf("api%v", i), itemType(i))
	})

	cw := requireNoWriteWhileInUse(t, files, names, func(c *dynamic.Config) *schema.Schema { return schemaOf(c, "A") })

	for i, name := range names {
		items := schemaOf(cw.config(name), "A").Items
		require.NotNil(t, items, name)
		require.Equal(t, itemType(i), items.Type.String(), name)
	}
}

// ring is n AsyncAPI files that refer to the next one, the last one refers to the first. The schema of
// each file has the property "version" with the version of its file. AsyncAPI files fail when a
// reference can't be resolved, other than OpenAPI files, where an operation only logs it.
type ring struct {
	size     int
	versions []string
}

func newRing(size int) *ring {
	r := &ring{size: size}
	for i := 0; i < size; i++ {
		r.versions = append(r.versions, "v1")
	}
	return r
}

func (r *ring) name(i int) string { return fmt.Sprintf("f%d.yaml", i%r.size) }

// file is the content of file i. A broken file has a second channel whose message refers to a file that
// doesn't exist. It comes after the channel that reads the other files of the ring, so the file fails
// when they are loaded.
func (r *ring) file(i int, broken bool) string {
	extra := ""
	if broken {
		extra = brokenChannel
	}
	return fmt.Sprintf(`
asyncapi: 3.0.0
info:
  title: f%[1]d
  version: '1.0'
channels:
  f%[1]d:
    address: f%[1]d
    messages:
      msg:
        payload:
          $ref: '#/components/schemas/S'
%[4]v
components:
  schemas:
    S:
      type: object
      properties:
        version:
          type: string
          enum: [%[2]v]
        other:
          $ref: '%[3]v#/components/schemas/S'
`, i, r.versions[i], r.name(i+1), extra)
}

const brokenChannel = `  broken:
    address: broken
    messages:
      msg:
        payload:
          $ref: 'missing.yaml#/components/schemas/B'`

func (r *ring) files() cycleFiles {
	files := cycleFiles{}
	for i := 0; i < r.size; i++ {
		files[r.name(i)] = r.file(i, false)
	}
	return files
}

// requireVersions expects that each file has the version of the file it refers to.
func (r *ring) requireVersions(t *testing.T, cw *cycleWatcher) {
	t.Helper()
	for i := 0; i < r.size; i++ {
		require.Eventually(t, func() bool {
			c := cw.config(r.name(i))
			if c == nil {
				return false
			}
			version := ringSchema(c).Properties.Get("other").Properties.Get("version")
			return version != nil && len(version.Enum) == 1 && fmt.Sprint(version.Enum[0]) == r.versions[(i+1)%r.size]
		}, cycleTimeout, 10*time.Millisecond, "%v doesn't have the version %v of %v", r.name(i), r.versions[(i+1)%r.size], r.name(i+1))
	}
}

// ringSchema is the schema S of a file of a ring.
func ringSchema(c *dynamic.Config) *jsonSchema.Schema {
	return c.Data().(*asyncapi3.Config).Components.Schemas["S"].Value.(*jsonSchema.Schema)
}

func (r *ring) send(cw *cycleWatcher) {
	for i := 0; i < r.size; i++ {
		cw.send(r.name(i))
	}
}

// loadError returns the error of the newest content of the file, empty if there is none.
func (cw *cycleWatcher) loadError(name string) string {
	if e := cw.config(name).LoadState().Error; e != nil {
		return e.Message
	}
	return ""
}

func (cw *cycleWatcher) notificationsOf(r *ring) []int {
	var counts []int
	for i := 0; i < r.size; i++ {
		counts = append(counts, cw.notifications(r.name(i)))
	}
	return counts
}

func TestConfigWatcher_RingOfFiles(t *testing.T) {
	for _, size := range []int{2, 3} {
		t.Run(fmt.Sprintf("%d files", size), func(t *testing.T) {
			t.Run("after a change of one file every file is parsed once and has the new data", func(t *testing.T) {
				r := newRing(size)
				cw := newCycleWatcher(t, r.files())
				r.send(cw)
				r.requireVersions(t, cw)
				before := cw.notificationsOf(r)

				r.versions[1] = "v2"
				cw.update(r.name(1), r.file(1, false))

				r.requireVersions(t, cw)
				// no file is loaded again and again
				time.Sleep(300 * time.Millisecond)
				after := cw.notificationsOf(r)
				for i := range before {
					require.Equal(t, before[i]+1, after[i], r.name(i))
				}
			})

			t.Run("a file with an error keeps its last version and works after its fix", func(t *testing.T) {
				r := newRing(size)
				files := r.files()
				files["unrelated.yaml"] = oas("unrelated", "U", "#/components/schemas/U")
				cw := newCycleWatcher(t, files)
				r.send(cw)
				cw.send("unrelated.yaml")
				r.requireVersions(t, cw)
				require.Eventually(t, func() bool { return cw.config("unrelated.yaml") != nil }, cycleTimeout, 10*time.Millisecond)
				unrelated := cw.notifications("unrelated.yaml")

				r.versions[1] = "v2"
				cw.update(r.name(1), r.file(1, true))

				require.Eventually(t, func() bool { return cw.loadError(r.name(1)) != "" }, cycleTimeout, 10*time.Millisecond)
				require.Contains(t, cw.loadError(r.name(1)), "missing.yaml")
				require.Equal(t, "v1", fmt.Sprint(ringSchema(cw.config(r.name(1))).Properties.Get("version").Enum[0]), "the last good version is kept")
				require.Equal(t, unrelated, cw.notifications("unrelated.yaml"), "the unrelated file isn't touched")

				cw.update(r.name(1), r.file(1, false))

				r.requireVersions(t, cw)
				require.Empty(t, cw.loadError(r.name(1)))
			})

			t.Run("the first file of a load fails after the others were published, a file that uses one of them fails too", func(t *testing.T) {
				r := newRing(size)
				files := r.files()
				files[r.name(0)] = r.file(0, true)
				files["user.yaml"] = asyncapi("user", "U", r.name(1)+"#/components/schemas/S")
				cw := newCycleWatcher(t, files)

				// f0 reads the other files first and fails after that
				cw.send(r.name(0))
				cw.send("user.yaml")
				_, err := cw.w.Read(&url.URL{Scheme: "foo", Path: "/user.yaml"}, nil)

				require.Error(t, err)
				require.Contains(t, err.Error(), "missing.yaml")
				require.Nil(t, cw.config("user.yaml"))

				cw.update(r.name(0), r.file(0, false))

				r.requireVersions(t, cw)
				require.Eventually(t, func() bool { return cw.config("user.yaml") != nil }, cycleTimeout, 10*time.Millisecond, "the file that uses the others works after the fix")
			})

			t.Run("a file is deleted and restored", func(t *testing.T) {
				r := newRing(size)
				cw := newCycleWatcher(t, r.files())
				r.send(cw)
				r.requireVersions(t, cw)

				cw.deliver(dynamic.Delete, r.name(1))
				r.versions[1] = "v2"
				cw.update(r.name(1), r.file(1, false))

				r.requireVersions(t, cw)
			})
		})
	}
}

// A specification that is made of several files is merged: all components of a file are read, also the
// ones no API uses. They are read while other files refer to them. The race can't be recovered from,
// so the test runs in a process of its own.
func TestConfigWatcher_MergeOfComponentsWhileOthersReferToUnusedSchemas(t *testing.T) {
	if !runInChildProcess(t) {
		return
	}
	const n = 60
	var common strings.Builder
	common.WriteString("openapi: 3.0.1\ninfo: {title: common, version: '1'}\ncomponents:\n  schemas:\n    Y: {type: object, properties: {n: {type: string}}}\n")
	files := cycleFiles{}
	for i := 0; i < n; i++ {
		fmt.Fprintf(&common, "    X%v: {type: object, properties: {l: {type: array, items: {$ref: '#/components/schemas/Y'}}}}\n", i)
		files[fmt.Sprintf("api%v.yaml", i)] = oas(fmt.Sprintf("api%v", i), "A", fmt.Sprintf("common.yaml#/components/schemas/X%v", i))
	}
	files["common.yaml"] = common.String()
	cw := newCycleWatcher(t, files)
	cw.send("common.yaml")
	require.Eventually(t, func() bool { return cw.config("common.yaml") != nil }, 5*time.Second, time.Millisecond)

	merging, merged := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(merged)
		published := cw.config("common.yaml").Data().(*openapi.Config)
		for {
			select {
			case <-merging:
				return
			default:
				(&openapi.Config{}).Patch(published)
			}
		}
	}()
	for i := 0; i < n; i++ {
		cw.send(fmt.Sprintf("api%v.yaml", i))
	}
	require.Eventually(t, func() bool { return cw.config(fmt.Sprintf("api%v.yaml", n-1)) != nil }, 10*time.Second, time.Millisecond)
	close(merging)
	<-merged
}

// A file refers to a part of a schema and another file to the whole schema later: the whole schema has
// all its parts, also the ones nobody has used yet.
func TestConfigWatcher_SchemaAfterAPartOfIt(t *testing.T) {
	cw := newCycleWatcher(t, cycleFiles{
		"common.yaml": `
openapi: 3.0.1
components:
  schemas:
    X:
      type: object
      properties:
        first: { $ref: '#/components/schemas/Y' }
        second: { $ref: '#/components/schemas/Y' }
    Y: { type: object, properties: { n: { type: string } } }
`,
		"api1.yaml": oas("api1", "A", "common.yaml#/components/schemas/X/properties/first"),
		"api2.yaml": oas("api2", "A", "common.yaml#/components/schemas/X"),
	})
	for _, f := range []string{"common.yaml", "api1.yaml", "api2.yaml"} {
		cw.send(f)
	}

	require.Eventually(t, func() bool { return cw.config("api2.yaml") != nil }, 5*time.Second, time.Millisecond)
	s := schemaOf(cw.config("api2.yaml"), "A")
	require.NotNil(t, reach(s, "other", "first", "n"), "first")
	require.NotNil(t, reach(s, "other", "second", "n"), "second")
}

// Anchors of another file are found where the file has parsed them: in the schema of a path or the $defs
// of a schema file. An anchor in a component that no path uses is not found, as it was before.
func TestConfigWatcher_AnchorOfAnotherFile(t *testing.T) {
	testcases := []struct {
		name   string
		files  cycleFiles
		send   []string
		found  bool
		reachY bool
	}{
		{
			name: "in the $defs of a schema file",
			files: cycleFiles{
				"Defs.yaml": `
type: object
$defs:
  a:
    $anchor: foo
    type: object
    properties:
      n: { type: string }
      y: { $ref: '#/$defs/Y' }
  Y: { type: object, properties: { k: { type: string } } }
`,
				"api.yaml": oas("api", "A", "Defs.yaml#foo"),
			},
			send:  []string{"api.yaml"},
			found: true,
		},
		{
			name: "in a component that no path uses",
			files: cycleFiles{
				"common.yaml": `
openapi: 3.0.1
components:
  schemas:
    Anchored:
      $anchor: foo
      type: object
      properties:
        n: { type: string }
        y: { $ref: '#/components/schemas/Y' }
    Y: { type: object, properties: { k: { type: string } } }
`,
				"api.yaml": oas("api", "A", "common.yaml#foo"),
			},
			send:  []string{"common.yaml", "api.yaml"},
			found: false,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			cw := newCycleWatcher(t, tc.files)
			for _, name := range tc.send {
				cw.send(name)
			}

			require.Eventually(t, func() bool { return cw.config("api.yaml") != nil }, cycleTimeout, 10*time.Millisecond)
			s := schemaOf(cw.config("api.yaml"), "A")
			require.Equal(t, tc.found, reach(s, "other", "n") != nil)
			require.Equal(t, tc.found, reach(s, "other", "y", "k") != nil, "the references of the anchor are resolved")
		})
	}
}

// manySchemas is a common file with the schemas X0 to X<n> that all use the schema Y, which uses Z.
func manySchemas(n int) string {
	var sb strings.Builder
	sb.WriteString("openapi: 3.0.1\ncomponents:\n  schemas:\n")
	sb.WriteString("    Y: {type: object, additionalProperties: {$ref: '#/components/schemas/Z'}}\n")
	sb.WriteString("    Z: {type: object, properties: {n: {type: string}, m: {type: array, items: {type: string}}}}\n")
	for i := 0; i < n; i++ {
		fmt.Fprintf(&sb, "    X%[1]d: {type: object, properties: {l: {type: array, items: {$ref: '#/components/schemas/Y'}}, v: {type: string, enum: [x%[1]d]}}}\n", i)
	}
	return sb.String()
}

// An API is in use while other APIs refer to other schemas of the same file, which use the same schemas.
// A load completes a schema in the copy of the file, it doesn't write into schemas that are read.
func TestConfigWatcher_ApiInUseWhileOthersReferToOtherSchemasOfTheSameFile(t *testing.T) {
	if !runInChildProcess(t) {
		return
	}
	const apis = 30
	files, names := manyApis(apis, cycleFiles{"common.yaml": manySchemas(apis)}, func(i int) string {
		return oas(fmt.Sprintf("api%v", i), "A", fmt.Sprintf("common.yaml#/components/schemas/X%v", i))
	})

	cw := requireNoWriteWhileInUse(t, files, names, func(c *dynamic.Config) *schema.Schema { return schemaOf(c, "A") })

	for i, name := range names {
		v := reach(schemaOf(cw.config(name), "A"), "other", "v")
		require.NotNil(t, v, name)
		require.Equal(t, fmt.Sprintf("x%v", i), fmt.Sprint(v.Enum[0]))
		require.NotNil(t, reach(schemaOf(cw.config(name), "A"), "other", "l", "[]"), name)
	}
}

// An API uses a part of a schema while other APIs refer to the whole schema. The part is in use, so the
// whole schema is completed on a copy of its own.
func TestConfigWatcher_ApiInUseWhileOthersReferToTheWholeSchemaOfAPartItUses(t *testing.T) {
	if !runInChildProcess(t) {
		return
	}
	files, names := manyApis(30, cycleFiles{"common.yaml": sharedParts}, func(i int) string {
		ref := "common.yaml#/components/schemas/X"
		if i == 0 {
			ref += "/properties/list"
		}
		return oas(fmt.Sprintf("api%v", i), "A", ref)
	})

	cw := requireNoWriteWhileInUse(t, files, names, func(c *dynamic.Config) *schema.Schema { return schemaOf(c, "A") })

	list := reach(schemaOf(cw.config("api1.yaml"), "A"), "other", "list")
	require.NotNil(t, list)
	require.NotNil(t, list.Items, "the whole schema has the part that api0 uses")
	require.NotEmpty(t, list.Items.AllOf)
}

// Files of other types complete the values they refer to as well: an AsyncAPI file refers to a schema of
// another AsyncAPI file that uses a third schema.
func TestConfigWatcher_AsyncApiFilesReferToSchemasOfAnotherFile(t *testing.T) {
	common := asyncapi("common", "X", "#/components/schemas/Y") + `
    Y:
      type: object
      properties:
        k:
          type: string
`
	files := cycleFiles{"common.yaml": common}
	var names []string
	for i := 0; i < 5; i++ {
		name := fmt.Sprintf("api%v.yaml", i)
		names = append(names, name)
		files[name] = asyncapi(fmt.Sprintf("api%v", i), "A", "common.yaml#/components/schemas/X")
	}
	cw := newCycleWatcher(t, files)
	cw.send("common.yaml")
	for _, name := range names {
		cw.send(name)
	}

	for _, name := range names {
		require.Eventually(t, func() bool { return cw.config(name) != nil }, cycleTimeout, 10*time.Millisecond, name)
		a := cw.config(name).Data().(*asyncapi3.Config).Components.Schemas["A"].Value.(*jsonSchema.Schema)
		other := a.Properties.Get("other")
		require.NotNil(t, other, name)
		require.NotNil(t, other.Properties.Get("other").Properties.Get("k"), "the schema that X refers to is complete: %v", name)
	}
}

// A schema of a file that is published already refers to a file that refers back to it. The file that
// comes later reads the schema, it doesn't wait for itself.
func TestConfigWatcher_FileThatReferencesAPublishedFileThatReferencesBack(t *testing.T) {
	files := cycleFiles{
		"common.yaml": part("X", "b.yaml#/components/schemas/Y"),
		"b.yaml":      oas("b", "Y", "common.yaml#/components/schemas/X"),
	}
	cw := newCycleWatcher(t, files)
	cw.send("common.yaml")
	cw.send("b.yaml")

	require.Eventually(t, func() bool { return cw.config("b.yaml") != nil }, cycleTimeout, 10*time.Millisecond)
	requireRecursive(t, schemaOf(cw.config("b.yaml"), "Y"), "other")
	requireRecursive(t, schemaOf(cw.config("b.yaml"), "Y"), "other", "other")

	// a change of b is read by the schema of the file that was published before
	cw.update("b.yaml", oas("b", "Y", "common.yaml#/components/schemas/X")+"    Added:\n      type: string\n")
	require.Eventually(t, func() bool { return cw.notifications("b.yaml") == 2 }, cycleTimeout, 10*time.Millisecond)
	requireRecursive(t, schemaOf(cw.config("b.yaml"), "Y"), "other", "other")
}

// commonWithNestedDynamicRef is a common file without a $dynamicRef whose schema refers to a schema of
// a nested file that has one.
const commonWithNestedDynamicRef = `
openapi: 3.0.1
components:
  schemas:
    X:
      $ref: 'nested.yaml#/components/schemas/List'
`

// apiWithItemsOfX is an API whose schema refers to X and names the type of the items.
func apiWithItemsOfX(title, itemType string) string {
	return strings.Replace(apiWithItems(title, itemType), "common.yaml#/components/schemas/List", "common.yaml#/components/schemas/X", 1)
}

// A schema of a common file reaches a $dynamicRef only through a nested file. The result of the
// $dynamicRef depends on the schema that refers to the common file, so each API has the type it names,
// whichever API is loaded first.
func TestConfigWatcher_DynamicRefReachedThroughNestedFile(t *testing.T) {
	types := []string{"string", "integer", "number"}
	for _, order := range [][]int{{0, 1, 2}, {2, 1, 0}} {
		t.Run(fmt.Sprintf("loaded in the order %v", order), func(t *testing.T) {
			files := cycleFiles{"common.yaml": commonWithNestedDynamicRef, "nested.yaml": listOfItems}
			for i, itemType := range types {
				files[fmt.Sprintf("api%v.yaml", i)] = apiWithItemsOfX(fmt.Sprintf("api%v", i), itemType)
			}
			cw := newCycleWatcher(t, files)
			cw.send("common.yaml")
			for _, i := range order {
				cw.send(fmt.Sprintf("api%v.yaml", i))
			}

			for i, itemType := range types {
				name := fmt.Sprintf("api%v.yaml", i)
				require.Eventually(t, func() bool { return cw.config(name) != nil }, cycleTimeout, 10*time.Millisecond, name)
				items := schemaOf(cw.config(name), "A").Items
				require.NotNil(t, items, name)
				require.Equal(t, itemType, items.Type.String(), name)
			}
		})
	}
}

// publishedCommonThatReferencesBack is a part whose schema X refers to a schema of api.yaml. Nobody
// has used X when it is published, so the references of the file don't have api.yaml yet.
const publishedCommonThatReferencesBack = `
openapi: 3.0.1
components:
  schemas:
    X:
      type: object
      properties:
        y:
          $ref: 'api.yaml#/components/schemas/Y'
`

// apiThatUsesCommon uses X of the common file. A broken API has a path that fails after the one that
// reads the common file.
func apiThatUsesCommon(version string, broken bool) string {
	return apiThatUses("common.yaml#/components/schemas/X", version, broken)
}

// apiThatUses is an API whose schema A refers to ref, which refers back to Y of the API.
func apiThatUses(ref string, version string, broken bool) string {
	extra := ""
	if broken {
		extra = "  /broken:\n    parameters:\n      - $ref: 'missing.yaml#/components/parameters/P'\n"
	}
	return fmt.Sprintf(`
openapi: 3.0.1
info:
  title: api
paths:
  /a:
    get:
      responses:
        "200":
          description: ok
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/A'
%[2]v
components:
  schemas:
    A:
      type: object
      properties:
        x:
          $ref: '%[3]v'
    Y:
      type: object
      properties:
        version:
          type: string
          enum: [%[1]v]
`, version, extra, ref)
}

func versionOfY(c *dynamic.Config) *schema.Schema {
	return reach(schemaOf(c, "A"), "other", "y", "version")
}

// api.yaml uses a schema of a published file that refers back to api.yaml, and fails after that. The
// published file has no data of the failed load for the others.
func TestConfigWatcher_FileThatFailsAfterUsingASchemaOfAPublishedFileThatReferencesBack(t *testing.T) {
	cw := newCycleWatcher(t, cycleFiles{
		"common.yaml": publishedCommonThatReferencesBack,
		"api.yaml":    apiThatUsesCommon("v1", true),
		"api2.yaml":   oas("api2", "A", "common.yaml#/components/schemas/X"),
	})
	cw.send("common.yaml")
	cw.send("api.yaml")
	cw.send("api2.yaml")

	require.Eventually(t, func() bool { return cw.config("api2.yaml") != nil }, cycleTimeout, 10*time.Millisecond)
	require.Nil(t, cw.config("api.yaml"), "the file with the error isn't loaded")
	require.Nil(t, versionOfY(cw.config("api2.yaml")), "api2 doesn't get the data of the file that failed")

	cw.update("api.yaml", apiThatUsesCommon("v1", false))

	require.Eventually(t, func() bool {
		v := versionOfY(cw.config("api2.yaml"))
		return v != nil && fmt.Sprint(v.Enum[0]) == "v1"
	}, cycleTimeout, 10*time.Millisecond, "api2 works after the fix")
}

// A file that refers to a schema of a published file that refers back to it is changed. The others that
// use the schema have the new data.
func TestConfigWatcher_ChangeOfFileThatAPublishedFileReferencesBack(t *testing.T) {
	cw := newCycleWatcher(t, cycleFiles{
		"common.yaml": publishedCommonThatReferencesBack,
		"api.yaml":    apiThatUsesCommon("v1", false),
		"api2.yaml":   oas("api2", "A", "common.yaml#/components/schemas/X"),
	})
	cw.send("common.yaml")
	cw.send("api.yaml")
	cw.send("api2.yaml")
	require.Eventually(t, func() bool {
		return cw.config("api2.yaml") != nil && versionOfY(cw.config("api2.yaml")) != nil
	}, cycleTimeout, 10*time.Millisecond)

	cw.update("api.yaml", apiThatUsesCommon("v2", false))

	require.Eventually(t, func() bool {
		v := versionOfY(cw.config("api2.yaml"))
		return v != nil && fmt.Sprint(v.Enum[0]) == "v2"
	}, cycleTimeout, 10*time.Millisecond, "api2 has the new data")
}

// serviceFile is one file of an API that is made of several files. It has a path for each of the
// schemas X0 to X<n> of the common file.
func serviceFile(prefix string, n int) string {
	var sb strings.Builder
	sb.WriteString("openapi: 3.0.1\ninfo:\n  title: service\n  version: '1.0'\npaths:\n")
	for i := 0; i < n; i++ {
		fmt.Fprintf(&sb, `  /%[1]v%[2]d:
    get:
      responses:
        "200":
          description: ok
          content:
            application/json:
              schema:
                $ref: 'common.yaml#/components/schemas/X%[2]d'
`, prefix, i)
	}
	return sb.String()
}

// The files of one API are merged when one of them is loaded, by the listener of the runtime. The merge
// resolves the references again while the files are loaded because the common file is saved. Both complete
// values of the common file, so the merge is a load as well. The race can't be recovered from, so the
// test runs in a process of its own.
func TestConfigWatcher_MergeOfFilesOfOneApiWhileTheCommonFileIsSaved(t *testing.T) {
	if !runInChildProcess(t) {
		return
	}
	const schemas, services = 60, 6
	files := cycleFiles{"common.yaml": manySchemas(schemas)}
	names := []string{"common.yaml"}
	for i := 0; i < services; i++ {
		name := fmt.Sprintf("service%v.yaml", i)
		names = append(names, name)
		files[name] = serviceFile(fmt.Sprintf("s%v-", i), schemas)
	}
	cw := newCycleWatcher(t, files)
	app := runtime.New(&static.Config{}, cw.w)
	cw.w.AddListener(func(e dynamic.ConfigEvent) {
		if _, ok := runtime.IsHttpConfig(e.Config); ok {
			app.Http.Add(e.Config)
		}
	})
	for _, name := range names {
		cw.send(name)
	}

	const saves = 25
	for v := 1; v <= saves; v++ {
		cw.update("common.yaml", fmt.Sprintf("%v# save %v\n", manySchemas(schemas), v))
	}

	require.Eventually(t, func() bool {
		for _, name := range names[1:] {
			if cw.notifications(name) <= saves {
				return false
			}
		}
		return true
	}, 20*time.Second, 10*time.Millisecond, "the files are loaded after every save")
	time.Sleep(200 * time.Millisecond)
	require.NotNil(t, app.Http.Get("service"))
}

// circleThroughApi is a published file with the schemas X and Y that refer to each other. X refers to
// api.yaml after its reference to Y, so Y is complete before the reference to the file of the load.
const circleThroughApi = `
openapi: 3.0.1
components:
  schemas:
    X:
      type: object
      properties:
        y:
          $ref: '#/components/schemas/Y'
        z:
          $ref: 'api.yaml#/components/schemas/Y'
    Y:
      type: object
      properties:
        x:
          $ref: '#/components/schemas/X'
`

// Two schemas of a published file refer to each other, and one of them refers to a file of the load
// that fails. The other one contains it, so it has nothing for the others either. The files that use
// them get the error, whichever of the two the failed file used first.
func TestConfigWatcher_SchemasInACircleOfAPublishedFileThatReachAFileThatFails(t *testing.T) {
	for _, tc := range []struct{ name, failing, other, missing string }{
		{"the failed file uses X", "X", "Y", "x"},
		{"the failed file uses Y", "Y", "X", "y"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cw := newCycleWatcher(t, cycleFiles{
				"common.yaml": circleThroughApi,
				"api.yaml":    apiThatUses("common.yaml#/components/schemas/"+tc.failing, "v1", true),
				"api2.yaml":   oas("api2", "A", "common.yaml#/components/schemas/"+tc.other),
			})
			cw.send("common.yaml")
			cw.send("api.yaml")
			cw.send("api2.yaml")

			require.Eventually(t, func() bool { return cw.config("api2.yaml") != nil }, cycleTimeout, 10*time.Millisecond)
			require.Nil(t, reach(schemaOf(cw.config("api2.yaml"), "A"), "other", tc.missing),
				"api2 doesn't get a schema that contains the data of the file that failed")

			cw.update("api.yaml", apiThatUses("common.yaml#/components/schemas/"+tc.failing, "v1", false))

			require.Eventually(t, func() bool {
				return cw.config("api2.yaml") != nil && reach(schemaOf(cw.config("api2.yaml"), "A"), "other", tc.missing) != nil
			}, cycleTimeout, 10*time.Millisecond, "api2 works after the fix")
		})
	}
}

// A file that a load has read is complete when the load ends: the load still completes its values
// while other references of the same load lead to them. A Read of another goroutine waits for the load.
func TestConfigWatcher_ReadOfAFileThatARunningLoadHasReadWaitsForTheLoad(t *testing.T) {
	cw := newCycleWatcher(t, cycleFiles{
		"a.yaml": `
openapi: 3.0.1
info:
  title: a
paths:
  /b:
    get:
      responses:
        "200":
          description: ok
          content:
            application/json:
              schema:
                $ref: 'b.yaml#/components/schemas/B'
  /c:
    get:
      responses:
        "200":
          description: ok
          content:
            application/json:
              schema:
                $ref: 'c.yaml#/components/schemas/C'
`,
		"b.yaml": part("B", "#/components/schemas/B"),
		"c.yaml": part("C", "#/components/schemas/C"),
	})
	held, release := cw.holdLoad("c.yaml")
	defer release()
	cw.send("a.yaml")
	// the load has read b and waits for c
	cw.requireHeld(held)

	read := make(chan *dynamic.Config, 1)
	go func() {
		c, _ := cw.w.Read(&url.URL{Scheme: "foo", Path: "/b.yaml"}, nil)
		read <- c
	}()
	select {
	case <-read:
		require.Fail(t, "the read returns a file that the running load still changes")
	case <-time.After(200 * time.Millisecond):
	}

	release()
	select {
	case c := <-read:
		requireRecursive(t, schemaOf(c, "B"), "other")
	case <-time.After(cycleTimeout):
		require.Fail(t, "the read doesn't return after the load has ended")
	}
}

// idTypeOf is the type of the property id of the schema that follows the properties.
func idTypeOf(s *schema.Schema, names ...string) string {
	id := reach(reach(s, names...), "id")
	if id == nil {
		return ""
	}
	return id.Type.String()
}

// Files that refer to each other are changed while the watcher runs: the files that refer to the changed one
// have its new data. Each case changes the type of the property id from string to integer.
func TestConfigWatcher_ChangeOfFilesThatReferenceEachOther(t *testing.T) {
	// the type of the property id in files that are written for it
	withInteger := func(raw string) string {
		return strings.Replace(raw, `"id":{"type":"string"}`, `"id":{"type":"integer"}`, 1)
	}
	selfRef := func(idType string) string {
		return oas("a", "A", "a.yaml#/components/schemas/B") + fmt.Sprintf(`
    B:
      type: object
      properties:
        id:
          type: %v
`, idType)
	}

	testcases := []struct {
		name    string
		files   cycleFiles
		send    []string
		changed string
		content string
		spec    string
		schema  func(c *dynamic.Config) *schema.Schema
		path    []string
	}{
		{
			name: "two JSON files",
			files: cycleFiles{
				"a.json": oasJson("a", "A", "b.json#/components/schemas/B"),
				"b.json": oasJson("b", "B", "a.json#/components/schemas/A"),
			},
			send:    []string{"a.json", "b.json"},
			changed: "b.json",
			content: withInteger(oasJson("b", "B", "a.json#/components/schemas/A")),
			spec:    "a.json",
			schema:  func(c *dynamic.Config) *schema.Schema { return schemaOf(c, "A") },
			path:    []string{"other"},
		},
		{
			name: "schema files that an API uses and that refer to each other",
			files: cycleFiles{
				"api.yaml":   fmt.Sprintf(api, "", ""),
				"Pet.yaml":   petFile,
				"Owner.yaml": ownerFile,
			},
			send:    []string{"Owner.yaml", "Pet.yaml", "api.yaml"},
			changed: "Owner.yaml",
			content: strings.Replace(ownerFile, "id:\n    type: string", "id:\n    type: integer", 1),
			spec:    "api.yaml",
			schema: func(c *dynamic.Config) *schema.Schema {
				return c.Data().(*openapi.Config).Paths.Lookup("/pets").Value.Get.Responses.GetResponse(200).Content["application/json"].Schema
			},
			path: []string{"owner"},
		},
		{
			name:    "a file that refers to its own file name",
			files:   cycleFiles{"a.yaml": selfRef("string")},
			send:    []string{"a.yaml"},
			changed: "a.yaml",
			content: selfRef("integer"),
			spec:    "a.yaml",
			schema:  func(c *dynamic.Config) *schema.Schema { return schemaOf(c, "A") },
			path:    []string{"other"},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			cw := newCycleWatcher(t, tc.files)
			for _, name := range tc.send {
				cw.send(name)
			}
			require.Eventually(t, func() bool { return cw.config(tc.spec) != nil }, cycleTimeout, 10*time.Millisecond)
			require.Equal(t, "string", idTypeOf(tc.schema(cw.config(tc.spec)), tc.path...), "before the change")
			before := cw.notifications(tc.spec)

			cw.update(tc.changed, tc.content)

			require.Eventually(t, func() bool {
				return idTypeOf(tc.schema(cw.config(tc.spec)), tc.path...) == "integer"
			}, cycleTimeout, 10*time.Millisecond, "the file has the new data")
			// no file is loaded again and again
			time.Sleep(200 * time.Millisecond)
			require.LessOrEqual(t, cw.notifications(tc.spec), before+1)
		})
	}
}

// The merge of the files of an API parses inside a load. The files it reads refer to each other.
func TestConfigWatcher_LoadReadsFilesThatReferenceEachOther(t *testing.T) {
	cw := newCycleWatcher(t, cycleFiles{
		"a.yaml": oas("a", "S", "./b.yaml#/components/schemas/S"),
		"b.yaml": oas("b", "S", "./a.yaml#/components/schemas/S"),
	})
	u, err := url.Parse("foo:///a.yaml")
	require.NoError(t, err)
	failed := errors.New("the merge failed")

	var read *dynamic.Config
	err = cw.w.Load(func(r dynamic.Reader) error {
		var err error
		read, err = r.Read(u, &openapi.Config{})
		require.NoError(t, err)
		return failed
	})

	require.ErrorIs(t, err, failed)
	requireRecursive(t, schemaOf(read, "S"), "other")
	// the load is over: it doesn't block the next one, which takes the file it has read
	again, err := cw.w.Read(u, &openapi.Config{})
	require.NoError(t, err)
	require.Same(t, read.Data(), again.Data())
}

// A file that the parse of a load reads directly, like the merge of an API does, counts as parsed for the
// others when the load ends, not before.
func TestConfigWatcher_ReadOfAFileThatLoadHasReadWaitsForTheLoad(t *testing.T) {
	cw := newCycleWatcher(t, cycleFiles{
		"b.yaml": part("B", "#/components/schemas/B"),
		"c.yaml": part("C", "#/components/schemas/C"),
	})
	held, release := cw.holdLoad("c.yaml")
	defer release()
	loaded := make(chan error, 1)
	go func() {
		loaded <- cw.w.Load(func(r dynamic.Reader) error {
			if _, err := r.Read(&url.URL{Scheme: "foo", Path: "/b.yaml"}, &openapi.Config{}); err != nil {
				return err
			}
			_, err := r.Read(&url.URL{Scheme: "foo", Path: "/c.yaml"}, &openapi.Config{})
			return err
		})
	}()
	// the load has read b and waits for c
	cw.requireHeld(held)

	read := make(chan *dynamic.Config, 1)
	go func() {
		c, _ := cw.w.Read(&url.URL{Scheme: "foo", Path: "/b.yaml"}, nil)
		read <- c
	}()
	select {
	case <-read:
		require.Fail(t, "the read returns a file that the running load has read")
	case <-time.After(200 * time.Millisecond):
	}

	release()
	require.NoError(t, <-loaded)
	select {
	case c := <-read:
		require.NotNil(t, c.Data())
	case <-time.After(cycleTimeout):
		require.Fail(t, "the read doesn't return after the load has ended")
	}
}

// A file that has read a file that failed is parsed again if the same load reads it again. The second parse
// has nothing of the first one: the schemas of the first one refer to what the failed file had.
func TestConfigWatcher_FileThatHasReadAFileThatFailedIsParsedAgainInTheSameLoad(t *testing.T) {
	pathOf := func(name, ref string) string {
		return fmt.Sprintf(`
  /%v:
    get:
      responses:
        "200":
          description: ok
          content:
            application/json:
              schema:
                $ref: '%v'
`, name, ref)
	}
	header := func(title string) string { return "openapi: 3.0.1\ninfo:\n  title: " + title + "\npaths:" }
	cw := newCycleWatcher(t, cycleFiles{
		// g reads d, which refers back to g, and fails after that
		"g.yaml": header("g") + pathOf("g", "d.yaml#/components/schemas/S") + `
  /broken:
    parameters:
      - $ref: 'missing.yaml#/components/parameters/P'
components:
  schemas:
    T: {type: object, properties: {id: {type: string}}}
`,
		"d.yaml": header("d") + pathOf("d", "#/components/schemas/S") + `
components:
  schemas:
    S:
      type: object
      properties:
        other:
          $ref: 'g.yaml#/components/schemas/T'
`,
		// a swallows the error of g and reads d afterwards
		"a.yaml": header("a") + pathOf("one", "g.yaml#/components/schemas/T") + pathOf("two", "d.yaml#/components/schemas/S"),
	})
	cw.send("a.yaml")
	require.Eventually(t, func() bool { return cw.config("a.yaml") != nil }, cycleTimeout, 10*time.Millisecond)

	d, err := cw.w.Read(&url.URL{Scheme: "foo", Path: "/d.yaml"}, nil)

	require.NoError(t, err)
	require.Nil(t, reach(schemaOf(d, "S"), "other", "id"), "d has nothing of g, which fails")
	require.Nil(t, reach(pathSchema(d, "/d"), "other", "id"))
}

// circleApi is an OpenAPI file whose path returns the schema ref, followed by more content.
func circleApi(title, path, ref, more string) string {
	return fmt.Sprintf(`
openapi: 3.0.1
info:
  title: %v
paths:
  %v: {get: {responses: {"200": {description: ok, content: {application/json: {schema: {$ref: '%v'}}}}}}}
%v`, title, path, ref, more)
}

// schemaFile returns the name of the file of schema i of a ring.
func schemaFile(i int) string { return fmt.Sprintf("s%d.yaml", i) }

// ringOfFiles is a file for each of size schemas of a ring, the last one refers to lastRef.
func ringOfFiles(link dynamictest.RingLink, size int, lastRef string) cycleFiles {
	files := cycleFiles{}
	for i := 0; i < size; i++ {
		ref := schemaFile(i + 1)
		if i == size-1 {
			ref = lastRef
		}
		files[schemaFile(i)] = link.Schema(ref)
	}
	return files
}

// A circle of schemas is as complete at every depth as at the first one, whether it is in one file or in
// several, and whatever it passes through.
func TestConfigWatcher_CircleOfSchemas(t *testing.T) {
	schemaFiles := func(size int) []string {
		var names []string
		for i := 0; i < size; i++ {
			names = append(names, schemaFile(i))
		}
		return names
	}

	layouts := []struct {
		name  string
		files func(link dynamictest.RingLink, size int) cycleFiles
		// configured are the files Mokapi finds, the others are read when a file refers to them
		configured func(size int) []string
	}{
		{
			name: "one file",
			files: func(link dynamictest.RingLink, size int) cycleFiles {
				components := "components:\n  schemas:\n"
				for i := 0; i < size; i++ {
					components += fmt.Sprintf("    S%d: %v\n", i, link.Schema(fmt.Sprintf("#/components/schemas/S%d", (i+1)%size)))
				}
				return cycleFiles{"api.yaml": circleApi("api", "/ring", "#/components/schemas/S0", components)}
			},
			configured: func(int) []string { return []string{"api.yaml"} },
		},
		{
			name: "a file for each schema, only the API is configured",
			files: func(link dynamictest.RingLink, size int) cycleFiles {
				files := ringOfFiles(link, size, schemaFile(0))
				files["api.yaml"] = circleApi("api", "/ring", schemaFile(0), "")
				return files
			},
			configured: func(int) []string { return []string{"api.yaml"} },
		},
		{
			name: "a file for each schema, all of them are configured",
			files: func(link dynamictest.RingLink, size int) cycleFiles {
				files := ringOfFiles(link, size, schemaFile(0))
				files["api.yaml"] = circleApi("api", "/ring", schemaFile(0), "")
				return files
			},
			configured: func(size int) []string { return append(schemaFiles(size), "api.yaml") },
		},
		{
			name: "the API names the first schema and the last one refers to the name",
			files: func(link dynamictest.RingLink, size int) cycleFiles {
				files := ringOfFiles(link, size, "api.yaml#/components/schemas/Alias")
				files["api.yaml"] = circleApi("api", "/ring", "#/components/schemas/Alias", "components:\n  schemas:\n    Alias:\n      $ref: 's0.yaml'\n")
				return files
			},
			configured: func(int) []string { return []string{"api.yaml"} },
		},
		{
			name: "the API names the first schema and the last one refers to the name, all files are configured",
			files: func(link dynamictest.RingLink, size int) cycleFiles {
				files := ringOfFiles(link, size, "api.yaml#/components/schemas/Alias")
				files["api.yaml"] = circleApi("api", "/ring", "#/components/schemas/Alias", "components:\n  schemas:\n    Alias:\n      $ref: 's0.yaml'\n")
				return files
			},
			configured: func(size int) []string { return append(schemaFiles(size), "api.yaml") },
		},
	}

	for _, layout := range layouts {
		for _, link := range dynamictest.RingLinks {
			for size := 1; size <= 4; size++ {
				t.Run(fmt.Sprintf("%v, %v, %v schemas", layout.name, link, size), func(t *testing.T) {
					cw := newCycleWatcher(t, layout.files(link, size))
					for _, name := range layout.configured(size) {
						cw.send(name)
					}

					require.Eventually(t, func() bool { return cw.config("api.yaml") != nil }, cycleTimeout, 10*time.Millisecond)
					schematest.RequireRing(t, pathSchema(cw.config("api.yaml"), "/ring"), link)
				})
			}
		}
	}
}

// ringOfSchemaParts is a part of a specification for each schema of a ring. The schema S of a part leads to the
// one of the next part.
func ringOfSchemaParts(link dynamictest.RingLink, size int) cycleFiles {
	files := cycleFiles{}
	for i := 0; i < size; i++ {
		files[fmt.Sprintf("part%d.yaml", i)] = fmt.Sprintf("openapi: 3.0.1\ncomponents:\n  schemas:\n    S: %v\n",
			link.Schema(fmt.Sprintf("part%d.yaml#/components/schemas/S", (i+1)%size)))
	}
	return files
}

// Several APIs use the schemas of the same files that refer to each other. The first one completes them,
// the others use them when they are published, or complete them on their own. All of them have every depth.
func TestConfigWatcher_SeveralApisUseACircleOfSchemasOfOtherFiles(t *testing.T) {
	for _, link := range dynamictest.RingLinks {
		for size := 1; size <= 4; size++ {
			t.Run(fmt.Sprintf("%v, %v files", link, size), func(t *testing.T) {
				files := ringOfSchemaParts(link, size)
				entries := map[string]string{
					"api1.yaml": "part0.yaml#/components/schemas/S",
					"api2.yaml": "part0.yaml#/components/schemas/S",
					"api3.yaml": fmt.Sprintf("part%d.yaml#/components/schemas/S", size-1),
				}
				for name, ref := range entries {
					files[name] = circleApi(strings.TrimSuffix(name, ".yaml"), "/ring", ref, "")
				}
				cw := newCycleWatcher(t, files)
				for i := 0; i < size; i++ {
					cw.send(fmt.Sprintf("part%d.yaml", i))
				}
				for _, name := range []string{"api1.yaml", "api2.yaml", "api3.yaml"} {
					cw.send(name)
				}

				for name := range entries {
					require.Eventually(t, func() bool { return cw.config(name) != nil }, cycleTimeout, 10*time.Millisecond, name)
					schematest.RequireRing(t, pathSchema(cw.config(name), "/ring"), link)
				}
			})
		}
	}
}

// The files of one API are merged, and each of them uses the same circle of schemas of other files. The merge
// of the API has every depth for both of them.
func TestConfigWatcher_MergeOfFilesOfOneApiThatUseACircleOfSchemas(t *testing.T) {
	for _, link := range dynamictest.RingLinks {
		t.Run(string(link), func(t *testing.T) {
			files := ringOfSchemaParts(link, 2)
			files["service-a.yaml"] = circleApi("service", "/a", "part0.yaml#/components/schemas/S", "")
			files["service-b.yaml"] = circleApi("service", "/b", "part1.yaml#/components/schemas/S", "")
			cw := newCycleWatcher(t, files)
			app := runtime.New(&static.Config{}, cw.w)
			cw.w.AddListener(func(e dynamic.ConfigEvent) {
				if _, ok := runtime.IsHttpConfig(e.Config); ok {
					app.Http.Add(e.Config)
				}
			})
			for _, name := range []string{"part0.yaml", "part1.yaml", "service-a.yaml", "service-b.yaml"} {
				cw.send(name)
			}

			require.Eventually(t, func() bool {
				info := app.Http.Get("service")
				return info != nil && info.Config() != nil && info.Config().Paths.Lookup("/b") != nil
			}, cycleTimeout, 10*time.Millisecond, "the files of the API are merged")
			merged := app.Http.Get("service").Config()
			for _, path := range []string{"/a", "/b"} {
				schematest.RequireRing(t, merged.Paths.Lookup(path).Value.Get.Responses.GetResponse(200).Content["application/json"].Schema, link)
			}
		})
	}
}

// The first file of a load fails after a circle of schemas through its own name was parsed: the files of
// the circle that were published have nothing the others can use. After the fix of the file, all of them
// are complete at every depth.
func TestConfigWatcher_CircleThroughTheNameOfAFileThatFailsAndIsFixed(t *testing.T) {
	const alias = "components:\n  schemas:\n    Alias:\n      $ref: 's0.yaml'\n"
	const brokenPath = "  /broken:\n    parameters:\n      - $ref: 'missing.yaml#/components/parameters/P'\n"
	files := ringOfFiles(dynamictest.LinkProperty, 2, "api.yaml#/components/schemas/Alias")
	files["api.yaml"] = circleApi("api", "/ring", "#/components/schemas/Alias", brokenPath+alias)
	files["api2.yaml"] = circleApi("api2", "/ring", "s0.yaml", "")
	cw := newCycleWatcher(t, files)

	cw.send("api.yaml")
	cw.send("api2.yaml")
	require.Nil(t, cw.config("api.yaml"), "the file with the error isn't loaded")

	cw.update("api.yaml", circleApi("api", "/ring", "#/components/schemas/Alias", alias))

	for _, name := range []string{"api.yaml", "api2.yaml"} {
		require.Eventually(t, func() bool { return cw.config(name) != nil }, cycleTimeout, 10*time.Millisecond, name)
		schematest.RequireRing(t, pathSchema(cw.config(name), "/ring"), dynamictest.LinkProperty)
	}
}
