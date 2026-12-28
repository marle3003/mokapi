package openapi

import (
	"mokapi/engine/common"
	"mokapi/runtime/events"
	"mokapi/runtime/events/eventstest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHttpLog_Size(t *testing.T) {
	raw := "abc"

	t.Run("request, response and handler logs", func(t *testing.T) {
		l := &HttpLog{
			Api:      "Petstore",  // 8
			Path:     "/pet/{id}", // 9
			ClientIP: "127.0.0.1", // 9
			Request: &HttpRequestLog{
				Method:      "POST",                                                                                          // 4
				Url:         "http://foo/pet/1",                                                                              // 16
				ContentType: "text/plain",                                                                                    // 10
				Body:        "request body",                                                                                  // 12
				Parameters:  []HttpParameter{{Name: "id", Type: "path", Value: "1", Raw: &raw}, {Name: "X", Type: "header"}}, // 2+4+1+3 + 1+6
			},
			Response: &HttpResponseLog{
				Headers: map[string]string{"Content-Type": "application/json"}, // 12+16
				Body:    "response body",                                       // 13
			},
			Actions: []*common.Action{{Logs: []common.Log{{Level: "info", Message: "hello"}}}}, // 9
		}
		require.Equal(t, 8+9+9+4+16+10+12+10+7+28+13+9, l.Size())
	})

	t.Run("trace of the handlers and override", func(t *testing.T) {
		l := &HttpLog{Override: &HttpOverrideLog{Skipped: "stream"}}
		l.addTrace(TraceStep{Kind: TraceOperation, Method: "GET", Path: "/pet", OperationId: "getPet"})
		l.addTrace(TraceStep{Kind: TraceHandler, Before: "{}", Tags: map[string]string{"file": "a.js"}, Changes: []TraceChange{{Path: "body", Old: "1", New: "22"}}})
		// operation 3+4+6, handler 2 (before) + 8 (tag) + 7 (change), override 6
		require.Equal(t, 13+17+6, l.Size())
	})

	t.Run("log without request and response", func(t *testing.T) {
		require.Equal(t, 0, (&HttpLog{}).Size())
	})

	t.Run("is safe while a stream writes to the log", func(t *testing.T) {
		eh := &eventstest.Handler{}
		l := &HttpLog{Request: &HttpRequestLog{Url: "http://foo/chat"}, Response: &HttpResponseLog{Headers: map[string]string{}}}
		l.publishTo(eh, NewRequestTraits().WithName("api"), events.Begin(""))
		l.publishOpen()

		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				l.addTrace(TraceStep{Kind: TraceHandler, Before: "{}"})
				l.modify(func() { l.Response.Headers["k"] = strings.Repeat("v", i) })
			}
		}()
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				_ = l.Size()
			}
		}()
		wg.Wait()
		require.Equal(t, 15+100*2+1+99, l.Size())
	})
}

func TestHttpStreamEvent_Size(t *testing.T) {
	e := &HttpStreamEvent{Index: 3, Event: "chunk", Id: "7", Retry: "1000", Data: "hello"}
	require.Equal(t, 5+1+4+5, e.Size())
}
