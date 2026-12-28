package runtime_test

import (
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/asyncApi"
	"mokapi/config/dynamic/dynamictest"
	dynamicMail "mokapi/config/dynamic/mail"
	"mokapi/config/static"
	"mokapi/engine/common"
	"mokapi/providers/asyncapi3"
	"mokapi/providers/directory"
	"mokapi/providers/mail"
	"mokapi/providers/openapi"
	"mokapi/providers/swagger"
	"mokapi/runtime"
	"mokapi/runtime/events"
	"mokapi/runtime/events/eventstest"
	"mokapi/version"
	"slices"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNew(t *testing.T) {
	version.BuildVersion = "1.0"
	defer func() {
		version.BuildVersion = ""
	}()
	app := runtime.New(&static.Config{}, &dynamictest.Reader{})
	require.NotNil(t, app.Monitor)
	require.Equal(t, "1.0", app.Version)
	require.Equal(t, 0, app.Http.Len())
	require.Equal(t, 0, app.Kafka.Len())
	require.Equal(t, 0, app.Ldap.Len())
	require.Equal(t, 0, app.Mail.Len())
}

type jobListingEngine struct {
	common.EventEmitter
	jobs []common.JobInfo
}

func (e *jobListingEngine) Jobs() []common.JobInfo { return e.jobs }

func TestApp_Jobs(t *testing.T) {
	t.Run("engine does not list jobs", func(t *testing.T) {
		app := &runtime.App{Engine: common.EventEmitter(nil)}
		require.Nil(t, app.Jobs())

		app = &runtime.App{Engine: struct{ common.EventEmitter }{}}
		require.Nil(t, app.Jobs())
	})

	t.Run("engine lists jobs", func(t *testing.T) {
		jobs := []common.JobInfo{{Id: "a-0", Name: "a.js"}}
		app := &runtime.App{Engine: &jobListingEngine{jobs: jobs}}

		require.Equal(t, jobs, app.Jobs())
	})
}

func TestNew_StoreOfScriptRequests(t *testing.T) {
	app := runtime.New(&static.Config{}, &dynamictest.Reader{})

	_, err := app.Events.PushFrom(events.Begin("cause"), &eventstest.Event{Name: "GET"}, openapi.NewClientTraits("script.js"))

	require.NoError(t, err)
	client := app.Events.GetEvents(events.NewTraits().WithNamespace("http").WithType(openapi.TypeClient))
	require.Len(t, client, 1)
	require.Equal(t, "cause", client[0].CausedBy)
	require.Empty(t, app.Events.GetEvents(openapi.NewRequestTraits()), "the HTTP logs of the dashboard don't show them")
	var own int
	for _, st := range app.Events.GetStores(openapi.NewClientTraits("script.js")) {
		if len(st.Traits) == 2 && st.Traits.GetNamespace() == "http" && st.Traits.Get("type") == openapi.TypeClient {
			own++
		}
	}
	require.Equal(t, 1, own, "the requests have a store of their own")
}

// init registers the config types, without them no file counts as specification.
func init() {
	anyVersion := func(version.Version) bool { return true }
	dynamic.Register("openapi", anyVersion, &openapi.Config{})
	dynamic.Register("swagger", anyVersion, &swagger.Config{})
	dynamic.Register("asyncapi", func(v version.Version) bool { return v.Major == 2 }, &asyncApi.Config{})
	dynamic.Register("asyncapi", func(v version.Version) bool { return v.Major == 3 }, &asyncapi3.Config{})
	dynamic.Register("ldap", anyVersion, &directory.Config{})
	dynamic.Register("smtp", anyVersion, &dynamicMail.Config{})
	dynamic.Register("mail", anyVersion, &mail.Config{})
}

// newFile returns a file that was loaded as the config watcher does it.
func newFile(url string, data any, raw string) *dynamic.Config {
	c := dynamictest.NewConfig(data,
		dynamictest.WithInfo(dynamictest.NewConfigInfo(dynamictest.WithUrl(url))),
		dynamictest.WithRaw([]byte(raw)))
	c.PublishContent()
	return c
}

func newTextFile(url, text string) *dynamic.Config {
	return newFile(url, text, text)
}

// newBrokenFile returns a file that never could be parsed.
func newBrokenFile(url, raw string) *dynamic.Config {
	c := newFile(url, nil, raw)
	c.BeginLoad().Failed("TEST ERROR", 1)
	return c
}

func publish(app *runtime.App, files ...*dynamic.Config) {
	for _, f := range files {
		app.UpdateConfig(dynamic.ConfigEvent{Event: dynamic.Update, Config: f})
	}
}

// deleteFile does what the config watcher does when a file is deleted.
func deleteFile(app *runtime.App, f *dynamic.Config) {
	f.MarkDeleted()
	app.UpdateConfig(dynamic.ConfigEvent{Event: dynamic.Delete, Config: f})
}

// reloadWithoutReferences is a successful load that uses no other file anymore.
func reloadWithoutReferences(f *dynamic.Config) {
	f.BeginLoad().Succeeded()
}

func listed(app *runtime.App) []string {
	var urls []string
	for _, c := range app.Configs() {
		urls = append(urls, c.Info.Path())
	}
	slices.Sort(urls)
	return urls
}

func TestApp_Configs_WhichFilesAreListed(t *testing.T) {
	scriptRun := func(c *dynamic.Config) *dynamic.Config {
		c.BeginLoad().ScriptFailed("TEST ERROR", 1)
		return c
	}
	used := func(c *dynamic.Config) *dynamic.Config {
		c.MarkUsed()
		return c
	}

	testcases := []struct {
		name   string
		file   *dynamic.Config
		listed bool
	}{
		{name: "openapi", file: newFile("file://a.yml", &openapi.Config{}, ""), listed: true},
		{name: "swagger", file: newFile("file://a.yml", &swagger.Config{}, ""), listed: true},
		{name: "asyncapi 2", file: newFile("file://a.yml", &asyncApi.Config{}, ""), listed: true},
		{name: "asyncapi 3", file: newFile("file://a.yml", &asyncapi3.Config{}, ""), listed: true},
		{name: "ldap", file: newFile("file://a.yml", &directory.Config{}, ""), listed: true},
		{name: "smtp", file: newFile("file://a.yml", &dynamicMail.Config{}, ""), listed: true},
		{name: "mail", file: newFile("file://a.yml", &mail.Config{}, ""), listed: true},
		{name: "data that is no specification", file: newFile("file://a.json", map[string]any{}, "{}")},
		{name: "broken yaml specification", file: newBrokenFile("file://a.yml", "openapi: 3.0\npaths: ["), listed: true},
		{name: "broken json specification", file: newBrokenFile("file://a.json", `{"asyncapi": "3.0.0",`), listed: true},
		{name: "broken specification without extension", file: newBrokenFile("file://a", "swagger: 2.0\n["), listed: true},
		{name: "broken file of another tool", file: newBrokenFile("file://tsconfig.json", "{ // comment\n")},
		{name: "ldif", file: newTextFile("file://a.ldif", "dn: dc=foo"), listed: true},
		{name: "broken ldif", file: newBrokenFile("file://a.ldif", "foo"), listed: true},
		{name: "ldif of a git repository", file: func() *dynamic.Config {
			c := newTextFile("file:///tmp/repo/a.ldif", "dn: dc=foo")
			dynamic.Wrap(dynamictest.NewConfigInfo(dynamictest.WithUrl("https://git.bar/repo.git?file=a.ldif&ref=main")), c)
			c.PublishContent()
			return c
		}(), listed: true},
		{name: "text file", file: newTextFile("file://README.md", "# openapi")},
		{name: "script that is not used", file: newTextFile("file://a.js", "export const x = 1")},
		{name: "used script", file: used(newTextFile("file://a.js", "")), listed: true},
		{name: "failed script of another tool with a specification key", file: scriptRun(newTextFile("file://a.js", "mail:\n"))},
		{name: "used failed script", file: used(scriptRun(newTextFile("file://a.js", ""))), listed: true},
		{name: "playground script without import of mokapi", file: func() *dynamic.Config {
			c := newTextFile("playground:/hello.js", "console.log('hello')")
			c.Info.Provider = dynamic.PlaygroundProvider
			c.BeginLoad().Succeeded()
			return c
		}(), listed: true},
		{name: "file whose load has not ended", file: dynamictest.NewConfig(&openapi.Config{}, dynamictest.WithInfo(dynamictest.NewConfigInfo()))},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			app := runtime.New(&static.Config{}, &dynamictest.Reader{})

			publish(app, tc.file)

			key := tc.file.Info.Key()
			if tc.listed {
				require.Equal(t, []*dynamic.Config{tc.file}, app.Configs())
				require.Same(t, tc.file, app.FindConfig(key))
			} else {
				require.Empty(t, app.Configs())
				require.Nil(t, app.FindConfig(key))
			}
		})
	}
}

func TestApp_Configs(t *testing.T) {
	newSpec := func(url string) *dynamic.Config { return newFile(url, &openapi.Config{}, "") }

	testcases := []struct {
		name string
		test func(t *testing.T, app *runtime.App)
	}{
		{
			name: "files referenced by a used file are listed, over several steps",
			test: func(t *testing.T, app *runtime.App) {
				spec, a, b := newSpec("file://spec.yml"), newTextFile("file://a.txt", ""), newTextFile("file://b.txt", "")
				dynamic.AddRef(a, b)
				dynamic.AddRef(spec, a)

				publish(app, spec)

				require.Equal(t, []string{"file://a.txt", "file://b.txt", "file://spec.yml"}, listed(app))
				require.Same(t, b, app.FindConfig(b.Info.Key()))
			},
		},
		{
			name: "files referenced by an unused file are not listed",
			test: func(t *testing.T, app *runtime.App) {
				a, b := newTextFile("file://a.txt", ""), newTextFile("file://b.txt", "")
				dynamic.AddRef(a, b)

				publish(app, a)

				require.Empty(t, app.Configs())
				require.Nil(t, app.FindConfig(b.Info.Key()))
			},
		},
		{
			name: "a reference that is added later is found when the list is read",
			test: func(t *testing.T, app *runtime.App) {
				spec, a := newSpec("file://spec.yml"), newTextFile("file://a.txt", "")
				publish(app, spec)

				dynamic.AddRef(spec, a)

				require.Equal(t, []string{"file://a.txt", "file://spec.yml"}, listed(app))
			},
		},
		{
			name: "a file that is no longer referenced stays",
			test: func(t *testing.T, app *runtime.App) {
				spec, a := newSpec("file://spec.yml"), newTextFile("file://a.txt", "")
				dynamic.AddRef(spec, a)
				publish(app, spec)

				reloadWithoutReferences(spec)
				publish(app, spec)

				require.Empty(t, spec.Refs.List(false))
				require.Equal(t, []string{"file://a.txt", "file://spec.yml"}, listed(app))
			},
		},
		{
			name: "script is listed once it ran",
			test: func(t *testing.T, app *runtime.App) {
				script, data := newTextFile("file://a.js", ""), newTextFile("file://data.json", "")
				publish(app, script)
				require.Empty(t, app.Configs())

				dynamic.AddRef(script, data)
				script.MarkUsed()
				app.ScriptRan(script)

				require.Equal(t, []string{"file://a.js", "file://data.json"}, listed(app))
			},
		},
		{
			name: "deleted file is gone",
			test: func(t *testing.T, app *runtime.App) {
				spec := newSpec("file://spec.yml")
				publish(app, spec)

				deleteFile(app, spec)

				require.Empty(t, app.Configs())
				require.Nil(t, app.FindConfig(spec.Info.Key()))
			},
		},
		{
			name: "deleted file doesn't come back through a reference, a late event or a late run",
			test: func(t *testing.T, app *runtime.App) {
				spec, a := newSpec("file://spec.yml"), newSpec("file://a.yml")
				dynamic.AddRef(spec, a)
				publish(app, spec, a)

				deleteFile(app, a)
				publish(app, spec, a)
				app.ScriptRan(a)

				require.Equal(t, []string{"file://spec.yml"}, listed(app))
				require.Nil(t, app.FindConfig(a.Info.Key()))
			},
		},
		{
			name: "file that is created again is listed, also with a late delete event",
			test: func(t *testing.T, app *runtime.App) {
				old, created := newSpec("file://a.yml"), newSpec("file://a.yml")
				publish(app, old)

				old.MarkDeleted()
				publish(app, created)
				app.UpdateConfig(dynamic.ConfigEvent{Event: dynamic.Delete, Config: old})

				require.Same(t, created, app.FindConfig(created.Info.Key()))
				require.Len(t, app.Configs(), 1)
			},
		},
		{
			name: "read while files are loaded",
			test: func(t *testing.T, app *runtime.App) {
				spec, a := newSpec("file://spec.yml"), newTextFile("file://a.txt", "")
				publish(app, spec)

				var wg sync.WaitGroup
				wg.Add(2)
				go func() {
					defer wg.Done()
					for range 100 {
						load := spec.BeginLoad()
						dynamic.AddRef(spec, a)
						load.Succeeded()
						publish(app, spec)
					}
				}()
				go func() {
					defer wg.Done()
					for range 100 {
						for _, c := range app.Configs() {
							_ = c.LoadState().Info.Time
						}
						app.FindConfig(a.Info.Key())
					}
				}()
				wg.Wait()

				require.Len(t, app.Configs(), 2)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			tc.test(t, runtime.New(&static.Config{}, &dynamictest.Reader{}))
		})
	}
}

func TestApp_LoadErrors(t *testing.T) {
	failed := func(c *dynamic.Config, end func(*dynamic.Load)) *dynamic.Config {
		c.BeginLoad().Succeeded()
		end(c.BeginLoad())
		return c
	}
	broken := func(l *dynamic.Load) { l.Failed("TEST ERROR", 1) }
	invalid := func(l *dynamic.Load) { l.Invalid("TEST ERROR", 1) }
	dataFile := func() *dynamic.Config { return newTextFile("file://data.json", "{}") }
	specFile := func() *dynamic.Config { return newFile("file://part.yml", &openapi.Config{}, "") }

	testcases := []struct {
		name        string
		file        *dynamic.Config
		spec        bool
		script      bool
		reported    bool
		activeSince bool
	}{
		{name: "part that a specification references", file: failed(specFile(), invalid), spec: true},
		{name: "part without reference", file: failed(specFile(), invalid), reported: true},
		{name: "part that a script opens", file: failed(specFile(), invalid), script: true, reported: true},
		{name: "broken file of a specification", file: failed(dataFile(), broken), spec: true, reported: true, activeSince: true},
		{name: "broken file of a specification and a script", file: failed(dataFile(), broken), spec: true, script: true, reported: true, activeSince: true},
		{name: "broken file of a script", file: failed(dataFile(), broken), script: true, reported: true},
		{name: "broken specification that a script opens", file: failed(specFile(), broken), script: true, reported: true, activeSince: true},
		{name: "failed script", file: failed(dataFile(), func(l *dynamic.Load) { l.ScriptFailed("TEST ERROR", 1) }), spec: true, reported: true},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			app := runtime.New(&static.Config{}, &dynamictest.Reader{})
			publish(app, tc.file)
			if tc.spec {
				spec := newFile("file://spec.yml", &openapi.Config{}, "")
				dynamic.AddRef(spec, tc.file)
				publish(app, spec)
			}
			if tc.script {
				script := newTextFile("file://a.js", "")
				script.MarkUsed()
				dynamic.AddRef(script, tc.file)
				publish(app, script)
			}

			err := app.LoadErrors()(tc.file, tc.file.LoadState())

			if !tc.reported {
				require.Nil(t, err)
				return
			}
			require.Equal(t, "TEST ERROR", err.Message)
			require.Equal(t, 1, err.Line)
			require.Equal(t, tc.activeSince, !err.ActiveSince.IsZero())
		})
	}
}
