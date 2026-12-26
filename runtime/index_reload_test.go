package runtime_test

import (
	"context"
	"fmt"
	"io"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/config/static"
	"mokapi/engine/enginetest"
	"mokapi/providers/asyncapi3/asyncapi3test"
	"mokapi/providers/directory"
	"mokapi/providers/mail"
	"mokapi/providers/openapi"
	"mokapi/providers/openapi/openapitest"
	"mokapi/runtime"
	"mokapi/runtime/search"
	"mokapi/safe"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

// These tests check what the search finds after a config file was reloaded or deleted. A reload
// builds a new dynamic.Config for the same URL, as the file provider does.

func newReloadApp(t *testing.T) *runtime.App {
	logrus.SetOutput(io.Discard)

	app := runtime.New(&static.Config{Api: static.Api{
		Search: static.Search{Enabled: true, InMemory: true},
	}}, &dynamictest.Reader{})
	pool := safe.NewPool(context.Background())
	app.Start(pool)
	t.Cleanup(pool.Stop)
	return app
}

func reloadedFile(data any, url string) *dynamic.Config {
	return dynamictest.NewConfig(data, dynamictest.WithInfo(dynamictest.NewConfigInfo(dynamictest.WithUrl(url))))
}

func searchTitles(t *testing.T, app *runtime.App, text string) []string {
	t.Helper()
	r, err := app.Search(search.Request{QueryText: text, Limit: 50})
	require.NoError(t, err)
	var titles []string
	for _, item := range r.Results {
		titles = append(titles, item.Title)
	}
	return titles
}

// awaitFound waits until the search finds (or no longer finds) something for text. Indexing is
// asynchronous, so a check that is not true yet is retried. At the deadline the test fails with
// the results that are still there.
func awaitFound(t *testing.T, app *runtime.App, text string, want bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		titles := searchTitles(t, app, text)
		if (len(titles) > 0) == want {
			return
		}
		if time.Now().After(deadline) {
			if want {
				require.FailNowf(t, "not found", "search for %q finds nothing", text)
			}
			require.FailNowf(t, "stale entry", "search for %q still finds %v", text, titles)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// reloadProtocol adds the file at url with one entry (path, topic, channel, mailbox or LDAP entry)
// per name. Calling it again with the same url is a reload of that file.
type reloadProtocol struct {
	name string
	load func(t *testing.T, app *runtime.App, url string, entries ...string)
}

func reloadProtocols() []reloadProtocol {
	asyncApiChannels := func(names []string) []asyncapi3test.ConfigOptions {
		opts := []asyncapi3test.ConfigOptions{asyncapi3test.WithInfo("svc", "", "")}
		for _, name := range names {
			opts = append(opts, asyncapi3test.WithChannel(name))
		}
		return opts
	}

	return []reloadProtocol{
		{
			name: "HTTP",
			load: func(t *testing.T, app *runtime.App, url string, entries ...string) {
				opts := []openapitest.ConfigOptions{openapitest.WithInfo("svc", "", "")}
				for _, name := range entries {
					opts = append(opts, openapitest.WithPath("/"+name, openapitest.WithOperation("get")))
				}
				app.Http.Add(reloadedFile(openapitest.NewConfig("3.0", opts...), url))
			},
		},
		{
			name: "Kafka",
			load: func(t *testing.T, app *runtime.App, url string, entries ...string) {
				_, err := app.Kafka.Add(reloadedFile(asyncapi3test.NewConfig(asyncApiChannels(entries)...), url), enginetest.NewEngine())
				require.NoError(t, err)
			},
		},
		{
			name: "MQTT",
			load: func(t *testing.T, app *runtime.App, url string, entries ...string) {
				_, err := app.Mqtt.Add(reloadedFile(asyncapi3test.NewConfig(asyncApiChannels(entries)...), url), enginetest.NewEngine())
				require.NoError(t, err)
			},
		},
		{
			name: "WebSocket",
			load: func(t *testing.T, app *runtime.App, url string, entries ...string) {
				_, err := app.Websocket.Add(reloadedFile(asyncapi3test.NewConfig(asyncApiChannels(entries)...), url), enginetest.NewEngine())
				require.NoError(t, err)
			},
		},
		{
			name: "Mail",
			load: func(t *testing.T, app *runtime.App, url string, entries ...string) {
				cfg := &mail.Config{Info: mail.Info{Name: "svc"}, Mailboxes: map[string]*mail.MailboxConfig{}}
				for _, name := range entries {
					cfg.Mailboxes[name] = &mail.MailboxConfig{Username: name}
				}
				app.Mail.Add(reloadedFile(cfg, url))
			},
		},
		{
			name: "LDAP",
			load: func(t *testing.T, app *runtime.App, url string, entries ...string) {
				app.Ldap.Add(reloadedFile(ldapDirectory(entries...), url), enginetest.NewEngine())
			},
		},
	}
}

func ldapDn(name string) string {
	return fmt.Sprintf("cn=%s,dc=foo,dc=com", name)
}

func ldapDirectory(names ...string) *directory.Config {
	entries := directory.NewEntryStore()
	for _, name := range names {
		entries.Set(ldapDn(name), directory.Entry{
			Dn:         ldapDn(name),
			Attributes: map[string][]string{"objectclass": {"user"}},
		})
	}
	return &directory.Config{Info: directory.Info{Name: "svc"}, Entries: entries}
}

// TestIndex_Reload_DeletedEntryIsGone: an entry that the reloaded file no longer defines must not be
// found anymore, the remaining one still is. The reloaded file defines the extra entry "reloaded",
// so the test knows when the reload reached the index and does not pass only because the first
// version was not indexed yet.
func TestIndex_Reload_DeletedEntryIsGone(t *testing.T) {
	for _, p := range reloadProtocols() {
		t.Run(p.name+" single file", func(t *testing.T) {
			app := newReloadApp(t)

			p.load(t, app, "file:///reload/svc.yml", "alpha", "bravo")
			awaitFound(t, app, "alpha", true)
			awaitFound(t, app, "bravo", true)

			p.load(t, app, "file:///reload/svc.yml", "alpha", "reloaded")
			awaitFound(t, app, "reloaded", true)

			awaitFound(t, app, "alpha", true)
			awaitFound(t, app, "bravo", false)
		})

		t.Run(p.name+" one of two merged files", func(t *testing.T) {
			app := newReloadApp(t)

			p.load(t, app, "file:///reload/a.yml", "alpha")
			p.load(t, app, "file:///reload/b.yml", "bravo")
			awaitFound(t, app, "alpha", true)
			awaitFound(t, app, "bravo", true)

			p.load(t, app, "file:///reload/b.yml", "reloaded")
			awaitFound(t, app, "reloaded", true)

			awaitFound(t, app, "alpha", true)
			awaitFound(t, app, "bravo", false)
		})
	}
}

// operation is an HTTP operation of the path /items; statuses are its documented responses.
type operation struct {
	method   string
	statuses []int
}

func itemsApi(ops ...operation) *openapi.Config {
	var pathOpts []openapitest.PathOptions
	for _, op := range ops {
		var opOpts []openapitest.OperationOptions
		for _, status := range op.statuses {
			opOpts = append(opOpts, openapitest.WithResponse(status))
		}
		pathOpts = append(pathOpts, openapitest.WithOperation(op.method, opOpts...))
	}
	return openapitest.NewConfig("3.0",
		openapitest.WithInfo("svc", "", ""),
		openapitest.WithPath("/items", pathOpts...),
	)
}

// itemsApiReloaded is itemsApi plus the path /reloaded, which tells the test that the reload
// reached the index.
func itemsApiReloaded(ops ...operation) *openapi.Config {
	cfg := itemsApi(ops...)
	openapitest.WithPath("/reloaded", openapitest.WithOperation("get"))(cfg)
	return cfg
}

// indexedOperations lists the operation documents of /items as "METHOD".
func indexedOperations(t *testing.T, app *runtime.App) []string {
	t.Helper()
	r, err := app.Search(search.Request{QueryText: "items", Limit: 50})
	require.NoError(t, err)
	var ops []string
	for _, item := range r.Results {
		if item.Params["method"] != "" {
			ops = append(ops, item.Params["method"])
		}
	}
	sort.Strings(ops)
	return ops
}

func awaitIndexedOperations(t *testing.T, app *runtime.App, want ...string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		got := indexedOperations(t, app)
		if strings.Join(got, ",") == strings.Join(want, ",") {
			return
		}
		if time.Now().After(deadline) {
			require.Equal(t, want, got, "operations in the search index")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestIndex_Reload_Http_DeletedOperation(t *testing.T) {
	testcases := []struct {
		name   string
		before []operation
		after  []operation
		want   []string
	}{
		{
			name:   "method without responses",
			before: []operation{{method: "get"}, {method: "post"}},
			after:  []operation{{method: "get"}},
			want:   []string{"GET"},
		},
		{
			name:   "method with responses",
			before: []operation{{method: "get", statuses: []int{200}}, {method: "post", statuses: []int{201}}},
			after:  []operation{{method: "get", statuses: []int{200}}},
			want:   []string{"GET"},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			app := newReloadApp(t)
			url := "file:///reload/items.yml"

			app.Http.Add(reloadedFile(itemsApi(tc.before...), url))
			var all []string
			for _, op := range tc.before {
				all = append(all, strings.ToUpper(op.method))
			}
			sort.Strings(all)
			awaitIndexedOperations(t, app, all...)

			app.Http.Add(reloadedFile(itemsApiReloaded(tc.after...), url))
			awaitFound(t, app, "reloaded", true)

			awaitIndexedOperations(t, app, tc.want...)
		})
	}
}

// TestIndex_Reload_Http_DeletedResponse: an operation is found by the status codes it documents
// now, not by those it documented before the reload.
func TestIndex_Reload_Http_DeletedResponse(t *testing.T) {
	app := newReloadApp(t)
	url := "file:///reload/items.yml"
	app.Http.Add(reloadedFile(itemsApi(operation{method: "get", statuses: []int{200, 404}}), url))
	awaitFound(t, app, "statusCode:404", true)

	app.Http.Add(reloadedFile(itemsApiReloaded(operation{method: "get", statuses: []int{200}}), url))
	awaitFound(t, app, "reloaded", true)

	awaitFound(t, app, "statusCode:404", false)
	awaitFound(t, app, "statusCode:200", true)
}

// TestIndex_Reload_Http_RemovedServiceWithResponses: the document of an operation that documents
// responses must go with the service.
func TestIndex_Reload_Http_RemovedServiceWithResponses(t *testing.T) {
	app := newReloadApp(t)
	cfg := reloadedFile(itemsApi(operation{method: "get", statuses: []int{200, 404}}), "file:///reload/items.yml")
	app.Http.Add(cfg)
	awaitIndexedOperations(t, app, "GET")
	awaitFound(t, app, "statusCode:404", true)

	app.Http.Remove(cfg)

	awaitFound(t, app, "items", false)
}

// TestIndex_Reload_Http_UnresolvedPath: a path whose $ref could not be resolved has no value.
// Indexing and cleaning up the index must not panic.
func TestIndex_Reload_Http_UnresolvedPath(t *testing.T) {
	app := newReloadApp(t)
	newCfg := func() *dynamic.Config {
		cfg := openapitest.NewConfig("3.0",
			openapitest.WithInfo("svc", "", ""),
			openapitest.WithPath("/items", openapitest.WithOperation("get")),
			openapitest.WithPathRef("/broken", &openapi.PathRef{}),
		)
		return reloadedFile(cfg, "file:///reload/broken.yml")
	}

	var added *dynamic.Config
	require.NotPanics(t, func() {
		added = newCfg()
		app.Http.Add(added)
	}, "Add")
	awaitFound(t, app, "items", true)

	require.NotPanics(t, func() { app.Http.Add(newCfg()) }, "reload")
	require.NotPanics(t, func() { app.Http.Remove(added) }, "Remove")
}

// TestIndex_Reload_Ldap_EntryDeletedByClient: an LDAP client can delete an entry of the published
// config. The entry is missing in the old config, but its document must still go on reload and
// when the service is removed.
func TestIndex_Reload_Ldap_EntryDeletedByClient(t *testing.T) {
	deleteBravo := func(t *testing.T, app *runtime.App) {
		info := app.Ldap.Get("svc")
		require.NotNil(t, info)
		require.NoError(t, info.Config().Entries.Apply(&directory.DeleteRecord{Dn: ldapDn("bravo")}, nil))
		require.Equal(t, 1, info.Config().Entries.Len(), "control: the client deleted the entry")
	}

	t.Run("reload", func(t *testing.T) {
		app := newReloadApp(t)
		url := "file:///reload/svc.ldif"
		app.Ldap.Add(reloadedFile(ldapDirectory("alpha", "bravo"), url), enginetest.NewEngine())
		awaitFound(t, app, "alpha", true)
		awaitFound(t, app, "bravo", true)

		deleteBravo(t, app)
		app.Ldap.Add(reloadedFile(ldapDirectory("alpha", "reloaded"), url), enginetest.NewEngine())
		awaitFound(t, app, "reloaded", true)

		awaitFound(t, app, "alpha", true)
		awaitFound(t, app, "bravo", false)
	})

	t.Run("service removed", func(t *testing.T) {
		app := newReloadApp(t)
		cfg := reloadedFile(ldapDirectory("alpha", "bravo"), "file:///reload/svc.ldif")
		app.Ldap.Add(cfg, enginetest.NewEngine())
		awaitFound(t, app, "alpha", true)
		awaitFound(t, app, "bravo", true)

		deleteBravo(t, app)
		app.Ldap.Remove(cfg)

		awaitFound(t, app, "alpha", false)
		awaitFound(t, app, "bravo", false)
	})
}

// TestIndex_Reload_DeletedConfigFile: a deleted file is no longer a search result of type Config.
func TestIndex_Reload_DeletedConfigFile(t *testing.T) {
	app := newReloadApp(t)
	cfg := dynamictest.NewConfig(&openapi.Config{},
		dynamictest.WithInfo(dynamictest.NewConfigInfo(dynamictest.WithUrl("file:///reload/obsolete.yml"))),
		dynamictest.WithRaw([]byte(`{"title":"obsolete"}`)))

	app.UpdateConfig(dynamic.ConfigEvent{Config: cfg, Event: dynamic.Create})
	awaitFound(t, app, "obsolete", true)

	app.UpdateConfig(dynamic.ConfigEvent{Config: cfg, Event: dynamic.Delete})
	// the index applies its operations in order, so the marker is found after the delete is done
	app.UpdateConfig(dynamic.ConfigEvent{
		Config: dynamictest.NewConfig(&openapi.Config{},
			dynamictest.WithInfo(dynamictest.NewConfigInfo(dynamictest.WithUrl("file:///reload/marker.yml"))),
			dynamictest.WithRaw([]byte(`{"title":"marker"}`))),
		Event: dynamic.Create,
	})
	awaitFound(t, app, "marker", true)

	awaitFound(t, app, "obsolete", false)
}
