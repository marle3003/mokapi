package openapi_test

import (
	"fmt"
	"io"
	"mokapi/providers/openapi"
	"mokapi/providers/openapi/openapitest"
	"mokapi/providers/openapi/schema/schematest"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/require"
)

// overrideConfig has GET /pets/{petId} with the responses 200, 404 and 5XX and
// POST /pets with 201 and default.
func overrideConfig() *openapi.Config {
	content := openapitest.WithContent("application/json", openapitest.WithSchema(schematest.New("string")))
	pets := openapitest.WithPath("/pets/{petId}", openapitest.WithOperation(http.MethodGet,
		openapitest.WithResponse(http.StatusOK, content),
		openapitest.WithResponse(http.StatusNotFound, content),
	))
	cfg := openapitest.NewConfig("3.0", openapitest.WithInfo("Petstore", "", ""), pets,
		openapitest.WithPath("/pets", openapitest.WithOperation(http.MethodPost,
			openapitest.WithResponse(http.StatusCreated, content),
		)))
	get, _ := cfg.Paths.Get("/pets/{petId}")
	get.Value.Get.Responses.Set("5XX", &openapi.ResponseRef{Value: openapitest.NewResponse(content)})
	post, _ := cfg.Paths.Get("/pets")
	post.Value.Post.Responses.Set("default", &openapi.ResponseRef{Value: openapitest.NewResponse(content)})
	return cfg
}

func TestOverrideRegistry(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T, r *openapi.OverrideRegistry)
	}{
		{
			name: "nothing set",
			test: func(t *testing.T, r *openapi.OverrideRegistry) {
				_, ok := r.Get("GET", "/pets/{petId}")
				require.False(t, ok)
			},
		},
		{
			name: "set stores the override and the time it was set",
			test: func(t *testing.T, r *openapi.OverrideRegistry) {
				before := time.Now()
				stored := r.Set("GET", "/pets/{petId}", openapi.Override{StatusCode: 503, Delay: 2 * time.Second})

				o, ok := r.Get("GET", "/pets/{petId}")
				require.True(t, ok)
				require.Equal(t, stored, o)
				require.Equal(t, 503, o.StatusCode)
				require.Equal(t, 2*time.Second, o.Delay)
				require.False(t, o.Since.Before(before))
			},
		},
		{
			name: "method is case-insensitive",
			test: func(t *testing.T, r *openapi.OverrideRegistry) {
				r.Set("get", "/pets/{petId}", openapi.Override{StatusCode: 503})

				_, ok := r.Get("GET", "/pets/{petId}")
				require.True(t, ok)
			},
		},
		{
			name: "override belongs to method and path",
			test: func(t *testing.T, r *openapi.OverrideRegistry) {
				r.Set("GET", "/pets/{petId}", openapi.Override{StatusCode: 503})

				_, ok := r.Get("POST", "/pets/{petId}")
				require.False(t, ok)
				_, ok = r.Get("GET", "/pets")
				require.False(t, ok)
			},
		},
		{
			name: "set replaces",
			test: func(t *testing.T, r *openapi.OverrideRegistry) {
				r.Set("GET", "/pets/{petId}", openapi.Override{StatusCode: 503})
				r.Set("GET", "/pets/{petId}", openapi.Override{Delay: time.Second})

				o, _ := r.Get("GET", "/pets/{petId}")
				require.Equal(t, 0, o.StatusCode)
				require.Equal(t, time.Second, o.Delay)
			},
		},
		{
			name: "remove",
			test: func(t *testing.T, r *openapi.OverrideRegistry) {
				r.Set("GET", "/pets/{petId}", openapi.Override{StatusCode: 503})
				r.Remove("GET", "/pets/{petId}")
				r.Remove("GET", "/pets/{petId}")

				_, ok := r.Get("GET", "/pets/{petId}")
				require.False(t, ok)
			},
		},
		{
			name: "nil registry has no overrides",
			test: func(t *testing.T, _ *openapi.OverrideRegistry) {
				var r *openapi.OverrideRegistry
				_, ok := r.Get("GET", "/pets/{petId}")
				require.False(t, ok)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			tc.test(t, openapi.NewOverrideRegistry())
		})
	}
}

func TestOverrideRegistry_Concurrent(t *testing.T) {
	r := openapi.NewOverrideRegistry()
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for range 200 {
				r.Set("GET", "/pets/{petId}", openapi.Override{StatusCode: 500 + i})
				r.Remove("GET", "/pets/{petId}")
			}
		}()
		go func() {
			defer wg.Done()
			for range 200 {
				r.Get("GET", "/pets/{petId}")
				r.RemoveUnlessIn("Petstore", overrideConfig())
			}
		}()
	}
	wg.Wait()
}

func TestValidateOverride(t *testing.T) {
	testcases := []struct {
		name     string
		method   string
		path     string
		override openapi.Override
		err      error
		message  string
	}{
		{name: "exact status", method: "GET", path: "/pets/{petId}", override: openapi.Override{StatusCode: 404}},
		{name: "method is case-insensitive", method: "get", path: "/pets/{petId}", override: openapi.Override{StatusCode: 404}},
		{name: "status in a range", method: "GET", path: "/pets/{petId}", override: openapi.Override{StatusCode: 503}},
		{name: "status falls back to default", method: "POST", path: "/pets", override: openapi.Override{StatusCode: 400}},
		{name: "delay only", method: "GET", path: "/pets/{petId}", override: openapi.Override{Delay: time.Second}},
		{name: "status and delay", method: "GET", path: "/pets/{petId}", override: openapi.Override{StatusCode: 404, Delay: time.Second}},
		{
			name: "status without definition", method: "GET", path: "/pets/{petId}", override: openapi.Override{StatusCode: 400},
			err: openapi.ErrInvalidOverride, message: "status code 400 is not defined for GET /pets/{petId}",
		},
		{
			name: "status below 100", method: "POST", path: "/pets", override: openapi.Override{StatusCode: 99},
			err: openapi.ErrInvalidOverride, message: "status code 99 must be between 100 and 599",
		},
		{
			name: "status above 599", method: "POST", path: "/pets", override: openapi.Override{StatusCode: 600},
			err: openapi.ErrInvalidOverride, message: "status code 600 must be between 100 and 599",
		},
		{
			name: "negative status", method: "POST", path: "/pets", override: openapi.Override{StatusCode: -1},
			err: openapi.ErrInvalidOverride, message: "status code -1 must be between 100 and 599",
		},
		{
			name: "negative delay", method: "GET", path: "/pets/{petId}", override: openapi.Override{Delay: -time.Millisecond},
			err: openapi.ErrInvalidOverride, message: "delay must not be negative",
		},
		{
			name: "empty override", method: "GET", path: "/pets/{petId}", override: openapi.Override{},
			err: openapi.ErrInvalidOverride, message: "override needs a status code or a delay",
		},
		{
			name: "unknown path", method: "GET", path: "/dogs", override: openapi.Override{StatusCode: 200},
			err: openapi.ErrOperationNotFound, message: "operation GET /dogs not found",
		},
		{
			name: "unknown method", method: "DELETE", path: "/pets/{petId}", override: openapi.Override{StatusCode: 200},
			err: openapi.ErrOperationNotFound, message: "operation DELETE /pets/{petId} not found",
		},
		{
			name: "concrete path is not a route", method: "GET", path: "/pets/7", override: openapi.Override{StatusCode: 200},
			err: openapi.ErrOperationNotFound, message: "operation GET /pets/7 not found",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			err := openapi.ValidateOverride(overrideConfig(), tc.method, tc.path, tc.override)

			if tc.err == nil {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, tc.err)
			require.EqualError(t, err, tc.message)
		})
	}
}

func TestOverrideRegistry_RemoveUnlessIn(t *testing.T) {
	// reloaded returns the config of the reload, changed by mutate
	reloaded := func(mutate func(cfg *openapi.Config)) *openapi.Config {
		cfg := overrideConfig()
		mutate(cfg)
		return cfg
	}

	testcases := []struct {
		name string
		cfg  *openapi.Config
		// kept is whether the override of GET /pets/{petId} with status 503 stays
		kept bool
		log  string
	}{
		{name: "operation and status stay", cfg: overrideConfig(), kept: true},
		{
			name: "operation is gone",
			cfg: reloaded(func(cfg *openapi.Config) {
				cfg.Paths.Del("/pets/{petId}")
			}),
			log: "override of GET /pets/{petId} in API 'Petstore' removed: operation no longer defined",
		},
		{
			name: "method is gone",
			cfg: reloaded(func(cfg *openapi.Config) {
				p, _ := cfg.Paths.Get("/pets/{petId}")
				p.Value.Get = nil
			}),
			log: "override of GET /pets/{petId} in API 'Petstore' removed: operation no longer defined",
		},
		{
			name: "status is gone",
			cfg: reloaded(func(cfg *openapi.Config) {
				p, _ := cfg.Paths.Get("/pets/{petId}")
				p.Value.Get.Responses.Del("5XX")
			}),
			log: "override of GET /pets/{petId} in API 'Petstore' removed: status 503 no longer defined",
		},
		{
			name: "API is gone",
			cfg:  nil,
			log:  "override of GET /pets/{petId} in API 'Petstore' removed: API no longer defined",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			logrus.SetOutput(io.Discard)
			hook := test.NewGlobal()
			r := openapi.NewOverrideRegistry()
			r.Set("GET", "/pets/{petId}", openapi.Override{StatusCode: 503})
			// a delay needs no status, so it stays as long as the operation does
			r.Set("POST", "/pets", openapi.Override{Delay: time.Second})

			r.RemoveUnlessIn("Petstore", tc.cfg)

			_, ok := r.Get("GET", "/pets/{petId}")
			require.Equal(t, tc.kept, ok)

			var messages []string
			for _, e := range hook.AllEntries() {
				messages = append(messages, e.Message)
			}
			if tc.log == "" {
				require.Empty(t, messages)
			} else {
				require.Contains(t, messages, tc.log)
			}
		})
	}

	t.Run("delay only stays while the operation exists", func(t *testing.T) {
		r := openapi.NewOverrideRegistry()
		r.Set("POST", "/pets", openapi.Override{Delay: time.Second})

		r.RemoveUnlessIn("Petstore", overrideConfig())
		_, ok := r.Get("POST", "/pets")
		require.True(t, ok)

		r.RemoveUnlessIn("Petstore", reloaded(func(cfg *openapi.Config) { cfg.Paths.Del("/pets") }))
		_, ok = r.Get("POST", "/pets")
		require.False(t, ok)
	})

	t.Run("one message per removed override", func(t *testing.T) {
		logrus.SetOutput(io.Discard)
		hook := test.NewGlobal()
		r := openapi.NewOverrideRegistry()
		r.Set("GET", "/pets/{petId}", openapi.Override{StatusCode: 503})
		r.Set("POST", "/pets", openapi.Override{StatusCode: 201})

		r.RemoveUnlessIn("Petstore", nil)

		require.Len(t, hook.AllEntries(), 2, fmt.Sprint(hook.AllEntries()))
		require.Equal(t, logrus.InfoLevel, hook.AllEntries()[0].Level)
	})
}
