package api_test

import (
	"mokapi/api"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/config/static"
	"mokapi/health"
	"mokapi/providers/openapi"
	"mokapi/runtime"
	"mokapi/runtime/runtimetest"
	"mokapi/try"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHandler_ServeHTTP(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T, h http.Handler)
	}{
		{
			name: "PATCH is not allowed",
			test: func(t *testing.T, h http.Handler) {
				r := httptest.NewRequest(http.MethodPatch, "http://foo.api", nil)
				rr := httptest.NewRecorder()
				h.ServeHTTP(rr, r)
				require.Equal(t, http.StatusMethodNotAllowed, rr.Code)
			},
		},
		{
			name: "should 405 when POST to file server",
			test: func(t *testing.T, h http.Handler) {
				r := httptest.NewRequest(http.MethodPost, "http://foo.api", nil)
				rr := httptest.NewRecorder()
				h.ServeHTTP(rr, r)
				require.Equal(t, http.StatusMethodNotAllowed, rr.Code)
			},
		},
		{
			name: "cors is set",
			test: func(t *testing.T, h http.Handler) {
				r := httptest.NewRequest(http.MethodGet, "http://foo.api/api/info", nil)
				rr := httptest.NewRecorder()
				h.ServeHTTP(rr, r)
				require.Equal(t, http.StatusOK, rr.Code)
				require.Equal(t, "*", rr.Header().Get("Access-Control-Allow-Origin"))
			},
		},
		{
			name: "info",
			test: func(t *testing.T, h http.Handler) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/info",
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.HasHeader("Content-Type", "application/json"),
					try.HasBody(`{"version":"0.0.0","buildTime":"","search":{"enabled":false},"playground":{"enabled":false}}`))
			},
		},
		{
			name: "openapi path should return index.html",
			test: func(t *testing.T, h http.Handler) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/dashboard/http/services/petstore/paths/%2Fpets%2F%7BpetId%7D",
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.HasHeader("Content-Type", "text/html; charset=utf-8"))
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := api.New(runtime.New(&static.Config{}, &dynamictest.Reader{}), static.Api{Dashboard: true, Cors: static.Cors{Origins: []string{"*"}}})
			tc.test(t, h)
		})
	}
}

func TestHandler_Api_Info(t *testing.T) {
	testcases := []struct {
		name string
		app  *runtime.App
		fn   func(t *testing.T, h http.Handler)
	}{
		{
			name: "version 1.0",
			app:  &runtime.App{Version: "1.0", BuildTime: "2025-01-04T23:20:50.52Z"},
			fn: func(t *testing.T, h http.Handler) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/info",
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.HasHeader("Content-Type", "application/json"),
					try.HasBody(`{"version":"1.0","buildTime":"2025-01-04T23:20:50.52Z","search":{"enabled":false},"playground":{"enabled":false}}`))
			},
		},
		{
			name: "http active",
			app:  runtimetest.NewHttpApp(&openapi.Config{}),
			fn: func(t *testing.T, h http.Handler) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/info",
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.HasHeader("Content-Type", "application/json"),
					try.HasBody(`{"version":"0.0.0","buildTime":"","activeServices":["http"],"search":{"enabled":false},"playground":{"enabled":false}}`))
			},
		},
		{
			name: "kafka active",
			app:  runtimetest.NewApp(runtimetest.WithKafkaInfo("foo", &runtime.KafkaInfo{})),
			fn: func(t *testing.T, h http.Handler) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/info",
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.HasHeader("Content-Type", "application/json"),
					try.HasBody(`{"version":"0.0.0","buildTime":"","activeServices":["kafka"],"search":{"enabled":false},"playground":{"enabled":false}}`))
			},
		},
		{
			name: "smtp active",
			app:  runtimetest.NewApp(runtimetest.WithMailInfo("foo", &runtime.MailInfo{})),
			fn: func(t *testing.T, h http.Handler) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/info",
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.HasHeader("Content-Type", "application/json"),
					try.HasBody(`{"version":"0.0.0","buildTime":"","activeServices":["mail"],"search":{"enabled":false},"playground":{"enabled":false}}`))
			},
		},
		{
			name: "ldap active",
			app:  runtimetest.NewApp(runtimetest.WithLdapInfo("foo", &runtime.LdapInfo{})),
			fn: func(t *testing.T, h http.Handler) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/info",
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.HasHeader("Content-Type", "application/json"),
					try.HasBody(`{"version":"0.0.0","buildTime":"","activeServices":["ldap"],"search":{"enabled":false},"playground":{"enabled":false}}`))
			},
		},
		{
			name: "mqtt active",
			app:  runtimetest.NewApp(runtimetest.WithMqttInfo("foo", &runtime.MqttInfo{})),
			fn: func(t *testing.T, h http.Handler) {
				try.Handler(t,
					http.MethodGet,
					"http://foo.api/api/info",
					nil,
					"",
					h,
					try.HasStatusCode(200),
					try.HasHeader("Content-Type", "application/json"),
					try.HasBody(`{"version":"0.0.0","buildTime":"","activeServices":["mqtt"],"search":{"enabled":false},"playground":{"enabled":false}}`))
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := api.New(tc.app, static.Api{})
			tc.fn(t, h)
		})
	}
}

func TestHandler_NoDashboard(t *testing.T) {
	h := api.New(runtime.New(&static.Config{}, &dynamictest.Reader{}), static.Api{Dashboard: false})
	try.Handler(t,
		http.MethodGet,
		"http://foo.api",
		nil,
		"",
		h,
		try.HasStatusCode(404),
		try.HasHeader("Content-Type", "text/plain; charset=utf-8"),
		try.HasBody("not found\n"))
}

func TestHandler_PlaygroundEnabled(t *testing.T) {
	h := api.New(runtime.New(&static.Config{}, &dynamictest.Reader{}), static.Api{Playground: true})

	try.Handler(t, http.MethodGet, "http://foo.api/api/info", nil, "", h,
		try.HasStatusCode(200),
		try.HasBody(`{"version":"0.0.0","buildTime":"","search":{"enabled":false},"playground":{"enabled":true}}`))
}

func TestHandler_SearchEnabled(t *testing.T) {
	h := api.New(runtime.New(&static.Config{}, &dynamictest.Reader{}), static.Api{Dashboard: true, Search: static.Search{Enabled: true, InMemory: true}})
	try.Handler(t,
		http.MethodGet,
		"http://foo.api/api/info",
		nil,
		"",
		h,
		try.HasStatusCode(200),
		try.HasHeader("Content-Type", "application/json"),
		try.HasBody(`{"version":"0.0.0","buildTime":"","search":{"enabled":true},"playground":{"enabled":false}}`))
}

func TestHandler_Health(t *testing.T) {
	testcases := []struct {
		name string
		cfg  *static.Config
		test func(t *testing.T, h http.Handler)
	}{
		{
			name: "POST is not allowed",
			cfg:  &static.Config{},
			test: func(t *testing.T, h http.Handler) {
				r := httptest.NewRequest(http.MethodPatch, "http://foo.api/health", nil)
				rr := httptest.NewRecorder()
				h.ServeHTTP(rr, r)
				require.Equal(t, http.StatusMethodNotAllowed, rr.Code)
			},
		},
		{
			name: "GET /health",
			cfg:  &static.Config{},
			test: func(t *testing.T, h http.Handler) {
				r := httptest.NewRequest(http.MethodGet, "http://foo.api/health", nil)
				rr := httptest.NewRecorder()
				h.ServeHTTP(rr, r)
				require.Equal(t, http.StatusOK, rr.Code)
				require.Equal(t, `{"status":"healthy"}`, rr.Body.String())
			},
		},
		{
			name: "use path but request does not adapt",
			cfg:  &static.Config{Api: static.Api{Path: "/foo"}},
			test: func(t *testing.T, h http.Handler) {
				r := httptest.NewRequest(http.MethodGet, "http://foo.api/health", nil)
				rr := httptest.NewRecorder()
				h.ServeHTTP(rr, r)
				require.Equal(t, http.StatusOK, rr.Code)
				require.Equal(t, `{"status":"healthy"}`, rr.Body.String())
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := api.New(runtime.New(tc.cfg, &dynamictest.Reader{}), tc.cfg.Api)
			h.RegisterHealthHandler("/health", health.New(static.Health{}))
			tc.test(t, h)
		})
	}
}

func TestHandler_CorsPreflight(t *testing.T) {
	newHandler := func(path string) http.Handler {
		return api.New(runtime.New(&static.Config{}, &dynamictest.Reader{}), static.Api{Dashboard: true, Path: path, Cors: static.Cors{Origins: []string{"*"}}})
	}

	testcases := []struct {
		name     string
		path     string
		method   string
		url      string
		validate func(t *testing.T, rr *httptest.ResponseRecorder)
	}{
		{
			name:   "OPTIONS on api path is answered with CORS headers",
			method: http.MethodOptions,
			url:    "http://foo.api/api/anything",
			validate: func(t *testing.T, rr *httptest.ResponseRecorder) {
				require.Equal(t, http.StatusNoContent, rr.Code)
				require.Equal(t, "*", rr.Header().Get("Access-Control-Allow-Origin"))
				require.Equal(t, "GET, POST, PUT, DELETE", rr.Header().Get("Access-Control-Allow-Methods"))
				require.Equal(t, "Content-Type", rr.Header().Get("Access-Control-Allow-Headers"))
				require.Empty(t, rr.Body.String())
			},
		},
		{
			name:   "OPTIONS below the configured path prefix",
			path:   "/mokapi",
			method: http.MethodOptions,
			url:    "http://foo.api/mokapi/api/services/http/validate",
			validate: func(t *testing.T, rr *httptest.ResponseRecorder) {
				require.Equal(t, http.StatusNoContent, rr.Code)
				require.Equal(t, "GET, POST, PUT, DELETE", rr.Header().Get("Access-Control-Allow-Methods"))
			},
		},
		{
			name:   "PUT on api path is still not allowed",
			method: http.MethodPut,
			url:    "http://foo.api/api/anything",
			validate: func(t *testing.T, rr *httptest.ResponseRecorder) {
				require.Equal(t, http.StatusMethodNotAllowed, rr.Code)
			},
		},
		{
			name:   "PUT on an HTTP service route is routed",
			method: http.MethodPut,
			url:    "http://foo.api/api/services/http/foo/override?method=get&path=/foo",
			validate: func(t *testing.T, rr *httptest.ResponseRecorder) {
				require.Equal(t, http.StatusNotFound, rr.Code)
			},
		},
		{
			name:   "DELETE on an HTTP service route is routed below the configured path prefix",
			path:   "/mokapi",
			method: http.MethodDelete,
			url:    "http://foo.api/mokapi/api/services/http/foo/override?method=get&path=/foo",
			validate: func(t *testing.T, rr *httptest.ResponseRecorder) {
				require.Equal(t, http.StatusNotFound, rr.Code)
			},
		},
		{
			name:   "DELETE on another api path is still not allowed",
			method: http.MethodDelete,
			url:    "http://foo.api/api/services/kafka/foo",
			validate: func(t *testing.T, rr *httptest.ResponseRecorder) {
				require.Equal(t, http.StatusMethodNotAllowed, rr.Code)
			},
		},
		{
			name:   "OPTIONS outside api path is still not allowed",
			method: http.MethodOptions,
			url:    "http://foo.api/dashboard",
			validate: func(t *testing.T, rr *httptest.ResponseRecorder) {
				require.Equal(t, http.StatusMethodNotAllowed, rr.Code)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			rr := httptest.NewRecorder()
			newHandler(tc.path).ServeHTTP(rr, httptest.NewRequest(tc.method, tc.url, nil))
			tc.validate(t, rr)
		})
	}
}
