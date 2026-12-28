package api_test

import (
	"context"
	"encoding/json"
	"mokapi/api"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/config/static"
	"mokapi/runtime"
	"mokapi/safe"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

type playgroundFixture struct {
	app     *runtime.App
	handler http.Handler
	events  chan dynamic.ConfigEvent
}

func newPlaygroundFixture(t *testing.T, cfg static.Api) *playgroundFixture {
	t.Helper()
	app := runtime.New(&static.Config{}, &dynamictest.Reader{})
	events := make(chan dynamic.ConfigEvent, 10)
	pool := safe.NewPool(context.Background())
	t.Cleanup(pool.Stop)
	require.NoError(t, app.Playground.Start(events, pool))
	return &playgroundFixture{app: app, handler: api.New(app, cfg), events: events}
}

func playgroundApi() static.Api {
	return static.Api{Playground: true, Cors: static.Cors{Origins: []string{"*"}}}
}

// do sends a request to the playground like the dashboard on localhost does.
func (f *playgroundFixture) do(method, path, body string, headers ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://localhost:8080"+path, strings.NewReader(body))
	for i := 0; i < len(headers); i += 2 {
		if headers[i] == "Host" {
			r.Host = headers[i+1]
		} else {
			r.Header.Set(headers[i], headers[i+1])
		}
	}
	rr := httptest.NewRecorder()
	f.handler.ServeHTTP(rr, r)
	return rr
}

func (f *playgroundFixture) run(name, source string) *httptest.ResponseRecorder {
	b, _ := json.Marshal(map[string]string{"source": source})
	return f.do(http.MethodPut, "/api/playground/scripts/"+name, string(b), "Content-Type", "application/json")
}

func TestHandler_Playground(t *testing.T) {
	t.Run("list is empty at first", func(t *testing.T) {
		f := newPlaygroundFixture(t, playgroundApi())
		rr := f.do(http.MethodGet, "/api/playground/scripts", "")
		require.Equal(t, http.StatusOK, rr.Code)
		require.Equal(t, "application/json", rr.Header().Get("Content-Type"))
		require.JSONEq(t, `[]`, rr.Body.String())
	})

	t.Run("run returns the script and sends it to the watcher", func(t *testing.T) {
		f := newPlaygroundFixture(t, playgroundApi())

		rr := f.run("orders.ts", "export default function() {}")

		require.Equal(t, http.StatusOK, rr.Code)
		require.JSONEq(t, `{"name":"orders.ts","source":"export default function() {}","status":"running","run":1}`, rr.Body.String())
		evt := <-f.events
		require.Equal(t, "playground:/orders.ts", evt.Name)
		require.Equal(t, dynamic.Create, evt.Event)
	})

	t.Run("list shows the scripts with a load error", func(t *testing.T) {
		f := newPlaygroundFixture(t, playgroundApi())
		f.run("orders.ts", "x")
		run := (<-f.events).Config.Info.Checksum
		f.app.Playground.LoadFailed("orders.ts", run, &dynamic.SourceError{Line: 3, Column: 8, Err: errTest("script error: unexpected: /orders.ts:3:7")})

		rr := f.do(http.MethodGet, "/api/playground/scripts", "")

		var list []map[string]any
		require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &list))
		require.Len(t, list, 1)
		require.NotEmpty(t, list[0]["loaded"], "a failed load ends the loading")
		delete(list[0], "loaded")
		require.Equal(t, map[string]any{
			"name": "orders.ts", "source": "x", "status": "error", "run": float64(1),
			"error": map[string]any{"message": "script error: unexpected: /orders.ts:3:7", "line": float64(3), "column": float64(7)},
		}, list[0])
	})

	t.Run("list leaves out loaded until the run is loaded", func(t *testing.T) {
		f := newPlaygroundFixture(t, playgroundApi())
		f.run("orders.js", "x")
		run := (<-f.events).Config.Info.Checksum
		require.NotContains(t, f.do(http.MethodGet, "/api/playground/scripts", "").Body.String(), "loaded")

		f.app.Playground.Loaded("orders.js", run)

		var list []map[string]any
		require.NoError(t, json.Unmarshal(f.do(http.MethodGet, "/api/playground/scripts", "").Body.Bytes(), &list))
		require.NotEmpty(t, list[0]["loaded"])
		require.EqualValues(t, 1, list[0]["run"])
	})

	t.Run("stop answers 204 and sends a delete", func(t *testing.T) {
		f := newPlaygroundFixture(t, playgroundApi())
		f.run("orders.js", "x")
		<-f.events

		rr := f.do(http.MethodDelete, "/api/playground/scripts/orders.js", "")

		require.Equal(t, http.StatusNoContent, rr.Code)
		require.Equal(t, dynamic.Delete, (<-f.events).Event)
		require.Equal(t, http.StatusOK, f.do(http.MethodGet, "/api/playground/scripts", "").Code)
		require.JSONEq(t, `[]`, f.do(http.MethodGet, "/api/playground/scripts", "").Body.String())
	})

	t.Run("stop of an unknown script is 204", func(t *testing.T) {
		f := newPlaygroundFixture(t, playgroundApi())
		rr := f.do(http.MethodDelete, "/api/playground/scripts/unknown.js", "")
		require.Equal(t, http.StatusNoContent, rr.Code)
		require.Empty(t, f.events)
	})

	t.Run("output with since", func(t *testing.T) {
		f := newPlaygroundFixture(t, playgroundApi())
		f.run("orders.js", "x")
		run := (<-f.events).Config.Info.Checksum
		f.app.Playground.Log("orders.js", run, "log", "first", "")
		f.app.Playground.Log("orders.js", run, "warn", "second", "event-1")

		rr := f.do(http.MethodGet, "/api/playground/scripts/orders.js/output", "")
		require.Equal(t, http.StatusOK, rr.Code)
		var out struct {
			Lines []map[string]any `json:"lines"`
			Next  int              `json:"next"`
		}
		require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &out))
		require.Len(t, out.Lines, 2)
		require.Equal(t, "second", out.Lines[1]["message"])
		require.Equal(t, "warn", out.Lines[1]["level"])
		require.Equal(t, "event-1", out.Lines[1]["eventId"])
		require.EqualValues(t, 2, out.Lines[1]["seq"])
		require.EqualValues(t, 1, out.Lines[1]["run"])
		require.NotContains(t, out.Lines[1], "kind", "a line of the script has no kind")
		require.NotEmpty(t, out.Lines[1]["time"])
		require.Equal(t, 2, out.Next)

		rr = f.do(http.MethodGet, "/api/playground/scripts/orders.js/output?since=1", "")
		require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &out))
		require.Len(t, out.Lines, 1)
		require.Equal(t, "second", out.Lines[0]["message"])

		rr = f.do(http.MethodGet, "/api/playground/scripts/orders.js/output?since=2", "")
		require.JSONEq(t, `{"lines":[],"next":2}`, rr.Body.String())
	})

	t.Run("output has the kind of the lines Mokapi writes", func(t *testing.T) {
		f := newPlaygroundFixture(t, playgroundApi())
		f.run("orders.js", "x")
		run := (<-f.events).Config.Info.Checksum
		f.app.Playground.Loaded("orders.js", run)
		f.app.Playground.Handled("orders.js", run, "event-1")

		rr := f.do(http.MethodGet, "/api/playground/scripts/orders.js/output", "")

		var out struct {
			Lines []map[string]any `json:"lines"`
		}
		require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &out))
		require.Len(t, out.Lines, 2)
		require.Equal(t, "loaded", out.Lines[0]["kind"])
		require.Equal(t, "handled", out.Lines[1]["kind"])
		require.Equal(t, "event-1", out.Lines[1]["eventId"])
		require.Equal(t, "", out.Lines[1]["message"])
		require.EqualValues(t, 1, out.Lines[1]["run"])
	})

	t.Run("output of an unknown script is 404", func(t *testing.T) {
		f := newPlaygroundFixture(t, playgroundApi())
		rr := f.do(http.MethodGet, "/api/playground/scripts/unknown.js/output", "")
		require.Equal(t, http.StatusNotFound, rr.Code)
		require.Contains(t, rr.Body.String(), `"message"`)
	})

	t.Run("bad requests", func(t *testing.T) {
		f := newPlaygroundFixture(t, playgroundApi())
		for _, tc := range []struct {
			name string
			rr   *httptest.ResponseRecorder
		}{
			{"name without extension", f.run("orders", "x")},
			{"name with other extension", f.run("orders.txt", "x")},
			{"source too large", f.run("orders.js", strings.Repeat("a", runtime.PlaygroundMaxSourceSize+1))},
			{"invalid json", f.do(http.MethodPut, "/api/playground/scripts/orders.js", "{not json")},
			{"stop with bad name", f.do(http.MethodDelete, "/api/playground/scripts/orders.txt", "")},
			{"output since is not a number", f.do(http.MethodGet, "/api/playground/scripts/orders.js/output?since=abc", "")},
		} {
			require.Equal(t, http.StatusBadRequest, tc.rr.Code, tc.name)
			require.Contains(t, tc.rr.Body.String(), `"message"`, tc.name)
		}
		require.Empty(t, f.events)
	})

	t.Run("run before the watcher started is 503", func(t *testing.T) {
		app := runtime.New(&static.Config{}, &dynamictest.Reader{})
		f := &playgroundFixture{app: app, handler: api.New(app, playgroundApi())}
		require.Equal(t, http.StatusServiceUnavailable, f.run("orders.js", "x").Code)
	})

	t.Run("preflight of the dashboard", func(t *testing.T) {
		f := newPlaygroundFixture(t, playgroundApi())
		rr := f.do(http.MethodOptions, "/api/playground/scripts/orders.js", "")
		require.Equal(t, http.StatusNoContent, rr.Code)
		require.Equal(t, "GET, POST, PUT, DELETE", rr.Header().Get("Access-Control-Allow-Methods"))
	})

	t.Run("path prefix of the api", func(t *testing.T) {
		cfg := playgroundApi()
		cfg.Path = "/mokapi"
		f := newPlaygroundFixture(t, cfg)
		rr := f.do(http.MethodPut, "/mokapi/api/playground/scripts/orders.js", `{"source":"x"}`)
		require.Equal(t, http.StatusOK, rr.Code)
	})
}

type errTest string

func (e errTest) Error() string { return string(e) }

func TestHandler_Playground_Disabled(t *testing.T) {
	f := newPlaygroundFixture(t, static.Api{Cors: static.Cors{Origins: []string{"*"}}})

	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/playground/scripts"},
		{http.MethodPut, "/api/playground/scripts/orders.js"},
		{http.MethodDelete, "/api/playground/scripts/orders.js"},
		{http.MethodGet, "/api/playground/scripts/orders.js/output"},
		{http.MethodGet, "/api/playground/unknown"},
	} {
		rr := f.do(tc.method, tc.path, `{"source":"x"}`)
		require.Equal(t, http.StatusForbidden, rr.Code, tc.method+" "+tc.path)
		require.Contains(t, rr.Body.String(), "api.playground", tc.method+" "+tc.path)
	}
	require.Empty(t, f.events)
	require.Empty(t, f.app.Playground.List())
}

// The playground runs code with the rights of Mokapi, so it never accepts every origin like the
// rest of the API does with the default api.cors.origins "*".
func TestHandler_Playground_OriginGuard(t *testing.T) {
	const listed = "http://localhost:6006"
	const foreign = "http://evil.example"

	testcases := []struct {
		name    string
		origins []string
		headers []string
		status  int
	}{
		{"no origin", []string{"*"}, nil, http.StatusOK},
		{"same origin", []string{"*"}, []string{"Origin", "http://localhost:8080"}, http.StatusOK},
		{"same origin, case-insensitive", []string{"*"}, []string{"Origin", "HTTP://LOCALHOST:8080"}, http.StatusOK},
		{"listed origin", []string{listed}, []string{"Origin", listed, "Host", "localhost:8080"}, http.StatusOK},
		{"listed origin next to *", []string{"*", listed}, []string{"Origin", listed}, http.StatusOK},
		{"foreign origin with *", []string{"*"}, []string{"Origin", foreign}, http.StatusForbidden},
		{"foreign origin with other list", []string{listed}, []string{"Origin", foreign}, http.StatusForbidden},
		{"foreign origin with empty list", nil, []string{"Origin", foreign}, http.StatusForbidden},
		{"loopback ip", []string{"*"}, []string{"Host", "127.0.0.1:8080"}, http.StatusOK},
		{"ipv6 loopback", []string{"*"}, []string{"Host", "[::1]:8080"}, http.StatusOK},
		{"localhost without port", []string{"*"}, []string{"Host", "localhost"}, http.StatusOK},
		{"foreign host", []string{"*"}, []string{"Host", "evil.example:8080"}, http.StatusForbidden},
		{"dns rebinding: same origin on foreign host", []string{"*"}, []string{"Host", "evil.example:8080", "Origin", "http://evil.example:8080"}, http.StatusForbidden},
		{"lan address", []string{"*"}, []string{"Host", "192.168.1.5:8080"}, http.StatusForbidden},
		{"host of a listed origin", []string{"https://mokapi.example.com"}, []string{"Host", "mokapi.example.com"}, http.StatusOK},
		{"host of a listed origin with origin of it", []string{"https://mokapi.example.com"}, []string{"Host", "mokapi.example.com", "Origin", "https://mokapi.example.com"}, http.StatusOK},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			f := newPlaygroundFixture(t, static.Api{Playground: true, Cors: static.Cors{Origins: tc.origins}})

			rr := f.do(http.MethodGet, "/api/playground/scripts", "", tc.headers...)

			require.Equal(t, tc.status, rr.Code, rr.Body.String())
			if tc.status == http.StatusForbidden && slices.Contains(tc.origins, "*") {
				require.Contains(t, rr.Body.String(), "api.cors.origins")
			}
		})
	}

	t.Run("rejected run does not start a script", func(t *testing.T) {
		f := newPlaygroundFixture(t, playgroundApi())
		rr := f.do(http.MethodPut, "/api/playground/scripts/orders.js", `{"source":"x"}`, "Origin", foreign)
		require.Equal(t, http.StatusForbidden, rr.Code)
		require.Empty(t, f.events)
		require.Empty(t, f.app.Playground.List())
	})
}
