package api_test

import (
	"mokapi/api"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/config/static"
	"mokapi/runtime"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

const storybook = "http://localhost:6006"

type spyHandler struct {
	called bool
}

func (s *spyHandler) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	s.called = true
	w.WriteHeader(http.StatusOK)
}

type corsFixture struct {
	handler http.Handler
	health  *spyHandler
	mcp     *spyHandler
}

func newCorsFixture(cfg static.Api) corsFixture {
	h := api.New(runtime.New(&static.Config{}, &dynamictest.Reader{}), cfg)
	f := corsFixture{handler: h, health: &spyHandler{}, mcp: &spyHandler{}}
	h.RegisterHealthHandler("/health", f.health)
	h.RegisterMcpHandler("/mcp", f.mcp)
	return f
}

func (f corsFixture) do(method, url, origin string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, url, nil)
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	rr := httptest.NewRecorder()
	f.handler.ServeHTTP(rr, r)
	return rr
}

func restricted(origins ...string) static.Api {
	return static.Api{Dashboard: true, Cors: static.Cors{Origins: origins}}
}

func TestHandler_Cors_AllowAll(t *testing.T) {
	f := newCorsFixture(restricted("*"))

	t.Run("answers any origin with a wildcard and no Vary", func(t *testing.T) {
		rr := f.do(http.MethodGet, "http://foo.api/api/info", "http://evil.example")
		require.Equal(t, http.StatusOK, rr.Code)
		require.Equal(t, "*", rr.Header().Get("Access-Control-Allow-Origin"))
		require.Empty(t, rr.Header().Values("Vary"))
	})

	t.Run("wildcard among other entries allows all", func(t *testing.T) {
		f := newCorsFixture(restricted(storybook, "*"))
		rr := f.do(http.MethodGet, "http://foo.api/api/info", "http://evil.example")
		require.Equal(t, http.StatusOK, rr.Code)
		require.Equal(t, "*", rr.Header().Get("Access-Control-Allow-Origin"))
	})

	t.Run("preflight as before", func(t *testing.T) {
		rr := f.do(http.MethodOptions, "http://foo.api/api/info", "http://evil.example")
		require.Equal(t, http.StatusNoContent, rr.Code)
		require.Equal(t, "*", rr.Header().Get("Access-Control-Allow-Origin"))
		require.Equal(t, "GET, POST, PUT, DELETE", rr.Header().Get("Access-Control-Allow-Methods"))
		require.Empty(t, rr.Header().Values("Vary"))
	})
}

func TestHandler_Cors_Restricted(t *testing.T) {
	f := newCorsFixture(restricted(storybook))

	t.Run("listed origin on GET", func(t *testing.T) {
		rr := f.do(http.MethodGet, "http://foo.api/api/info", storybook)
		require.Equal(t, http.StatusOK, rr.Code)
		require.Equal(t, storybook, rr.Header().Get("Access-Control-Allow-Origin"))
		require.Equal(t, []string{"Origin"}, rr.Header().Values("Vary"))
	})

	t.Run("listed origin on POST", func(t *testing.T) {
		rr := f.do(http.MethodPost, "http://foo.api/api/schema/example", storybook)
		require.NotEqual(t, http.StatusForbidden, rr.Code)
		require.Equal(t, storybook, rr.Header().Get("Access-Control-Allow-Origin"))
		require.Equal(t, []string{"Origin"}, rr.Header().Values("Vary"))
	})

	t.Run("listed origin on preflight", func(t *testing.T) {
		rr := f.do(http.MethodOptions, "http://foo.api/api/info", storybook)
		require.Equal(t, http.StatusNoContent, rr.Code)
		require.Equal(t, storybook, rr.Header().Get("Access-Control-Allow-Origin"))
		require.Equal(t, "GET, POST, PUT, DELETE", rr.Header().Get("Access-Control-Allow-Methods"))
		require.Equal(t, "Content-Type", rr.Header().Get("Access-Control-Allow-Headers"))
		require.Equal(t, []string{"Origin"}, rr.Header().Values("Vary"))
	})

	t.Run("listed origin in other case", func(t *testing.T) {
		rr := f.do(http.MethodGet, "http://foo.api/api/info", "http://LOCALHOST:6006")
		require.Equal(t, http.StatusOK, rr.Code)
		require.Equal(t, "http://LOCALHOST:6006", rr.Header().Get("Access-Control-Allow-Origin"))
	})

	t.Run("same origin passes", func(t *testing.T) {
		rr := f.do(http.MethodPost, "http://foo.api/api/schema/example", "http://foo.api")
		require.NotEqual(t, http.StatusForbidden, rr.Code)
	})

	t.Run("same origin in other case passes", func(t *testing.T) {
		rr := f.do(http.MethodGet, "http://foo.api/api/info", "http://FOO.api")
		require.Equal(t, http.StatusOK, rr.Code)
	})

	t.Run("https variant of the own host is a foreign origin", func(t *testing.T) {
		rr := f.do(http.MethodGet, "http://foo.api/api/info", "https://foo.api")
		require.Equal(t, http.StatusForbidden, rr.Code)
	})

	t.Run("request without Origin passes without CORS headers", func(t *testing.T) {
		rr := f.do(http.MethodGet, "http://foo.api/api/info", "")
		require.Equal(t, http.StatusOK, rr.Code)
		require.Empty(t, rr.Header().Get("Access-Control-Allow-Origin"))
		require.Equal(t, []string{"Origin"}, rr.Header().Values("Vary"))
	})
}

func TestHandler_Cors_ForeignOriginIsRejected(t *testing.T) {
	testcases := []struct {
		name   string
		cfg    static.Api
		method string
		url    string
		origin string
	}{
		{name: "GET", method: http.MethodGet, url: "http://foo.api/api/info", origin: "http://evil.example"},
		{name: "POST", method: http.MethodPost, url: "http://foo.api/api/schema/example", origin: "http://evil.example"},
		{name: "preflight", method: http.MethodOptions, url: "http://foo.api/api/info", origin: "http://evil.example"},
		{name: "null origin", method: http.MethodGet, url: "http://foo.api/api/info", origin: "null"},
		{name: "health check", method: http.MethodGet, url: "http://foo.api/health", origin: "http://evil.example"},
		{name: "MCP server", method: http.MethodPost, url: "http://foo.api/mcp", origin: "http://evil.example"},
		{name: "dashboard file", method: http.MethodGet, url: "http://foo.api/dashboard", origin: "http://evil.example"},
		{
			name:   "below api path",
			cfg:    static.Api{Dashboard: true, Path: "/mokapi", Cors: static.Cors{Origins: []string{storybook}}},
			method: http.MethodGet, url: "http://foo.api/mokapi/api/info", origin: "http://evil.example",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := tc.cfg
			if cfg.Cors.Origins == nil {
				cfg = restricted(storybook)
			}
			f := newCorsFixture(cfg)

			rr := f.do(tc.method, tc.url, tc.origin)

			require.Equal(t, http.StatusForbidden, rr.Code)
			require.Contains(t, rr.Body.String(), "origin "+tc.origin+" is not allowed")
			require.Empty(t, rr.Header().Get("Access-Control-Allow-Origin"))
			require.False(t, f.health.called, "health handler must not run")
			require.False(t, f.mcp.called, "MCP handler must not run")
		})
	}
}

func TestHandler_Cors_ListedOriginReachesHealthMcpAndDashboard(t *testing.T) {
	f := newCorsFixture(restricted(storybook))

	require.Equal(t, http.StatusOK, f.do(http.MethodGet, "http://foo.api/health", storybook).Code)
	require.True(t, f.health.called)

	require.Equal(t, http.StatusOK, f.do(http.MethodPost, "http://foo.api/mcp", storybook).Code)
	require.True(t, f.mcp.called)

	rr := f.do(http.MethodGet, "http://foo.api/dashboard", storybook)
	require.Equal(t, http.StatusOK, rr.Code)
	require.Equal(t, storybook, rr.Header().Get("Access-Control-Allow-Origin"))
}

func TestHandler_Cors_ApiPath(t *testing.T) {
	f := newCorsFixture(static.Api{Dashboard: true, Path: "/mokapi", Cors: static.Cors{Origins: []string{storybook}}})

	rr := f.do(http.MethodGet, "http://foo.api/mokapi/api/info", storybook)
	require.Equal(t, http.StatusOK, rr.Code)
	require.Equal(t, storybook, rr.Header().Get("Access-Control-Allow-Origin"))
}

func TestHandler_Cors_EmptyListAllowsOnlySameOriginAndNoOrigin(t *testing.T) {
	f := newCorsFixture(restricted())

	require.Equal(t, http.StatusOK, f.do(http.MethodGet, "http://foo.api/api/info", "").Code)
	require.Equal(t, http.StatusOK, f.do(http.MethodGet, "http://foo.api/api/info", "http://foo.api").Code)
	require.Equal(t, http.StatusForbidden, f.do(http.MethodGet, "http://foo.api/api/info", storybook).Code)
}
