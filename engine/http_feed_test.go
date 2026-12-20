package engine_test

import (
	"context"
	"io"
	"mokapi/engine"
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"mokapi/providers/openapi"
	"mokapi/providers/openapi/openapitest"
	"mokapi/providers/openapi/schema/schematest"
	"mokapi/runtime"
	"mokapi/runtime/monitor"
	"mokapi/runtime/runtimetest"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

func TestHttpFeedClient_Send(t *testing.T) {
	logrus.SetOutput(io.Discard)

	newApi := func(name string, routes ...string) *openapi.Config {
		item := schematest.New("object",
			schematest.WithProperty("data", schematest.New("string")),
			schematest.WithRequired("data"),
		)
		opts := []openapitest.ConfigOptions{openapitest.WithInfo(name, "", "")}
		for _, route := range routes {
			opts = append(opts, openapitest.WithPath(route, openapitest.WithOperation(http.MethodGet,
				openapitest.WithResponse(http.StatusOK, openapitest.WithContent("text/event-stream", openapitest.WithItemSchema(item))),
			)))
		}
		return openapitest.NewConfig("3.2", opts...)
	}
	keepOpen := enginetest.HttpEventHandlerFunc(func(_ *common.HttpEventRequest, res *common.HttpEventResponse) []*common.Action {
		if _, err := res.Stream(common.HttpStreamOptions{KeepOpen: true}); err != nil {
			panic(err)
		}
		return nil
	})
	// openFeed connects a client to path of the API and returns once the feed is open
	openFeed := func(t *testing.T, app *runtime.App, api, path string) {
		t.Helper()
		info := app.Http.Get(api)
		h := info.Handler(info.Config(), monitor.NewHttp(), keepOpen, app.Events)
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		go h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "http://localhost"+path, nil).WithContext(ctx))
		require.Eventually(t, func() bool {
			n, err := info.SendToFeeds(path, map[string]any{"data": "open"})
			return err == nil && n > 0
		}, 5*time.Second, time.Millisecond)
	}
	item := map[string]any{"data": "pushed"}

	testcases := []struct {
		name  string
		setup func(t *testing.T) *runtime.App
		api   string
		path  string
		count int
		err   string
	}{
		{
			name: "API given",
			setup: func(t *testing.T) *runtime.App {
				app := runtimetest.NewApp(runtimetest.WithHttp(newApi("foo", "/chat"), newApi("bar", "/chat")))
				openFeed(t, app, "foo", "/chat")
				openFeed(t, app, "bar", "/chat")
				return app
			},
			api:   "foo",
			path:  "/chat",
			count: 1,
		},
		{
			name: "no API, route in one API",
			setup: func(t *testing.T) *runtime.App {
				app := runtimetest.NewApp(runtimetest.WithHttp(newApi("foo", "/chat"), newApi("bar", "/news")))
				openFeed(t, app, "foo", "/chat")
				return app
			},
			path:  "/chat",
			count: 1,
		},
		{
			name: "no API, concrete path matches a template of one API only",
			setup: func(t *testing.T) *runtime.App {
				app := runtimetest.NewApp(runtimetest.WithHttp(newApi("foo", "/users/{id}/events"), newApi("bar", "/news")))
				openFeed(t, app, "foo", "/users/7/events")
				return app
			},
			path:  "/users/7/events",
			count: 1,
		},
		{
			name: "no API, count of all feeds of the route",
			setup: func(t *testing.T) *runtime.App {
				app := runtimetest.NewApp(runtimetest.WithHttp(newApi("foo", "/users/{id}/events")))
				openFeed(t, app, "foo", "/users/7/events")
				openFeed(t, app, "foo", "/users/8/events")
				return app
			},
			path:  "/users/{id}/events",
			count: 2,
		},
		{
			name: "route without open feeds",
			setup: func(t *testing.T) *runtime.App {
				return runtimetest.NewApp(runtimetest.WithHttp(newApi("foo", "/chat")))
			},
			path:  "/chat",
			count: 0,
		},
		{
			name: "same route in two APIs without API",
			setup: func(t *testing.T) *runtime.App {
				return runtimetest.NewApp(runtimetest.WithHttp(newApi("foo", "/chat"), newApi("bar", "/chat")))
			},
			path: "/chat",
			err:  "ambiguous HTTP route '/chat': specify the API",
		},
		{
			name: "unknown API",
			setup: func(t *testing.T) *runtime.App {
				return runtimetest.NewApp(runtimetest.WithHttp(newApi("foo", "/chat")))
			},
			api:  "bar",
			path: "/chat",
			err:  "HTTP API 'bar' not found",
		},
		{
			name: "unknown route with API",
			setup: func(t *testing.T) *runtime.App {
				return runtimetest.NewApp(runtimetest.WithHttp(newApi("foo", "/chat")))
			},
			api:  "foo",
			path: "/chta",
			err:  "no HTTP route matches /chta in API 'foo'",
		},
		{
			name: "unknown route without API",
			setup: func(t *testing.T) *runtime.App {
				return runtimetest.NewApp(runtimetest.WithHttp(newApi("foo", "/chat"), newApi("bar", "/news")))
			},
			path: "/chta",
			err:  "no HTTP route matches /chta",
		},
		{
			name: "no API loaded",
			setup: func(t *testing.T) *runtime.App {
				return runtimetest.NewApp()
			},
			path: "/chat",
			err:  "no HTTP route matches /chat",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			app := tc.setup(t)

			count, err := engine.NewHttpFeedClient(app).Send(tc.api, tc.path, item)

			if tc.err != "" {
				require.EqualError(t, err, tc.err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.count, count)
		})
	}
}
