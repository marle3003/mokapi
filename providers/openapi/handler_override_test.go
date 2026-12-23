package openapi_test

import (
	"context"
	"io"
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"mokapi/providers/openapi"
	"mokapi/providers/openapi/openapitest"
	"mokapi/providers/openapi/schema/schematest"
	"mokapi/runtime/events"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

// overrideHandlerConfig has GET /pets with the responses 200, 404 and 503, each with an example
// and its own header, and a required query parameter on GET /dogs.
func overrideHandlerConfig() *openapi.Config {
	response := func(status int, example string, header string) openapitest.OperationOptions {
		return openapitest.WithResponse(status,
			openapitest.WithResponseHeader(header, "", schematest.New("string", schematest.WithEnum([]any{example}))),
			openapitest.WithContent("application/json",
				openapitest.WithSchema(schematest.New("string")),
				openapitest.WithExampleValue(example)))
	}
	return openapitest.NewConfig("3.0", openapitest.WithInfo("Pets", "", ""),
		openapitest.WithPath("/pets", openapitest.WithOperation(http.MethodGet,
			response(http.StatusOK, "ok", "X-Ok"),
			response(http.StatusNotFound, "not found", "X-Missing"),
			response(http.StatusServiceUnavailable, "unavailable", "X-Down"),
		)),
		openapitest.WithPath("/dogs", openapitest.WithOperation(http.MethodGet,
			openapitest.WithQueryParam("name", true, openapitest.WithParamSchema(schematest.New("string"))),
			response(http.StatusOK, "ok", "X-Ok"),
			response(http.StatusServiceUnavailable, "unavailable", "X-Down"),
		)),
	)
}

// overrideServer serves requests of overrideHandlerConfig with a handler that runs the given function.
type overrideServer struct {
	config    *openapi.Config
	overrides *openapi.OverrideRegistry
	handler   func(res *common.HttpEventResponse)
	sm        *events.StoreManager
	ran       int
	// err is the error ServeHTTP returned for the last request, the caller writes it
	err *openapi.HttpError
}

func newOverrideServer(handler func(res *common.HttpEventResponse)) *overrideServer {
	sm := &events.StoreManager{}
	sm.SetStore(10, events.NewTraits().WithNamespace("http"))
	return &overrideServer{
		config:    overrideHandlerConfig(),
		overrides: openapi.NewOverrideRegistry(),
		handler:   handler,
		sm:        sm,
	}
}

func (s *overrideServer) serve(t *testing.T, ctx context.Context, target string) (*httptest.ResponseRecorder, *openapi.HttpLog) {
	t.Helper()
	logrus.SetOutput(io.Discard)
	h := openapi.NewHandler(s.config, enginetest.HttpEventHandlerFunc(func(_ *common.HttpEventRequest, res *common.HttpEventResponse) []*common.Action {
		s.ran++
		if s.handler != nil {
			s.handler(res)
		}
		return nil
	}), s.sm, openapi.WithOverrides(s.overrides))

	ctx = context.WithValue(ctx, "time", time.Now())
	rr := httptest.NewRecorder()
	s.err = h.ServeHTTP(rr, httptest.NewRequest("GET", target, nil).WithContext(ctx))

	logs := s.sm.GetEvents(events.NewTraits().WithNamespace("http"))
	if len(logs) == 0 {
		return rr, nil
	}
	return rr, logs[0].Data.(*openapi.HttpLog)
}

func TestHandler_Override(t *testing.T) {
	t.Run("status of the specification replaces what the handler set", func(t *testing.T) {
		s := newOverrideServer(func(res *common.HttpEventResponse) {
			res.StatusCode = http.StatusNotFound
			res.Data = "not found"
		})
		s.overrides.Set("GET", "/pets", openapi.Override{StatusCode: http.StatusServiceUnavailable})

		rr, l := s.serve(t, context.Background(), "http://localhost/pets")

		require.Equal(t, http.StatusServiceUnavailable, rr.Code)
		require.Equal(t, `"unavailable"`, rr.Body.String())
		require.Equal(t, "application/json", rr.Header().Get("Content-Type"))
		require.Equal(t, "unavailable", rr.Header().Get("X-Down"))
		require.Empty(t, rr.Header().Get("X-Missing"))
		require.Equal(t, 1, s.ran, "the handlers still run")
		require.Equal(t, http.StatusServiceUnavailable, l.Response.StatusCode)
		require.Equal(t, `"unavailable"`, l.Response.Body)
	})

	t.Run("response has no marker", func(t *testing.T) {
		s := newOverrideServer(nil)
		s.overrides.Set("GET", "/pets", openapi.Override{StatusCode: http.StatusServiceUnavailable})

		rr, _ := s.serve(t, context.Background(), "http://localhost/pets")

		var names []string
		for k := range rr.Header() {
			names = append(names, k)
		}
		slices.Sort(names)
		require.Equal(t, []string{"Content-Type", "X-Down"}, names)
	})

	t.Run("override applies after stopPropagation", func(t *testing.T) {
		s := newOverrideServer(func(res *common.HttpEventResponse) {
			res.StopPropagation = true
			res.StatusCode = http.StatusNotFound
		})
		s.overrides.Set("GET", "/pets", openapi.Override{StatusCode: http.StatusServiceUnavailable})

		rr, _ := s.serve(t, context.Background(), "http://localhost/pets")

		require.Equal(t, http.StatusServiceUnavailable, rr.Code)
	})

	t.Run("body of the handler is replaced", func(t *testing.T) {
		s := newOverrideServer(func(res *common.HttpEventResponse) {
			res.Body = "set by the handler"
		})
		s.overrides.Set("GET", "/pets", openapi.Override{StatusCode: http.StatusServiceUnavailable})

		rr, _ := s.serve(t, context.Background(), "http://localhost/pets")

		require.Equal(t, `"unavailable"`, rr.Body.String())
	})

	t.Run("event of the request says what the override did", func(t *testing.T) {
		s := newOverrideServer(nil)
		s.overrides.Set("GET", "/pets", openapi.Override{StatusCode: http.StatusServiceUnavailable, Delay: 20 * time.Millisecond})

		_, l := s.serve(t, context.Background(), "http://localhost/pets")

		require.Equal(t, &openapi.HttpOverrideLog{StatusCode: http.StatusServiceUnavailable, Delay: 20}, l.Override)
	})

	t.Run("delay only keeps the response of the handlers", func(t *testing.T) {
		s := newOverrideServer(func(res *common.HttpEventResponse) {
			res.StatusCode = http.StatusNotFound
			res.Data = "not found"
		})
		s.overrides.Set("GET", "/pets", openapi.Override{Delay: 100 * time.Millisecond})

		start := time.Now()
		rr, l := s.serve(t, context.Background(), "http://localhost/pets")

		require.GreaterOrEqual(t, time.Since(start), 100*time.Millisecond)
		require.Equal(t, http.StatusNotFound, rr.Code)
		require.Equal(t, `"not found"`, rr.Body.String())
		require.GreaterOrEqual(t, l.Duration, int64(100), "the delay counts toward the duration")
		require.Equal(t, &openapi.HttpOverrideLog{Delay: 100}, l.Override)
	})

	t.Run("request that is cancelled during the delay writes nothing", func(t *testing.T) {
		s := newOverrideServer(nil)
		s.overrides.Set("GET", "/pets", openapi.Override{StatusCode: http.StatusServiceUnavailable, Delay: time.Minute})
		ctx, cancel := context.WithCancel(context.Background())
		time.AfterFunc(20*time.Millisecond, cancel)

		start := time.Now()
		rr, _ := s.serve(t, ctx, "http://localhost/pets")

		require.Less(t, time.Since(start), 10*time.Second)
		require.Empty(t, rr.Body.String())
		require.Empty(t, rr.Header())
	})

	t.Run("status that is not defined fails the request", func(t *testing.T) {
		s := newOverrideServer(nil)
		s.overrides.Set("GET", "/pets", openapi.Override{StatusCode: http.StatusTeapot})

		rr, l := s.serve(t, context.Background(), "http://localhost/pets")

		require.Equal(t, http.StatusInternalServerError, rr.Code)
		require.Contains(t, rr.Body.String(), "no configuration was found for HTTP status code 418")
		require.Nil(t, l.Override)
		last := l.Trace[len(l.Trace)-1]
		require.Equal(t, openapi.TraceResponse, last.Kind)
		require.Contains(t, last.Error, "418")
	})

	t.Run("request with invalid parameters keeps its error", func(t *testing.T) {
		s := newOverrideServer(nil)
		s.overrides.Set("GET", "/dogs", openapi.Override{StatusCode: http.StatusServiceUnavailable})

		_, l := s.serve(t, context.Background(), "http://localhost/dogs")

		require.NotNil(t, s.err)
		require.Equal(t, http.StatusInternalServerError, s.err.StatusCode)
		require.Contains(t, s.err.Error(), "name")
		require.Zero(t, s.ran)
		if l != nil {
			require.Nil(t, l.Override)
		}
	})

	t.Run("override of another operation does not apply", func(t *testing.T) {
		s := newOverrideServer(nil)
		s.overrides.Set("GET", "/dogs", openapi.Override{StatusCode: http.StatusServiceUnavailable})
		s.overrides.Set("POST", "/pets", openapi.Override{StatusCode: http.StatusServiceUnavailable})

		rr, l := s.serve(t, context.Background(), "http://localhost/pets")

		require.Equal(t, http.StatusOK, rr.Code)
		require.Nil(t, l.Override)
	})

	t.Run("without registry and without override the response is as before", func(t *testing.T) {
		logrus.SetOutput(io.Discard)
		h := openapi.NewHandler(overrideHandlerConfig(), enginetest.NewEngine(), &events.StoreManager{})
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, httptest.NewRequest("GET", "http://localhost/pets", nil))
		require.Equal(t, http.StatusOK, rr.Code)

		s := newOverrideServer(nil)
		rr, l := s.serve(t, context.Background(), "http://localhost/pets")
		require.Equal(t, http.StatusOK, rr.Code)
		require.Nil(t, l.Override)
	})
}

func TestHandler_Override_Stream(t *testing.T) {
	config := func() *openapi.Config {
		return streamConfig("3.2", "text/event-stream",
			openapitest.WithItemSchema(eventSchema()),
			examples(map[string]any{"data": "generated"}),
		)
	}
	overrides := func() *openapi.OverrideRegistry {
		o := openapi.NewOverrideRegistry()
		o.Set("GET", "/chat", openapi.Override{StatusCode: http.StatusCreated, Delay: 50 * time.Millisecond})
		return o
	}

	t.Run("stream of a handler is not overridden", func(t *testing.T) {
		rec := newStreamRecorder()
		sm := newStreamStoreManager(&index{}, 10)
		h := openapi.NewHandler(config(), enginetest.HttpEventHandlerFunc(func(_ *common.HttpEventRequest, res *common.HttpEventResponse) []*common.Action {
			s, err := res.Stream(common.HttpStreamOptions{})
			require.NoError(t, err)
			require.NoError(t, s.Send(map[string]any{"data": "one"}))
			return nil
		}), sm, openapi.WithOverrides(overrides()))
		ctx := context.WithValue(context.Background(), "time", time.Now())

		start := time.Now()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "http://localhost/chat", nil).WithContext(ctx))

		require.Less(t, time.Since(start), 50*time.Millisecond, "the delay is skipped")
		require.Equal(t, http.StatusOK, rec.status)
		l := requestEvents(sm)[0].Data.(*openapi.HttpLog)
		require.Equal(t, &openapi.HttpOverrideLog{StatusCode: http.StatusCreated, Delay: 50, Skipped: "stream"}, l.Override)
	})

	t.Run("feed is not overridden", func(t *testing.T) {
		f := feedTest{
			config:    config(),
			registry:  openapi.NewFeedRegistry(),
			overrides: overrides(),
			handler: func(res *common.HttpEventResponse) []*common.Action {
				_, err := res.Stream(common.HttpStreamOptions{KeepOpen: true})
				require.NoError(t, err)
				return nil
			},
		}.open(t)
		defer f.cancel()

		require.Equal(t, &openapi.HttpOverrideLog{StatusCode: http.StatusCreated, Delay: 50, Skipped: "stream"}, f.openLog(t).Snapshot().Override)
		require.Equal(t, http.StatusOK, f.rec.status)
	})

	t.Run("stream generated by Mokapi is overridden", func(t *testing.T) {
		rec := newStreamRecorder()
		sm := newStreamStoreManager(&index{}, 10)
		h := openapi.NewHandler(config(), enginetest.NewEngine(), sm, openapi.WithOverrides(overrides()))
		ctx := context.WithValue(context.Background(), "time", time.Now())

		h.ServeHTTP(rec, httptest.NewRequest("GET", "http://localhost/chat", nil).WithContext(ctx))

		require.Equal(t, http.StatusCreated, rec.status)
		l := requestEvents(sm)[0].Data.(*openapi.HttpLog)
		require.Equal(t, &openapi.HttpOverrideLog{StatusCode: http.StatusCreated, Delay: 50}, l.Override)
	})
}
