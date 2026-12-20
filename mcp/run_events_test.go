package mcp_test

import (
	"context"
	"mokapi/mcp"
	"mokapi/providers/asyncapi3/kafka/store"
	"mokapi/providers/openapi"
	"mokapi/providers/openapi/openapitest"
	"mokapi/runtime"
	"mokapi/runtime/events"
	"mokapi/runtime/runtimetest"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEvents(t *testing.T) {
	testcases := []struct {
		name string
		app  *runtime.App
		code string
		test func(t *testing.T, result any, err error)
	}{
		{
			name: "without params should not error",
			code: "mokapi.getEvents()",
			app: runtimetest.NewApp(
				runtimetest.WithEvent(events.NewTraits().WithNamespace("http"), &openapi.HttpLog{
					Api:  "API",
					Path: "/foo",
					Request: &openapi.HttpRequestLog{
						Method: "GET",
					},
					Response: &openapi.HttpResponseLog{
						StatusCode: 200,
					},
				}),
			),
			test: func(t *testing.T, result any, err error) {
				require.NoError(t, err)
				require.IsType(t, []any{}, result)
				evts := result.([]any)
				require.Len(t, evts, 1)
				require.IsType(t, &mcp.HttpEvent{}, evts[0])
				evt := evts[0].(*mcp.HttpEvent)
				require.NotEmpty(t, evt.Id)
				require.Equal(t, "http", evt.Type)
				require.NotNil(t, evt.Time)
				require.Equal(t, "API", evt.Api)
				require.Equal(t, "/foo", evt.Path)
				require.Equal(t, "GET", evt.Method)
				require.Equal(t, 200, evt.StatusCode)
			},
		},
		{
			name: "filter by API type http",
			code: "mokapi.getEvents({ type: 'http' })",
			app: runtimetest.NewApp(
				runtimetest.WithEvent(events.NewTraits().WithNamespace("kafka"), &store.KafkaMessageLog{}),
				runtimetest.WithEvent(events.NewTraits().WithNamespace("http"), &openapi.HttpLog{}),
			),
			test: func(t *testing.T, result any, err error) {
				require.NoError(t, err)
				require.IsType(t, []any{}, result)
				evts := result.([]any)
				require.Len(t, evts, 1)
				evt := evts[0].(*mcp.HttpEvent)
				require.Equal(t, "http", evt.Type)
			},
		},
		{
			name: "filter by API type kafka",
			code: "mokapi.getEvents({ type: 'kafka' })",
			app: runtimetest.NewApp(
				runtimetest.WithEvent(events.NewTraits().WithNamespace("kafka").With("topic", "foo"), &store.KafkaMessageLog{
					Offset:    1234,
					Key:       &store.LogValue{Value: "key"},
					Message:   &store.LogValue{Value: "message"},
					Partition: 8,
					Api:       "cluster",
				}),
				runtimetest.WithEvent(events.NewTraits().WithNamespace("http"), &openapi.HttpLog{}),
			),
			test: func(t *testing.T, result any, err error) {
				require.NoError(t, err)
				require.IsType(t, []any{}, result)
				evts := result.([]any)
				require.Len(t, evts, 1)
				evt := evts[0].(*mcp.KafkaEvent)
				require.NotEmpty(t, evt.Id)
				require.Equal(t, "kafka", evt.Type)
				require.NotNil(t, evt.Time)
				require.Equal(t, "cluster", evt.Api)
				require.Equal(t, "foo", evt.Topic)
				require.Equal(t, 8, evt.Partition)
				require.Equal(t, int64(1234), evt.Offset)
				require.Equal(t, "key", evt.Key)
				require.Equal(t, "message", evt.Message)
			},
		},
		{
			name: "filter by API name",
			code: "mokapi.getEvents({ name: 'bar' })",
			app: runtimetest.NewApp(
				runtimetest.WithEvent(events.NewTraits().WithNamespace("http").WithName("foo"), &openapi.HttpLog{Api: "foo"}),
				runtimetest.WithEvent(events.NewTraits().WithNamespace("http").WithName("bar"), &openapi.HttpLog{Api: "bar"}),
			),
			test: func(t *testing.T, result any, err error) {
				require.NoError(t, err)
				require.IsType(t, []any{}, result)
				evts := result.([]any)
				require.Len(t, evts, 1)
				require.Equal(t, "bar", evts[0].(*mcp.HttpEvent).Api)
			},
		},
		{
			name: "filter by path",
			code: "mokapi.getEvents({ path: '/pets' })",
			app: runtimetest.NewApp(
				runtimetest.WithEvent(events.NewTraits().WithNamespace("http").With("path", "/users"), &openapi.HttpLog{Api: "foo"}),
				runtimetest.WithEvent(events.NewTraits().WithNamespace("http").With("path", "/pets"), &openapi.HttpLog{Api: "bar"}),
			),
			test: func(t *testing.T, result any, err error) {
				require.NoError(t, err)
				require.IsType(t, []any{}, result)
				evts := result.([]any)
				require.Len(t, evts, 1)
				require.Equal(t, "bar", evts[0].(*mcp.HttpEvent).Api)
			},
		},
		{
			name: "filter by method",
			code: "mokapi.getEvents({ method: 'post' })",
			app: runtimetest.NewApp(
				runtimetest.WithEvent(events.NewTraits().WithNamespace("http").With("method", "GET"), &openapi.HttpLog{Api: "foo"}),
				runtimetest.WithEvent(events.NewTraits().WithNamespace("http").With("method", "POST"), &openapi.HttpLog{Api: "bar"}),
			),
			test: func(t *testing.T, result any, err error) {
				require.NoError(t, err)
				evts := result.([]any)
				require.Len(t, evts, 1)
				require.Equal(t, "bar", evts[0].(*mcp.HttpEvent).Api)
			},
		},
		{
			name: "get specific event",
			code: "mokapi.getEvent(mokapi.getEvents({ method: 'GET' })[0].id)",
			app: runtimetest.NewApp(
				runtimetest.WithEvent(events.NewTraits().WithNamespace("http").With("method", "GET"), &openapi.HttpLog{Api: "foo"}),
			),
			test: func(t *testing.T, result any, err error) {
				require.NoError(t, err)
				require.IsType(t, &mcp.HttpEvent{}, result)
				evt := result.(*mcp.HttpEvent)
				require.Equal(t, "foo", evt.Api)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			s := mcp.NewService(tc.app)

			r, err := s.GetRunResponse(
				context.Background(),
				mcp.RunInput{Code: tc.code},
			)

			tc.test(t, r.Result, err)
		})
	}
}

func TestEvents_StreamedResponse(t *testing.T) {
	newApp := func() *runtime.App {
		return runtimetest.NewApp(
			runtimetest.WithEvent(events.NewTraits().WithNamespace("http").With("method", "GET"), &openapi.HttpLog{
				Api:     "API",
				Request: &openapi.HttpRequestLog{Method: "GET"},
				Response: &openapi.HttpResponseLog{
					StatusCode: 200,
					Headers:    map[string]string{"Content-Type": "text/event-stream"},
					Body:       "data: foo\n\n",
					Size:       11,
					Events:     []openapi.HttpStreamEvent{{Offset: 1, Data: "foo"}},
				},
			}),
		)
	}
	run := func(t *testing.T, app *runtime.App, code string) any {
		r, err := mcp.NewService(app).GetRunResponse(context.Background(), mcp.RunInput{Code: code})
		require.NoError(t, err)
		return r.Result
	}

	t.Run("getEvents does not include stream events", func(t *testing.T) {
		result := run(t, newApp(), "mokapi.getEvents()")

		evt := result.([]any)[0].(*mcp.HttpEvent)
		require.Equal(t, 200, evt.StatusCode)
		require.Equal(t, "data: foo\n\n", evt.Response.Body)
		require.Equal(t, 11, evt.Response.Size)
		require.Equal(t, "text/event-stream", evt.Response.Headers["Content-Type"])
		require.Empty(t, evt.Response.Events)
	})

	t.Run("getEvent includes stream events", func(t *testing.T) {
		result := run(t, newApp(), "mokapi.getEvent(mokapi.getEvents()[0].id)")

		evt := result.(*mcp.HttpEvent)
		require.Equal(t, []openapi.HttpStreamEvent{{Offset: 1, Data: "foo"}}, evt.Response.Events)
	})

	t.Run("getEvents does not change the stored event", func(t *testing.T) {
		app := newApp()
		run(t, app, "mokapi.getEvents()")

		stored := app.Events.GetEvents(events.NewTraits().WithNamespace("http"))[0].Data.(*openapi.HttpLog)
		require.Len(t, stored.Response.Events, 1)
	})

	t.Run("getEvents keeps a response without stream events as is", func(t *testing.T) {
		app := runtimetest.NewApp(
			runtimetest.WithEvent(events.NewTraits().WithNamespace("http"), &openapi.HttpLog{
				Response: &openapi.HttpResponseLog{
					StatusCode: 201,
					Headers:    map[string]string{"Content-Type": "application/json"},
					Body:       "{}",
					Size:       2,
				},
			}),
		)

		evt := run(t, app, "mokapi.getEvents()").([]any)[0].(*mcp.HttpEvent)

		require.Equal(t, &openapi.HttpResponseLog{
			StatusCode: 201,
			Headers:    map[string]string{"Content-Type": "application/json"},
			Body:       "{}",
			Size:       2,
		}, evt.Response)
	})

	t.Run("getEvents with event without response", func(t *testing.T) {
		app := runtimetest.NewApp(
			runtimetest.WithEvent(events.NewTraits().WithNamespace("http"), &openapi.HttpLog{Api: "API"}),
		)

		evt := run(t, app, "mokapi.getEvents()").([]any)[0].(*mcp.HttpEvent)

		require.Nil(t, evt.Response)
		require.Equal(t, 0, evt.StatusCode)
	})
}

// A feed writes to its HTTP log after the log was published, the conversion reads a snapshot.
func TestEvents_ReadWhileFeedWrites(t *testing.T) {
	app := runtimetest.NewApp()
	feed := openapitest.OpenFeed(t, app.Events)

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

	for i := 0; i < 30; i++ {
		r, err := mcp.NewService(app).GetRunResponse(context.Background(), mcp.RunInput{Code: "mokapi.getEvent(mokapi.getEvents()[0].id)"})
		require.NoError(t, err)
		require.IsType(t, &mcp.HttpEvent{}, r.Result)
	}
	close(stop)
	wg.Wait()
}
