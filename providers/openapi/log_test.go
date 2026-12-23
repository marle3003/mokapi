package openapi_test

import (
	"context"
	"encoding/json"
	"mokapi/providers/openapi"
	"mokapi/providers/openapi/openapitest"
	"mokapi/runtime/events"
	"net/http/httptest"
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
	}
	close(stop)
	wg.Wait()
}
