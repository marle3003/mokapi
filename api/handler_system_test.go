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

func newSystemHandler(cfg *static.Config) *handler {
	app := runtime.New(cfg, &dynamictest.Reader{})
	h := New(app, static.Api{}).(*handler)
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
