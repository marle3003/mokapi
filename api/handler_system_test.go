package api

import (
	"encoding/json"
	"math"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/config/static"
	"mokapi/runtime"
	"mokapi/runtime/events"
	"mokapi/try"
	"net/http"
	"runtime/debug"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"
)

func TestHandler_System(t *testing.T) {
	testcases := []struct {
		name string
		fn   func(t *testing.T, h http.Handler, sm *events.StoreManager)
	}{
		{
			name: "default store with size 1",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/system/events?namespace=foo",
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.HasBody(`[{"traits":{},"size":1,"numEvents":0}]`),
				)
			},
		},
		{
			name: "with event store",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				sm.SetStore(1, events.NewTraits().WithNamespace("foo"))

				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/system/events?namespace=foo",
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.HasHeader("Content-Type", "application/json"),
					try.HasBody(`[{"traits":{},"size":1,"numEvents":0},{"traits":{"namespace":"foo"},"size":1,"numEvents":0}]`))
			},
		},
		{
			name: "with namespace and name",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				sm.SetStore(1, events.NewTraits().WithNamespace("foo"))
				sm.SetStore(1, events.NewTraits().WithNamespace("foo").WithName("Kafka Testserver"))
				sm.SetStore(1, events.NewTraits().WithNamespace("foo").WithName("Kafka Testserver").With("topic", "foo"))

				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/system/events?namespace=foo&name=Kafka%20Testserver",
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.HasHeader("Content-Type", "application/json"),
					try.HasBody(`[{"traits":{},"size":1,"numEvents":0},{"traits":{"namespace":"foo"},"size":1,"numEvents":0},{"traits":{"name":"Kafka Testserver","namespace":"foo"},"size":1,"numEvents":0}]`))
			},
		},
		{
			name: "with namespace, name and topic",
			fn: func(t *testing.T, h http.Handler, sm *events.StoreManager) {
				sm.SetStore(1, events.NewTraits().WithNamespace("foo"))
				sm.SetStore(1, events.NewTraits().WithNamespace("foo").WithName("Kafka Testserver"))
				sm.SetStore(1, events.NewTraits().WithNamespace("foo").WithName("Kafka Testserver").With("topic", "foo"))

				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/system/events?namespace=foo&name=Kafka%20Testserver&topic=foo",
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.HasHeader("Content-Type", "application/json"),
					try.HasBody(`[{"traits":{},"size":1,"numEvents":0},{"traits":{"namespace":"foo"},"size":1,"numEvents":0},{"traits":{"name":"Kafka Testserver","namespace":"foo"},"size":1,"numEvents":0},{"traits":{"name":"Kafka Testserver","namespace":"foo","topic":"foo"},"size":1,"numEvents":0}]`))
			},
		},
	}

	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			cfg := &static.Config{Event: static.Event{Store: map[string]static.Store{"default": {Size: 1}}}}
			app := runtime.New(cfg, &dynamictest.Reader{})

			h := New(app, static.Api{})
			tc.fn(t, h, app.Events)
		})
	}
}

func getSystemMemory(t *testing.T, h *handler) map[string]any {
	t.Helper()
	var body map[string]any
	try.Handler(t,
		http.MethodGet,
		"http://foo.api/api/system/memory",
		nil,
		"",
		h,
		try.HasStatusCode(200),
		try.HasHeader("Content-Type", "application/json"),
		func(t *testing.T, tr *try.TestResponse) {
			require.NoError(t, json.Unmarshal(tr.GetBody(), &body))
		},
	)
	return body
}

func newSystemHandler(cfg *static.Config, options ...Option) *handler {
	app := runtime.New(cfg, &dynamictest.Reader{})
	h := New(app, static.Api{}, options...).(*handler)
	h.rootFS = fstest.MapFS{}
	return h
}

func TestHandler_SystemMemory(t *testing.T) {
	t.Run("totals and event stores", func(t *testing.T) {
		old := debug.SetMemoryLimit(math.MaxInt64)
		defer debug.SetMemoryLimit(old)
		cfg := &static.Config{Event: static.Event{Store: map[string]static.Store{"default": {Size: 7, StreamSize: 70}}}}
		h := newSystemHandler(cfg)

		body := getSystemMemory(t, h)

		goMemory := body["go"].(map[string]any)
		require.Positive(t, goMemory["heap"])
		require.Positive(t, goMemory["system"])
		stores := body["eventStores"].(map[string]any)
		require.Equal(t, map[string]any{
			"size": float64(7), "streamSize": float64(70),
			"sizeFrom": map[string]any{"entry": "default", "key": "event.store.default.size"},
		}, stores["default"])
		require.NotEmpty(t, stores["groups"])
	})

	t.Run("values that are not available are left out", func(t *testing.T) {
		old := debug.SetMemoryLimit(math.MaxInt64)
		defer debug.SetMemoryLimit(old)
		h := newSystemHandler(&static.Config{})

		body := getSystemMemory(t, h)

		require.NotContains(t, body, "container")
		require.NotContains(t, body["go"], "memoryLimit")
		require.Equal(t, map[string]any{"state": "off", "inMemory": false}, body["searchIndex"])
	})

	t.Run("GOMEMLIMIT and container", func(t *testing.T) {
		old := debug.SetMemoryLimit(300 << 20)
		defer debug.SetMemoryLimit(old)
		h := newSystemHandler(&static.Config{})
		h.rootFS = fstest.MapFS{
			"sys/fs/cgroup/memory.current": {Data: []byte("164000000\n")},
			"sys/fs/cgroup/memory.max":     {Data: []byte("536870912\n")},
		}

		body := getSystemMemory(t, h)

		require.Equal(t, float64(300<<20), body["go"].(map[string]any)["memoryLimit"])
		require.Equal(t, map[string]any{"usage": float64(164000000), "limit": float64(536870912)}, body["container"])
	})

	t.Run("a store without events has 0 events and 0 bytes", func(t *testing.T) {
		h := newSystemHandler(&static.Config{Event: static.Event{Store: map[string]static.Store{"default": {Size: 7}}}})

		body := getSystemMemory(t, h)

		groups := body["eventStores"].(map[string]any)["groups"].([]any)
		require.NotEmpty(t, groups)
		store := groups[0].(map[string]any)["stores"].([]any)[0].(map[string]any)
		require.Equal(t, float64(0), store["events"])
		require.Equal(t, float64(0), store["bytes"])
		require.Equal(t, float64(7), store["max"])
	})

	t.Run("events of an API", func(t *testing.T) {
		h := newSystemHandler(&static.Config{Event: static.Event{Store: map[string]static.Store{"default": {Size: 7}}}})
		traits := events.NewTraits().WithNamespace("kafka").WithName("Shop").With("topic", "orders")
		h.app.Events.SetStore(7, traits)
		require.NoError(t, h.app.Events.Push(&memoryTestEvent{}, traits))

		body := getSystemMemory(t, h)

		var found map[string]any
		for _, g := range body["eventStores"].(map[string]any)["groups"].([]any) {
			group := g.(map[string]any)
			if group["type"] == "kafka" && group["name"] == "Shop" {
				found = group
			}
		}
		require.NotNil(t, found)
		require.Equal(t, []any{map[string]any{"kind": "topic", "name": "orders", "events": float64(1), "max": float64(7), "bytes": float64(5)}}, found["stores"])
	})

	t.Run("search index", func(t *testing.T) {
		cfg := &static.Config{}
		cfg.Api.Search = static.Search{Enabled: true, InMemory: true}
		h := newSystemHandler(cfg)

		body := getSystemMemory(t, h)

		require.Equal(t, map[string]any{"state": "building", "inMemory": true}, body["searchIndex"])
	})
}

type memoryTestEvent struct{}

func (*memoryTestEvent) Title() string { return "" }
func (*memoryTestEvent) Size() int     { return 5 }

func getSystemConfig(t *testing.T, h *handler) []byte {
	t.Helper()
	var body []byte
	try.Handler(t,
		http.MethodGet,
		"http://foo.api/api/system/config",
		nil,
		"",
		h,
		try.HasStatusCode(200),
		try.HasHeader("Content-Type", "application/json"),
		func(t *testing.T, tr *try.TestResponse) {
			body = []byte(tr.GetBody())
		},
	)
	return body
}

func TestHandler_SystemConfig(t *testing.T) {
	t.Run("the report as Mokapi was started with", func(t *testing.T) {
		h := newSystemHandler(&static.Config{}, WithStartupReport(StartupReport{
			ConfigFile: "/etc/mokapi/mokapi.yaml",
			Values: []StartupValue{
				{Key: "log.level", Value: "debug", Source: "cli", Name: "--log-level", Replaces: []ReplacedValue{
					{Source: "env", Name: "MOKAPI_LOG_LEVEL", Value: "warn"},
					{Source: "file", Value: "info"},
				}},
				{Key: "rootCaKey", Value: "••••••", Secret: true, Source: "file"},
				{Key: "api.path", Value: "/", Source: "default"},
			},
		}))

		require.JSONEq(t, `{
			"configFile": "/etc/mokapi/mokapi.yaml",
			"values": [
				{ "key": "log.level", "value": "debug", "source": "cli", "name": "--log-level",
				  "replaces": [ { "source": "env", "name": "MOKAPI_LOG_LEVEL", "value": "warn" }, { "source": "file", "value": "info" } ] },
				{ "key": "rootCaKey", "value": "••••••", "secret": true, "source": "file" },
				{ "key": "api.path", "value": "/", "source": "default" }
			]
		}`, string(getSystemConfig(t, h)))
	})

	t.Run("no config file found", func(t *testing.T) {
		h := newSystemHandler(&static.Config{}, WithStartupReport(StartupReport{
			Searched: []string{"/app/mokapi.yaml", "/etc/mokapi/mokapi.yaml"},
		}))

		require.JSONEq(t, `{"searched": ["/app/mokapi.yaml", "/etc/mokapi/mokapi.yaml"], "values": []}`, string(getSystemConfig(t, h)))
	})

	// The tests and acceptance/ build the handler without the command, so nothing is known of how Mokapi was started.
	// The endpoint still answers with an empty report instead of failing.
	t.Run("no report", func(t *testing.T) {
		h := newSystemHandler(&static.Config{})

		require.JSONEq(t, `{"values": []}`, string(getSystemConfig(t, h)))
	})
}

func TestHandler_SystemMemory_SizeFrom(t *testing.T) {
	cfg := &static.Config{Event: static.Event{Store: map[string]static.Store{
		"default": {Size: 7},
		"my.api":  {Size: 5},
	}}}
	report := StartupReport{Values: []StartupValue{
		{Key: "event.store.default.size", Value: "7", Source: "env", Name: "MOKAPI_EVENT_STORE_DEFAULT_SIZE"},
		{Key: "event.store.my.api.size", Value: "5", Source: "file"},
	}}

	sizeFromOf := func(t *testing.T, h *handler, api string) map[string]any {
		traits := events.NewTraits().WithNamespace("http").WithName(api).With("path", "/pets")
		h.app.Events.SetStore(7, traits)
		require.NoError(t, h.app.Events.Push(&memoryTestEvent{}, traits))
		body := getSystemMemory(t, h)
		for _, g := range body["eventStores"].(map[string]any)["groups"].([]any) {
			if group := g.(map[string]any); group["name"] == api {
				return group["sizeFrom"].(map[string]any)
			}
		}
		require.Fail(t, "no group", api)
		return nil
	}

	t.Run("default entry", func(t *testing.T) {
		h := newSystemHandler(cfg, WithStartupReport(report))

		body := getSystemMemory(t, h)

		require.Equal(t, map[string]any{
			"entry": "default", "key": "event.store.default.size",
			"source": "env", "name": "MOKAPI_EVENT_STORE_DEFAULT_SIZE",
		}, body["eventStores"].(map[string]any)["default"].(map[string]any)["sizeFrom"])
	})

	t.Run("entry of an API with a dot in its name", func(t *testing.T) {
		h := newSystemHandler(cfg, WithStartupReport(report))

		require.Equal(t, map[string]any{
			"entry": "api", "key": "event.store.my.api.size", "source": "file",
		}, sizeFromOf(t, h, "my.api"))
	})

	t.Run("default size of the config", func(t *testing.T) {
		report := StartupReport{Values: []StartupValue{{Key: "event.store.default.size", Value: "7", Source: "default"}}}
		h := newSystemHandler(cfg, WithStartupReport(report))

		require.Equal(t, map[string]any{
			"entry": "default", "key": "event.store.default.size", "source": "default",
		}, sizeFromOf(t, h, "Shop"))
	})

	t.Run("built-in value has no key and no source", func(t *testing.T) {
		h := newSystemHandler(&static.Config{}, WithStartupReport(report))

		body := getSystemMemory(t, h)

		require.Equal(t, map[string]any{"entry": "builtin"},
			body["eventStores"].(map[string]any)["default"].(map[string]any)["sizeFrom"])
	})

	t.Run("key that the report doesn't have", func(t *testing.T) {
		h := newSystemHandler(cfg)

		body := getSystemMemory(t, h)

		require.Equal(t, map[string]any{"entry": "default", "key": "event.store.default.size"},
			body["eventStores"].(map[string]any)["default"].(map[string]any)["sizeFrom"])
	})
}
