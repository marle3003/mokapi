package openapi_test

import (
	"context"
	"encoding/json"
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"mokapi/providers/openapi"
	"mokapi/providers/openapi/openapitest"
	"mokapi/providers/openapi/schema/schematest"
	"mokapi/runtime/events"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLog(t *testing.T) {
	testcases := []struct {
		name string
		test func(*testing.T)
	}{
		{
			name: "accept header parameter",
			test: func(t *testing.T) {
				r := httptest.NewRequest("get", "http://localhost/foo", nil)
				r.Header.Set("accept", "application/json")

				r = r.WithContext(openapi.NewContext(context.Background(), &openapi.RequestParameters{}))

				ctx, err := openapi.NewLogEventContext(r, false, events.NewTraits())
				require.NoError(t, err)
				require.NotNil(t, ctx)

				log, ok := openapi.LogEventFromContext(ctx)
				require.True(t, ok)
				require.NotNil(t, log)
				require.Len(t, log.Request.Parameters, 1)
				require.Equal(t, "Accept", log.Request.Parameters[0].Name)
				require.Equal(t, "header", log.Request.Parameters[0].Type)
				require.Equal(t, "application/json", *log.Request.Parameters[0].Raw)
				require.Equal(t, "", log.Request.Parameters[0].Value)
			},
		},
		{
			name: "parameter defined in spec",
			test: func(t *testing.T) {
				r := httptest.NewRequest("get", "http://localhost/foo", nil)
				r.Header.Set("Foo", "bar")

				params := &openapi.RequestParameters{Header: map[string]openapi.RequestParameterValue{}}
				v := "bar"
				params.Header["Foo"] = openapi.RequestParameterValue{
					Value: v,
					Raw:   &v,
				}
				r = r.WithContext(openapi.NewContext(context.Background(), params))

				ctx, err := openapi.NewLogEventContext(r, false, events.NewTraits())
				require.NoError(t, err)
				require.NotNil(t, ctx)

				log, ok := openapi.LogEventFromContext(ctx)
				require.True(t, ok)
				require.NotNil(t, log)
				require.Len(t, log.Request.Parameters, 1)
				require.Equal(t, "Foo", log.Request.Parameters[0].Name)
				require.Equal(t, "header", log.Request.Parameters[0].Type)
				require.Equal(t, "bar", *log.Request.Parameters[0].Raw)
				require.Equal(t, `"bar"`, log.Request.Parameters[0].Value)
			},
		},
		{
			name: "parameter defined in spec case insensitive",
			test: func(t *testing.T) {
				r := httptest.NewRequest("get", "http://localhost/foo", nil)
				r.Header.Set("Foo", "bar")

				params := &openapi.RequestParameters{Header: map[string]openapi.RequestParameterValue{}}
				v := "bar"
				params.Header["foo"] = openapi.RequestParameterValue{
					Value: v,
					Raw:   &v,
				}
				r = r.WithContext(openapi.NewContext(context.Background(), params))

				ctx, err := openapi.NewLogEventContext(r, false, events.NewTraits())
				require.NoError(t, err)
				require.NotNil(t, ctx)

				log, ok := openapi.LogEventFromContext(ctx)
				require.True(t, ok)
				require.NotNil(t, log)
				require.Len(t, log.Request.Parameters, 1)
				// header parameter name is lower case because name is used from specification
				require.Equal(t, "foo", log.Request.Parameters[0].Name)
				require.Equal(t, "header", log.Request.Parameters[0].Type)
				require.Equal(t, "bar", *log.Request.Parameters[0].Raw)
				require.Equal(t, `"bar"`, log.Request.Parameters[0].Value)
			},
		},
		{
			name: "incoming request has no script and error",
			test: func(t *testing.T) {
				r := httptest.NewRequest("get", "http://localhost/foo", nil)

				ctx, err := openapi.NewLogEventContext(r, false, events.NewTraits())
				require.NoError(t, err)
				log, _ := openapi.LogEventFromContext(ctx)

				b, err := json.Marshal(log)
				require.NoError(t, err)
				var m map[string]any
				require.NoError(t, json.Unmarshal(b, &m))
				require.NotContains(t, m, "script")
				require.NotContains(t, m, "error")
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tc.test(t)
		})
	}
}

// openFeedLog opens a feed and returns it together with its HTTP log from the event store.
func openFeedLog(t *testing.T) (*openapitest.Feed, *openapi.HttpLog) {
	t.Helper()
	sm := newStreamStoreManager(&index{}, 1000)
	feed := openapitest.OpenFeed(t, sm)
	logs := requestEvents(sm)
	require.Len(t, logs, 1)
	return feed, logs[0].Data.(*openapi.HttpLog)
}

func TestHttpLog_Snapshot(t *testing.T) {
	t.Run("is not changed by events that are sent later", func(t *testing.T) {
		feed, l := openFeedLog(t)
		feed.Send("one")

		snapshot := l.Snapshot()
		feed.Send("two")

		require.Equal(t, 1, snapshot.Response.EventCount)
		require.Equal(t, 2, l.Snapshot().Response.EventCount)
	})

	t.Run("can be changed without changing the log", func(t *testing.T) {
		feed, l := openFeedLog(t)
		feed.Send("one")

		snapshot := l.Snapshot()
		snapshot.Response.EventCount = 0
		snapshot.Response.Headers["X-Foo"] = "bar"

		require.Equal(t, 1, l.Snapshot().Response.EventCount)
		require.NotContains(t, l.Snapshot().Response.Headers, "X-Foo")
	})
}

func TestHttpLog_OverrideJson(t *testing.T) {
	t.Run("a log without override has no override field", func(t *testing.T) {
		b, err := json.Marshal(&openapi.HttpLog{})
		require.NoError(t, err)
		require.NotContains(t, string(b), `"override"`)
	})

	t.Run("status code and delay in milliseconds", func(t *testing.T) {
		b, err := json.Marshal(&openapi.HttpLog{Override: &openapi.HttpOverrideLog{StatusCode: 503, Delay: 2000}})
		require.NoError(t, err)
		require.Contains(t, string(b), `"override":{"statusCode":503,"delay":2000}`)
	})

	t.Run("skipped override", func(t *testing.T) {
		b, err := json.Marshal(&openapi.HttpLog{Override: &openapi.HttpOverrideLog{StatusCode: 503, Skipped: "stream"}})
		require.NoError(t, err)
		require.Contains(t, string(b), `"override":{"statusCode":503,"skipped":"stream"}`)
	})

	t.Run("snapshot is a copy", func(t *testing.T) {
		l := &openapi.HttpLog{Override: &openapi.HttpOverrideLog{StatusCode: 503}}

		snapshot := l.Snapshot()
		snapshot.Override.StatusCode = 404

		require.Equal(t, 503, l.Override.StatusCode)
		require.Equal(t, 404, snapshot.Override.StatusCode)
	})
}

func TestHttpLog_TraceJson(t *testing.T) {
	t.Run("a log without trace has no trace field", func(t *testing.T) {
		b, err := json.Marshal(&openapi.HttpLog{})
		require.NoError(t, err)
		require.NotContains(t, string(b), `"trace"`)
	})

	t.Run("steps are written with their kind", func(t *testing.T) {
		l := &openapi.HttpLog{Trace: []openapi.TraceStep{
			{Kind: openapi.TraceOperation, Method: "GET", Path: "/pets/{petId}"},
		}}
		b, err := json.Marshal(l)
		require.NoError(t, err)
		require.Contains(t, string(b), `"trace":[{"kind":"operation","method":"GET","path":"/pets/{petId}"}]`)
	})
}

func TestHttpLog_Failure(t *testing.T) {
	response := func(status int) *openapi.HttpResponseLog {
		return &openapi.HttpResponseLog{StatusCode: status}
	}
	failedHandler := []*common.Action{{}, {Error: &common.Error{Message: "TypeError: x is undefined"}}}

	testcases := []struct {
		name     string
		log      *openapi.HttpLog
		expected *events.Failure
	}{
		{
			name: "a response without error is no failure, whatever its status",
			log:  &openapi.HttpLog{Response: response(http.StatusInternalServerError)},
		},
		{
			name:     "a request Mokapi rejected has the status sent and its error",
			log:      &openapi.HttpLog{Response: response(http.StatusNotFound), Error: "no matching endpoint found"},
			expected: &events.Failure{Status: "404 Not Found", Reason: "no matching endpoint found"},
		},
		{
			name:     "a request without response was not delivered",
			log:      &openapi.HttpLog{Error: "connection refused"},
			expected: &events.Failure{Status: "Not delivered", Reason: "connection refused"},
		},
		{
			name:     "a status without text",
			log:      &openapi.HttpLog{Response: response(599), Error: "no response for '599' specified"},
			expected: &events.Failure{Status: "599", Reason: "no response for '599' specified"},
		},
		{
			name:     "a failed event handler",
			log:      &openapi.HttpLog{Response: response(http.StatusOK), Actions: failedHandler},
			expected: &events.Failure{Status: "Script error", Reason: "TypeError: x is undefined"},
		},
		{
			name:     "the error of Mokapi wins over the error of a handler",
			log:      &openapi.HttpLog{Response: response(http.StatusInternalServerError), Actions: failedHandler, Error: "marshalling failed"},
			expected: &events.Failure{Status: "500 Internal Server Error", Reason: "marshalling failed"},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.expected, tc.log.Failure())
			require.Equal(t, tc.expected, tc.log.Snapshot().Failure(), "snapshot")
		})
	}
}

func TestHandler_Log_Failure(t *testing.T) {
	jsonResponse := func(status int) openapitest.OperationOptions {
		return openapitest.WithResponse(status, openapitest.WithContent("application/json",
			openapitest.WithSchema(schematest.New("string"))))
	}
	get := func() *http.Request {
		return httptest.NewRequest(http.MethodGet, "http://localhost/pets/1", nil)
	}
	setStatus := func(status int) common.HttpEventEmitter {
		return enginetest.HttpEventHandlerFunc(func(_ *common.HttpEventRequest, response *common.HttpEventResponse) []*common.Action {
			response.StatusCode = status
			return nil
		})
	}
	serve := func(t *testing.T, cfg *openapi.Config, r *http.Request, emitter common.HttpEventEmitter) *events.Failure {
		t.Helper()
		sm := &events.StoreManager{}
		sm.SetStore(10, events.NewTraits().WithNamespace("http"))
		require.Nil(t, openapi.NewHandler(cfg, emitter, sm).ServeHTTP(httptest.NewRecorder(), r))
		logs := sm.GetEvents(events.NewTraits())
		require.Len(t, logs, 1)
		return logs[0].Data.(*openapi.HttpLog).Failure()
	}

	t.Run("404 and 500 that a script returns are no failure", func(t *testing.T) {
		for _, status := range []int{http.StatusNotFound, http.StatusInternalServerError} {
			cfg := petConfig(jsonResponse(http.StatusOK), jsonResponse(status))

			require.Nil(t, serve(t, cfg, get(), setStatus(status)))
		}
	})

	t.Run("a status that the specification does not define", func(t *testing.T) {
		f := serve(t, petConfig(jsonResponse(http.StatusOK)), get(), setStatus(http.StatusTeapot))

		require.Equal(t, "500 Internal Server Error", f.Status)
		require.Contains(t, f.Reason, "no configuration was found for HTTP status code 418")
	})

	t.Run("an invalid request body", func(t *testing.T) {
		cfg := openapitest.NewConfig("3.0", openapitest.WithInfo("Pets", "", ""),
			openapitest.WithPath("/pets", openapitest.WithOperation(http.MethodPost,
				openapitest.WithRequestBody("", true, openapitest.WithRequestContent("application/json",
					openapitest.WithSchema(schematest.New("integer")))),
				jsonResponse(http.StatusOK))))
		r := httptest.NewRequest(http.MethodPost, "http://localhost/pets", strings.NewReader(`"foo"`))
		r.Header.Set("Content-Type", "application/json")

		f := serve(t, cfg, r, enginetest.HttpEventHandlerFunc(nil))

		require.Equal(t, "500 Internal Server Error", f.Status)
		require.Contains(t, f.Reason, "invalid type")
	})

	t.Run("a failed event handler although the client gets a normal response", func(t *testing.T) {
		emitter := enginetest.HttpEventHandlerFunc(func(_ *common.HttpEventRequest, _ *common.HttpEventResponse) []*common.Action {
			return []*common.Action{{Error: &common.Error{Message: "boom"}}}
		})

		f := serve(t, petConfig(jsonResponse(http.StatusOK)), get(), emitter)

		require.Equal(t, &events.Failure{Status: "Script error", Reason: "boom"}, f)
	})
}

// A feed writes to its log after the log was published, readers must not race with it.
func TestHttpLog_ReadWhileFeedWrites(t *testing.T) {
	feed, l := openFeedLog(t)

	// the feed keeps writing until the reader is done
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
				feed.Send("item")
			}
		}
	}()

	seen := 0
	for i := 0; i < 200; i++ {
		snapshot := l.Snapshot()
		require.GreaterOrEqual(t, snapshot.Response.EventCount, seen)
		seen = snapshot.Response.EventCount
		_, err := json.Marshal(snapshot)
		require.NoError(t, err)
		l.IndexFields()
		require.Nil(t, l.Failure())
	}
	close(stop)
	wg.Wait()
}

// The search finds a request by the errors of its handlers, also if the client got a normal response.
func TestHttpLog_IndexFields_ScriptError(t *testing.T) {
	failed := func(message string) *common.Action { return &common.Action{Error: &common.Error{Message: message}} }

	testcases := []struct {
		name     string
		actions  []*common.Action
		expected any
	}{
		{name: "no handler", actions: nil, expected: nil},
		{name: "handlers without error", actions: []*common.Action{{}, {}}, expected: nil},
		{name: "one error", actions: []*common.Action{{}, failed("TypeError: x is undefined")}, expected: "TypeError: x is undefined"},
		{
			name:     "the errors of all handlers",
			actions:  []*common.Action{failed("first handler failed"), {}, failed("second handler failed")},
			expected: "first handler failed\nsecond handler failed",
		},
		{
			name:     "a long error is cut",
			actions:  []*common.Action{failed(strings.Repeat("a", events.MaxIndexTextSize+10))},
			expected: strings.Repeat("a", events.MaxIndexTextSize),
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			l := &openapi.HttpLog{Response: &openapi.HttpResponseLog{StatusCode: http.StatusOK}, Actions: tc.actions}

			fields := l.IndexFields()

			if tc.expected == nil {
				require.NotContains(t, fields, "scriptError")
			} else {
				require.Equal(t, tc.expected, fields["scriptError"])
			}
		})
	}
}

func TestHttpLog_ValidationErrors(t *testing.T) {
	path := "/a"
	l := &openapi.HttpLog{Validation: events.Validation{
		ValidationErrors:     []events.ValidationError{{Location: "request.body", Path: &path, Keyword: "type", Message: "no"}},
		ValidationErrorCount: 21,
	}}

	require.Equal(t, l.Validation, l.Snapshot().Validation)
	require.Equal(t, 12+2+4+2, l.Size())
	b, err := json.Marshal(l)
	require.NoError(t, err)
	require.Contains(t, string(b), `"validationErrors":[{"location":"request.body","path":"/a","keyword":"type","message":"no"}],"validationErrorCount":21`)
}
