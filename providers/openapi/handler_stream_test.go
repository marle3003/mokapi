package openapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"mokapi/providers/openapi"
	"mokapi/providers/openapi/openapitest"
	"mokapi/providers/openapi/schema"
	"mokapi/providers/openapi/schema/schematest"
	"mokapi/runtime/events"
	"mokapi/runtime/search"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/require"
)

// streamRecorder is a ResponseWriter that records every write and flush with its time and the
// write deadlines that were set.
type streamRecorder struct {
	mu        sync.Mutex
	header    http.Header
	status    int
	steps     []string
	times     []time.Time
	deadlines []time.Time
	// failWriteAfter makes Write fail from this number of writes on (0: never)
	failWriteAfter int
	writes         int
	onWrite        func(n int)
}

func newStreamRecorder() *streamRecorder {
	return &streamRecorder{header: http.Header{}}
}

func (r *streamRecorder) Header() http.Header { return r.header }

func (r *streamRecorder) WriteHeader(status int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.status = status
}

func (r *streamRecorder) Write(b []byte) (int, error) {
	r.mu.Lock()
	r.writes++
	n := r.writes
	if r.failWriteAfter > 0 && n >= r.failWriteAfter {
		r.mu.Unlock()
		return 0, errors.New("write timeout")
	}
	r.steps = append(r.steps, string(b))
	r.times = append(r.times, time.Now())
	r.mu.Unlock()
	if r.onWrite != nil {
		r.onWrite(n)
	}
	return len(b), nil
}

func (r *streamRecorder) Flush() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.steps = append(r.steps, "<flush>")
	r.times = append(r.times, time.Now())
}

func (r *streamRecorder) SetWriteDeadline(t time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.deadlines = append(r.deadlines, t)
	return nil
}

// body returns everything that was written.
func (r *streamRecorder) body() string {
	var sb strings.Builder
	for _, s := range r.steps {
		if s != "<flush>" {
			sb.WriteString(s)
		}
	}
	return sb.String()
}

// writes returns the written chunks without the flushes.
func (r *streamRecorder) chunks() []string {
	var chunks []string
	for _, s := range r.steps {
		if s != "<flush>" {
			chunks = append(chunks, s)
		}
	}
	return chunks
}

type streamTest struct {
	config  *openapi.Config
	handler enginetest.HttpEventHandlerFunc
	accept  string
	ctx     context.Context
	// streamSize is the size of the stream message store, default 1000
	streamSize int
}

// servedStream is the request event of a served request together with its stream messages.
type servedStream struct {
	log          *openapi.HttpLog
	id           string
	requestEvent events.Event
	// messageEvents are the stored events of the messages, oldest first
	messageEvents []events.Event
	// messages is the data of messageEvents
	messages []openapi.HttpStreamEvent
}

// newStreamStoreManager returns a store manager with the stores the runtime sets up for HTTP.
func newStreamStoreManager(idx search.Index, streamSize int) *events.StoreManager {
	sm := events.NewStoreManager(idx)
	sm.SetStore(1, events.NewTraits().WithNamespace("http").WithType(openapi.TypeRequest))
	sm.SetStreamStore(streamSize, events.NewTraits().WithNamespace("http").WithType(openapi.TypeStreamMessage))
	return sm
}

func requestEvents(sm *events.StoreManager) []events.Event {
	return sm.GetEvents(events.NewTraits().WithNamespace("http").WithType(openapi.TypeRequest))
}

// streamMessagesOf returns the events of the messages of a stream, oldest first.
func streamMessagesOf(sm *events.StoreManager, streamId string) []events.Event {
	newestFirst := sm.GetEvents(events.NewTraits().WithNamespace("http").WithStreamId(streamId))
	slices.Reverse(newestFirst)
	return newestFirst
}

// run serves the request and returns the request event with its stream messages.
func (st streamTest) run(t *testing.T, rw http.ResponseWriter) servedStream {
	t.Helper()
	logrus.SetOutput(io.Discard)
	streamSize := st.streamSize
	if streamSize == 0 {
		streamSize = 1000
	}
	sm := newStreamStoreManager(&index{}, streamSize)

	h := openapi.NewHandler(st.config, st.handler, sm)
	r := httptest.NewRequest("GET", "http://localhost/chat", nil)
	if st.ctx != nil {
		r = r.WithContext(st.ctx)
	}
	if st.accept != "" {
		r.Header.Set("Accept", st.accept)
	}
	require.Nil(t, h.ServeHTTP(rw, r))

	logs := requestEvents(sm)
	require.Len(t, logs, 1)
	served := servedStream{log: logs[0].Data.(*openapi.HttpLog), id: logs[0].Id, requestEvent: logs[0]}
	served.messageEvents = streamMessagesOf(sm, served.id)
	for _, e := range served.messageEvents {
		served.messages = append(served.messages, *e.Data.(*openapi.HttpStreamEvent))
	}
	return served
}

// serve runs the request and returns the recorded response and the HTTP log.
func (st streamTest) serve(t *testing.T, rw http.ResponseWriter) *openapi.HttpLog {
	t.Helper()
	return st.run(t, rw).log
}

func streamConfig(version string, contentType string, opts ...openapitest.ContentOptions) *openapi.Config {
	return openapitest.NewConfig(version,
		openapitest.WithInfo("Stream", "", ""),
		openapitest.WithPath("/chat", openapitest.WithOperation(http.MethodGet,
			openapitest.WithResponse(http.StatusOK, openapitest.WithContent(contentType, opts...)),
			openapitest.WithResponse(http.StatusCreated, openapitest.WithContent(contentType, opts...)),
		)),
	)
}

func eventSchema() *schema.Schema {
	return schematest.New("object",
		schematest.WithProperty("data", schematest.New("string")),
		schematest.WithRequired("data"),
	)
}

func examples(values ...any) openapitest.ContentOptions {
	return func(c *openapi.MediaType) {
		c.Examples = openapi.Examples{}
		for i, v := range values {
			c.Examples[string(rune('a'+i))] = &openapi.ExampleRef{Value: &openapi.Example{Value: v}}
		}
	}
}

func TestHandler_GeneratedStream(t *testing.T) {
	t.Run("examples are streamed one by one in order of their names without a recorded order", func(t *testing.T) {
		rec := newStreamRecorder()
		st := streamTest{config: streamConfig("3.2", "text/event-stream",
			openapitest.WithItemSchema(eventSchema()),
			examples(
				map[string]any{"data": "one"},
				map[string]any{"data": "two"},
				map[string]any{"data": "three"},
			),
		)}
		st.serve(t, rec)

		require.Equal(t, http.StatusOK, rec.status)
		require.Equal(t, "text/event-stream", rec.header.Get("Content-Type"))
		require.Equal(t, []string{"data: one\n\n", "data: two\n\n", "data: three\n\n"}, rec.chunks())
	})

	t.Run("examples are streamed in order of declaration", func(t *testing.T) {
		rec := newStreamRecorder()
		st := streamTest{config: streamConfig("3.2", "application/jsonl",
			openapitest.WithItemSchema(schematest.New("string")),
			func(c *openapi.MediaType) {
				c.Examples = openapi.Examples{
					"zeta":  {Value: &openapi.Example{Value: "one"}},
					"alpha": {Value: &openapi.Example{Value: "two"}},
					"mid":   {Value: &openapi.Example{Value: "three"}},
				}
				c.ExamplesOrder = []string{"zeta", "alpha", "mid"}
			},
		)}
		st.serve(t, rec)

		require.Equal(t, []string{"\"one\"\n", "\"two\"\n", "\"three\"\n"}, rec.chunks())
	})

	t.Run("every item is flushed when it is written", func(t *testing.T) {
		rec := newStreamRecorder()
		st := streamTest{config: streamConfig("3.2", "application/jsonl",
			openapitest.WithItemSchema(schematest.New("string")),
			examples("a", "b"),
		)}
		st.serve(t, rec)

		// the first flush commits the response headers
		require.Equal(t, []string{"<flush>", "\"a\"\n", "<flush>", "\"b\"\n", "<flush>"}, rec.steps)
	})

	t.Run("items are sent 100 ms apart", func(t *testing.T) {
		rec := newStreamRecorder()
		st := streamTest{config: streamConfig("3.2", "application/jsonl",
			openapitest.WithItemSchema(schematest.New("string")),
			examples("a", "b", "c"),
		)}
		st.serve(t, rec)

		var writes []time.Time
		for i, s := range rec.steps {
			if s != "<flush>" {
				writes = append(writes, rec.times[i])
			}
		}
		require.Len(t, writes, 3)
		require.GreaterOrEqual(t, writes[1].Sub(writes[0]), 90*time.Millisecond)
		require.GreaterOrEqual(t, writes[2].Sub(writes[1]), 90*time.Millisecond)
	})

	t.Run("example is one item, also when it is an array", func(t *testing.T) {
		rec := newStreamRecorder()
		st := streamTest{config: streamConfig("3.2", "application/jsonl",
			openapitest.WithItemSchema(schematest.New("array", schematest.WithItems("integer"))),
			openapitest.WithExampleValue([]any{1, 2, 3}),
		)}
		st.serve(t, rec)

		require.Equal(t, []string{"[1,2,3]\n"}, rec.chunks())
	})

	t.Run("five items are generated without examples", func(t *testing.T) {
		rec := newStreamRecorder()
		st := streamTest{config: streamConfig("3.2", "application/x-ndjson",
			openapitest.WithItemSchema(schematest.New("object",
				schematest.WithProperty("id", schematest.New("integer")),
				schematest.WithRequired("id"),
			)),
		)}
		st.serve(t, rec)

		chunks := rec.chunks()
		require.Len(t, chunks, 5)
		for _, c := range chunks {
			require.True(t, strings.HasPrefix(c, `{"id":`), c)
			require.True(t, strings.HasSuffix(c, "}\n"), c)
		}
	})

	t.Run("json-seq", func(t *testing.T) {
		rec := newStreamRecorder()
		st := streamTest{config: streamConfig("3.2", "application/json-seq",
			openapitest.WithItemSchema(schematest.New("string")),
			examples("a"),
		)}
		st.serve(t, rec)

		require.Equal(t, []string{"\x1e\"a\"\n"}, rec.chunks())
	})

	t.Run("schema of an OpenAPI 3.0 document is the item schema", func(t *testing.T) {
		rec := newStreamRecorder()
		st := streamTest{config: streamConfig("3.0", "text/event-stream",
			openapitest.WithSchema(eventSchema()),
			examples(map[string]any{"data": "one"}),
		)}
		st.serve(t, rec)

		require.Equal(t, []string{"data: one\n\n"}, rec.chunks())
	})

	t.Run("invalid example ends the stream", func(t *testing.T) {
		rec := newStreamRecorder()
		st := streamTest{config: streamConfig("3.2", "application/jsonl",
			openapitest.WithItemSchema(schematest.New("integer")),
			examples(1, "foo", 3),
		)}
		st.serve(t, rec)

		require.Equal(t, []string{"1\n"}, rec.chunks())
	})
}

func TestHandler_GeneratedStream_Headers(t *testing.T) {
	newConfig := func(contentType string) *openapi.Config {
		return streamConfig("3.2", contentType,
			openapitest.WithItemSchema(schematest.New("string")),
			examples("a"),
		)
	}
	sseConfig := streamConfig("3.2", "text/event-stream",
		openapitest.WithItemSchema(eventSchema()),
		examples(map[string]any{"data": "a"}),
	)

	t.Run("server-sent events are not cached", func(t *testing.T) {
		rec := newStreamRecorder()
		streamTest{config: sseConfig}.serve(t, rec)
		require.Equal(t, "no-cache", rec.header.Get("Cache-Control"))
	})

	t.Run("Cache-Control of the handler wins", func(t *testing.T) {
		rec := newStreamRecorder()
		streamTest{config: sseConfig, handler: func(_ *common.HttpEventRequest, res *common.HttpEventResponse) []*common.Action {
			res.Headers["Cache-Control"] = "max-age=60"
			return nil
		}}.serve(t, rec)
		require.Equal(t, []string{"max-age=60"}, rec.header.Values("Cache-Control"))
	})

	t.Run("no Cache-Control for jsonl", func(t *testing.T) {
		rec := newStreamRecorder()
		streamTest{config: newConfig("application/jsonl")}.serve(t, rec)
		require.Empty(t, rec.header.Get("Cache-Control"))
	})

	t.Run("content type is selected by Accept", func(t *testing.T) {
		config := openapitest.NewConfig("3.2",
			openapitest.WithInfo("Stream", "", ""),
			openapitest.WithPath("/chat", openapitest.WithOperation(http.MethodGet,
				openapitest.WithResponse(http.StatusOK,
					openapitest.WithContent("application/jsonl",
						openapitest.WithItemSchema(schematest.New("string")), examples("a")),
					openapitest.WithContent("text/event-stream",
						openapitest.WithItemSchema(eventSchema()), examples(map[string]any{"data": "a"})),
				),
			)),
		)
		rec := newStreamRecorder()
		streamTest{config: config, accept: "text/event-stream"}.serve(t, rec)
		require.Equal(t, "text/event-stream", rec.header.Get("Content-Type"))
		require.Equal(t, "data: a\n\n", rec.body())
	})

	t.Run("status code and headers of a handler without stream()", func(t *testing.T) {
		rec := newStreamRecorder()
		streamTest{config: newConfig("application/jsonl"), handler: func(_ *common.HttpEventRequest, res *common.HttpEventResponse) []*common.Action {
			res.StatusCode = http.StatusCreated
			res.Headers["X-Foo"] = "bar"
			return nil
		}}.serve(t, rec)

		require.Equal(t, http.StatusCreated, rec.status)
		require.Equal(t, "bar", rec.header.Get("X-Foo"))
		require.Equal(t, "\"a\"\n", rec.body())
	})
}

func TestHandler_GeneratedStream_Data(t *testing.T) {
	t.Run("data set by a handler is ignored with a warning", func(t *testing.T) {
		logrus.SetOutput(io.Discard)
		hook := test.NewGlobal()
		rec := newStreamRecorder()
		streamTest{
			config: streamConfig("3.2", "application/jsonl",
				openapitest.WithItemSchema(schematest.New("string")),
				examples("a"),
			),
			handler: func(_ *common.HttpEventRequest, res *common.HttpEventResponse) []*common.Action {
				res.Data = "ignored"
				return nil
			},
		}.serve(t, rec)

		require.Equal(t, "\"a\"\n", rec.body())
		var warnings []string
		for _, e := range hook.AllEntries() {
			if e.Level == logrus.WarnLevel {
				warnings = append(warnings, e.Message)
			}
		}
		require.Contains(t, warnings, "response.data is ignored for application/jsonl, use response.stream()")
	})

	t.Run("data is null for a handler", func(t *testing.T) {
		var data any = "unset"
		streamTest{
			config: streamConfig("3.2", "application/jsonl",
				openapitest.WithItemSchema(schematest.New("string")),
				examples("a"),
			),
			handler: func(_ *common.HttpEventRequest, res *common.HttpEventResponse) []*common.Action {
				data = res.Data
				return nil
			},
		}.serve(t, newStreamRecorder())

		require.Nil(t, data)
	})

	t.Run("body is written in one go without validation", func(t *testing.T) {
		rec := newStreamRecorder()
		streamTest{
			config: streamConfig("3.2", "application/jsonl",
				openapitest.WithItemSchema(schematest.New("integer")),
				examples(1, 2),
			),
			handler: func(_ *common.HttpEventRequest, res *common.HttpEventResponse) []*common.Action {
				res.Body = "not a number\nraw"
				return nil
			},
		}.serve(t, rec)

		require.Equal(t, []string{"not a number\nraw"}, rec.chunks())
	})
}

func TestHandler_GeneratedStream_Connection(t *testing.T) {
	config := func() *openapi.Config {
		return streamConfig("3.2", "application/jsonl",
			openapitest.WithItemSchema(schematest.New("string")),
			examples("a", "b", "c"),
		)
	}

	t.Run("stops writing when the client disconnects", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		rec := newStreamRecorder()
		rec.onWrite = func(n int) { cancel() }
		streamTest{config: config(), ctx: ctx}.serve(t, rec)

		require.Equal(t, []string{"\"a\"\n"}, rec.chunks())
	})

	t.Run("stops writing when a write fails", func(t *testing.T) {
		rec := newStreamRecorder()
		rec.failWriteAfter = 2
		streamTest{config: config()}.serve(t, rec)

		require.Equal(t, []string{"\"a\"\n"}, rec.chunks())
	})

	t.Run("every write has a deadline of 10 seconds", func(t *testing.T) {
		rec := newStreamRecorder()
		streamTest{config: config()}.serve(t, rec)

		// the last deadline is the one that clears it again
		require.Len(t, rec.deadlines, 4)
		for i, d := range rec.deadlines[:3] {
			remaining := d.Sub(rec.times[0])
			if i > 0 {
				remaining = d.Sub(rec.times[1])
			}
			// the deadline is set before the write, therefore it lies ahead of the first write
			require.Less(t, remaining, 10*time.Second+time.Second)
			require.Greater(t, remaining, 5*time.Second)
		}
	})

	t.Run("the write deadline is cleared when the stream ends", func(t *testing.T) {
		// a connection is reused for the next request, the deadline must not stay
		rec := newStreamRecorder()
		streamTest{config: config()}.serve(t, rec)
		require.True(t, rec.deadlines[len(rec.deadlines)-1].IsZero())
	})

	t.Run("the write deadline is cleared when a write fails", func(t *testing.T) {
		rec := newStreamRecorder()
		rec.failWriteAfter = 2
		var stream common.HttpStream
		streamTest{config: config(), handler: func(_ *common.HttpEventRequest, res *common.HttpEventResponse) []*common.Action {
			var err error
			stream, err = res.Stream(common.HttpStreamOptions{})
			require.NoError(t, err)
			require.NoError(t, stream.Send("a"))
			require.Error(t, stream.Send("b"))
			// cleared by the failed write already, not only when the stream is closed
			require.True(t, rec.deadlines[len(rec.deadlines)-1].IsZero())
			return nil
		}}.serve(t, rec)
	})
}

func TestHandler_GeneratedStream_Log(t *testing.T) {
	t.Run("log contains the sent text, status and size", func(t *testing.T) {
		rec := newStreamRecorder()
		log := streamTest{config: streamConfig("3.2", "text/event-stream",
			openapitest.WithItemSchema(eventSchema()),
			examples(map[string]any{"data": "one"}, map[string]any{"data": "two"}),
		)}.serve(t, rec)

		require.Equal(t, http.StatusOK, log.Response.StatusCode)
		require.Equal(t, "data: one\n\ndata: two\n\n", log.Response.Body)
		require.Equal(t, len("data: one\n\ndata: two\n\n"), log.Response.Size)
		require.Equal(t, "text/event-stream", log.Response.Headers["Content-Type"])
	})

	t.Run("body is capped but size counts all bytes", func(t *testing.T) {
		item := strings.Repeat("x", 600<<10)
		rec := newStreamRecorder()
		log := streamTest{config: streamConfig("3.2", "application/jsonl",
			openapitest.WithItemSchema(schematest.New("string")),
			examples(item, item, item),
		)}.serve(t, rec)

		written := len(item) + 3
		require.Equal(t, 3*written, log.Response.Size)
		require.Equal(t, 1024<<10, len(log.Response.Body))
		require.Equal(t, 3*written, len(rec.body()))
	})
}

func TestHandler_Stream_LogEvents(t *testing.T) {
	const limit = 1024 << 10
	// anyItems builds a handler that sends the items with send(), the item schema accepts any value
	anyItems := func(items ...any) streamTest {
		return streamTest{
			config: streamConfig("3.2", "application/jsonl", openapitest.WithItemSchema(&schema.Schema{})),
			handler: func(_ *common.HttpEventRequest, res *common.HttpEventResponse) []*common.Action {
				s, err := res.Stream(common.HttpStreamOptions{})
				require.NoError(t, err)
				for _, item := range items {
					require.NoError(t, s.Send(item))
				}
				return nil
			},
		}
	}
	requireNonDecreasing := func(t *testing.T, events []openapi.HttpStreamEvent) {
		t.Helper()
		for i := 1; i < len(events); i++ {
			require.GreaterOrEqual(t, events[i].Offset, events[i-1].Offset)
		}
	}

	t.Run("generated stream logs one event per item", func(t *testing.T) {
		served := streamTest{config: streamConfig("3.2", "text/event-stream",
			openapitest.WithItemSchema(eventSchema()),
			examples(map[string]any{"data": "one"}, map[string]any{"data": "two"}, map[string]any{"data": "three"}),
		)}.run(t, newStreamRecorder())

		events := served.messages
		require.Len(t, events, 3)
		require.Equal(t, "one", events[0].Data)
		require.Equal(t, "two", events[1].Data)
		require.Equal(t, "three", events[2].Data)
		require.Equal(t, []int{1, 2, 3}, []int{events[0].Index, events[1].Index, events[2].Index})
		requireNonDecreasing(t, events)
		// the offset is the pause between the items
		require.GreaterOrEqual(t, events[1].Offset-events[0].Offset, int64(90))
		require.GreaterOrEqual(t, events[2].Offset-events[1].Offset, int64(90))
		require.Equal(t, 3, served.log.Response.EventCount)
	})

	t.Run("a message links to its request by the stream id", func(t *testing.T) {
		served := anyItems("a").run(t, newStreamRecorder())

		require.Len(t, served.messageEvents, 1)
		traits := served.messageEvents[0].Traits
		require.Equal(t, served.id, traits.Get("streamId"))
		require.Equal(t, "stream-message", traits.Get("type"))
		require.Equal(t, "http", traits.GetNamespace())
		require.Equal(t, "Stream", traits.GetName())
		require.Equal(t, "/chat", traits.Get("path"))
	})

	t.Run("the request event has the type request", func(t *testing.T) {
		served := anyItems("a").run(t, newStreamRecorder())

		require.Equal(t, "request", served.requestEvent.Traits.Get("type"))
	})

	t.Run("a stream is published when it starts and open until it ends", func(t *testing.T) {
		var openWhileStreaming bool
		var published bool
		sm := newStreamStoreManager(&index{}, 10)
		h := openapi.NewHandler(streamConfig("3.2", "application/jsonl", openapitest.WithItemSchema(&schema.Schema{})),
			enginetest.HttpEventHandlerFunc(func(_ *common.HttpEventRequest, res *common.HttpEventResponse) []*common.Action {
				s, err := res.Stream(common.HttpStreamOptions{})
				require.NoError(t, err)
				logs := requestEvents(sm)
				published = len(logs) == 1
				if published {
					openWhileStreaming = logs[0].Data.(*openapi.HttpLog).Snapshot().Open
				}
				require.NoError(t, s.Send("a"))
				return nil
			}), sm)
		ctx := context.WithValue(context.Background(), "time", time.Now())

		require.Nil(t, h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "http://localhost/chat", nil).WithContext(ctx)))

		require.True(t, published, "published before the handler returns")
		require.True(t, openWhileStreaming)
		l := requestEvents(sm)[0].Data.(*openapi.HttpLog)
		require.False(t, l.Open)
	})

	t.Run("jsonl event has the JSON text of the item as data", func(t *testing.T) {
		served := anyItems(map[string]any{"a": 1}, "text").run(t, newStreamRecorder())

		require.Equal(t, []openapi.HttpStreamEvent{
			{Index: 1, Offset: served.messages[0].Offset, Data: `{"a":1}`},
			{Index: 2, Offset: served.messages[1].Offset, Data: `"text"`},
		}, served.messages)
	})

	t.Run("server-sent event fields are logged", func(t *testing.T) {
		item := schematest.New("object",
			schematest.WithProperty("event", schematest.New("string")),
			schematest.WithProperty("id", schematest.New("string")),
			schematest.WithProperty("retry", schematest.New("integer")),
			schematest.WithProperty("data", schematest.New("string")),
		)
		served := streamTest{config: streamConfig("3.2", "text/event-stream",
			openapitest.WithItemSchema(item),
			examples(map[string]any{"event": "chunk", "id": "7", "retry": 3000, "data": "hi"}),
		)}.run(t, newStreamRecorder())

		require.Equal(t, []openapi.HttpStreamEvent{
			{Index: 1, Offset: served.messages[0].Offset, Event: "chunk", Id: "7", Retry: "3000", Data: "hi"},
		}, served.messages)
	})

	t.Run("scripted stream logs the time of every send", func(t *testing.T) {
		served := streamTest{
			config: streamConfig("3.2", "text/event-stream", openapitest.WithItemSchema(eventSchema())),
			handler: func(_ *common.HttpEventRequest, res *common.HttpEventResponse) []*common.Action {
				s, err := res.Stream(common.HttpStreamOptions{})
				require.NoError(t, err)
				require.NoError(t, s.Send(map[string]any{"data": "first"}))
				time.Sleep(30 * time.Millisecond)
				require.NoError(t, s.Send(map[string]any{"data": "second"}))
				return nil
			},
		}.run(t, newStreamRecorder())

		events := served.messages
		require.Len(t, events, 2)
		require.Equal(t, "first", events[0].Data)
		require.Equal(t, "second", events[1].Data)
		require.GreaterOrEqual(t, events[1].Offset-events[0].Offset, int64(25))
	})

	t.Run("an item of exactly the limit is not truncated", func(t *testing.T) {
		data := strings.Repeat("x", limit-2)
		served := anyItems(data).run(t, newStreamRecorder())

		require.Len(t, served.messages, 1)
		require.Equal(t, `"`+data+`"`, served.messages[0].Data)
		require.False(t, served.messages[0].Truncated)
	})

	t.Run("an item over the limit is cut and marked as truncated", func(t *testing.T) {
		served := anyItems(strings.Repeat("x", limit)).run(t, newStreamRecorder())

		require.Len(t, served.messages, 1)
		require.Equal(t, limit, len(served.messages[0].Data))
		require.True(t, served.messages[0].Truncated)
	})

	t.Run("a cut item does not split a character", func(t *testing.T) {
		// the euro sign has 3 bytes and starts at the byte before the limit
		served := anyItems(strings.Repeat("a", limit-2)+"€").run(t, newStreamRecorder())

		require.Len(t, served.messages, 1)
		require.True(t, served.messages[0].Truncated)
		require.True(t, utf8.ValidString(served.messages[0].Data))
	})

	t.Run("items after a large one are still logged, body and size are as before", func(t *testing.T) {
		big := strings.Repeat("x", 600<<10)
		served := anyItems(big, big, "small").run(t, newStreamRecorder())

		require.Len(t, served.messages, 3)
		require.Equal(t, `"small"`, served.messages[2].Data)
		require.Equal(t, 3, served.log.Response.EventCount)
		require.Equal(t, 2*(len(big)+3)+len(`"small"`)+1, served.log.Response.Size)
		require.Equal(t, limit, len(served.log.Response.Body))
	})

	t.Run("more items than streamSize keep the newest, also above 1 MiB in total", func(t *testing.T) {
		big := strings.Repeat("x", 300<<10)
		st := anyItems(big, big, big, big, big, "last")
		st.streamSize = 3
		served := st.run(t, newStreamRecorder())

		require.Equal(t, 6, served.log.Response.EventCount)
		require.Len(t, served.messages, 3)
		require.Equal(t, []int{4, 5, 6}, []int{served.messages[0].Index, served.messages[1].Index, served.messages[2].Index})
		require.Equal(t, `"last"`, served.messages[2].Data)
	})

	t.Run("events sent before a client disconnect are kept", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		rec := newStreamRecorder()
		rec.onWrite = func(n int) { cancel() }
		served := streamTest{config: streamConfig("3.2", "application/jsonl",
			openapitest.WithItemSchema(schematest.New("string")),
			examples("a", "b", "c"),
		), ctx: ctx}.run(t, rec)

		require.Len(t, served.messages, 1)
		require.Equal(t, `"a"`, served.messages[0].Data)
		require.Equal(t, 1, served.log.Response.EventCount)
	})

	t.Run("a failed write is not logged", func(t *testing.T) {
		rec := newStreamRecorder()
		rec.failWriteAfter = 2
		served := streamTest{config: streamConfig("3.2", "application/jsonl",
			openapitest.WithItemSchema(schematest.New("string")),
			examples("a", "b", "c"),
		)}.run(t, rec)

		require.Len(t, served.messages, 1)
		require.Equal(t, `"a"`, served.messages[0].Data)
		require.Equal(t, 1, served.log.Response.EventCount, "counts sent items, not failed writes")
	})

	t.Run("invalid item ends the stream, earlier events are kept", func(t *testing.T) {
		served := streamTest{config: streamConfig("3.2", "application/jsonl",
			openapitest.WithItemSchema(schematest.New("integer")),
			examples(1, "foo", 3),
		)}.run(t, newStreamRecorder())

		require.Len(t, served.messages, 1)
		require.Equal(t, "1", served.messages[0].Data)
	})

	t.Run("response without stream has no events", func(t *testing.T) {
		log := streamTest{config: streamConfig("3.2", "application/json", openapitest.WithSchema(schematest.New("string")))}.
			serve(t, newStreamRecorder())

		b, err := json.Marshal(log.Response)
		require.NoError(t, err)
		require.NotContains(t, string(b), "eventCount")
		require.NotContains(t, string(b), "events")
	})

	t.Run("response body of a handler has no events", func(t *testing.T) {
		log := streamTest{
			config: streamConfig("3.2", "application/jsonl", openapitest.WithItemSchema(schematest.New("integer"))),
			handler: func(_ *common.HttpEventRequest, res *common.HttpEventResponse) []*common.Action {
				res.Body = "1\n2\n"
				return nil
			},
		}.serve(t, newStreamRecorder())

		b, err := json.Marshal(log.Response)
		require.NoError(t, err)
		require.NotContains(t, string(b), "eventCount")
		require.Equal(t, "1\n2\n", log.Response.Body)
	})
}

func TestHandler_ScriptedStream(t *testing.T) {
	sse := func() *openapi.Config {
		return streamConfig("3.2", "text/event-stream",
			openapitest.WithItemSchema(eventSchema()),
			examples(map[string]any{"data": "generated"}),
		)
	}
	// send writes an event and fails the test if that doesn't work
	send := func(t *testing.T, s common.HttpStream, data string) {
		t.Helper()
		require.NoError(t, s.Send(map[string]any{"data": data}))
	}
	handle := func(f func(res *common.HttpEventResponse)) enginetest.HttpEventHandlerFunc {
		return func(_ *common.HttpEventRequest, res *common.HttpEventResponse) []*common.Action {
			f(res)
			return nil
		}
	}
	warnings := func(hook *test.Hook) []string {
		var w []string
		for _, e := range hook.AllEntries() {
			if e.Level == logrus.WarnLevel {
				w = append(w, e.Message)
			}
		}
		return w
	}

	t.Run("items are sent by the handler and nothing is generated", func(t *testing.T) {
		rec := newStreamRecorder()
		log := streamTest{config: sse(), handler: handle(func(res *common.HttpEventResponse) {
			s, err := res.Stream(common.HttpStreamOptions{})
			require.NoError(t, err)
			send(t, s, "one")
			send(t, s, "two")
		})}.serve(t, rec)

		require.Equal(t, []string{"data: one\n\n", "data: two\n\n"}, rec.chunks())
		require.Equal(t, "data: one\n\ndata: two\n\n", log.Response.Body)
		require.Equal(t, http.StatusOK, log.Response.StatusCode)
	})

	t.Run("stream commits status code and headers", func(t *testing.T) {
		rec := newStreamRecorder()
		streamTest{config: sse(), handler: handle(func(res *common.HttpEventResponse) {
			res.StatusCode = http.StatusCreated
			res.Headers["X-Foo"] = "bar"
			_, err := res.Stream(common.HttpStreamOptions{})
			require.NoError(t, err)

			// committed and flushed before the first item
			require.Equal(t, http.StatusCreated, rec.status)
			require.Equal(t, "bar", rec.header.Get("X-Foo"))
			require.Equal(t, "text/event-stream", rec.header.Get("Content-Type"))
			require.Equal(t, []string{"<flush>"}, rec.steps)
		})}.serve(t, rec)
	})

	t.Run("Cache-Control", func(t *testing.T) {
		rec := newStreamRecorder()
		streamTest{config: sse(), handler: handle(func(res *common.HttpEventResponse) {
			_, err := res.Stream(common.HttpStreamOptions{})
			require.NoError(t, err)
		})}.serve(t, rec)
		require.Equal(t, "no-cache", rec.header.Get("Cache-Control"))

		rec = newStreamRecorder()
		streamTest{config: sse(), handler: handle(func(res *common.HttpEventResponse) {
			res.Headers["Cache-Control"] = "max-age=60"
			_, err := res.Stream(common.HttpStreamOptions{})
			require.NoError(t, err)
		})}.serve(t, rec)
		require.Equal(t, []string{"max-age=60"}, rec.header.Values("Cache-Control"))
	})

	t.Run("stream is idempotent", func(t *testing.T) {
		streamTest{config: sse(), handler: handle(func(res *common.HttpEventResponse) {
			s1, err := res.Stream(common.HttpStreamOptions{})
			require.NoError(t, err)
			s2, err := res.Stream(common.HttpStreamOptions{})
			require.NoError(t, err)
			require.Same(t, s1, s2)
		})}.serve(t, newStreamRecorder())
	})

	t.Run("content type that does not support streaming", func(t *testing.T) {
		rec := newStreamRecorder()
		streamTest{config: streamConfig("3.2", "application/json", openapitest.WithSchema(schematest.New("string"))),
			handler: handle(func(res *common.HttpEventResponse) {
				s, err := res.Stream(common.HttpStreamOptions{})
				require.Nil(t, s)
				require.EqualError(t, err, "response content type application/json does not support streaming")
			})}.serve(t, rec)

		// nothing was committed by stream(), the response is written as usual
		require.Equal(t, http.StatusOK, rec.status)
	})

	t.Run("invalid item is rejected and the stream stays open", func(t *testing.T) {
		rec := newStreamRecorder()
		log := streamTest{config: sse(), handler: handle(func(res *common.HttpEventResponse) {
			s, err := res.Stream(common.HttpStreamOptions{})
			require.NoError(t, err)
			err = s.Send(map[string]any{"data": 12})
			require.ErrorContains(t, err, "HTTP body marshalling failed.")
			send(t, s, "ok")
		})}.serve(t, rec)

		require.Equal(t, []string{"data: ok\n\n"}, rec.chunks())
		// the script got the error, the request did not fail
		require.Empty(t, log.ValidationErrors)
	})

	t.Run("send fails after the client disconnected", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		streamTest{config: sse(), ctx: ctx, handler: handle(func(res *common.HttpEventResponse) {
			s, err := res.Stream(common.HttpStreamOptions{})
			require.NoError(t, err)
			cancel()
			require.EqualError(t, s.Send(map[string]any{"data": "x"}), "client closed the stream")
		})}.serve(t, newStreamRecorder())
	})

	t.Run("send fails after the handlers returned", func(t *testing.T) {
		var stream common.HttpStream
		rec := newStreamRecorder()
		streamTest{config: sse(), handler: handle(func(res *common.HttpEventResponse) {
			var err error
			stream, err = res.Stream(common.HttpStreamOptions{})
			require.NoError(t, err)
		})}.serve(t, rec)

		require.EqualError(t, stream.Send(map[string]any{"data": "late"}), "client closed the stream")
		require.Empty(t, rec.chunks())
	})

	t.Run("stream cannot be started after the handlers returned", func(t *testing.T) {
		var late func(common.HttpStreamOptions) (common.HttpStream, error)
		rec := newStreamRecorder()
		streamTest{config: sse(), handler: handle(func(res *common.HttpEventResponse) {
			late = res.Stream
		})}.serve(t, rec)

		_, err := late(common.HttpStreamOptions{})
		require.EqualError(t, err, "client closed the stream")
	})

	t.Run("send from another goroutine while the handler returns", func(t *testing.T) {
		rec := newStreamRecorder()
		var wg sync.WaitGroup
		streamTest{config: sse(), handler: handle(func(res *common.HttpEventResponse) {
			s, err := res.Stream(common.HttpStreamOptions{})
			require.NoError(t, err)
			wg.Add(1)
			go func() {
				defer wg.Done()
				for s.Send(map[string]any{"data": "x"}) == nil {
				}
			}()
			time.Sleep(10 * time.Millisecond)
		})}.serve(t, rec)

		// the goroutine ends because the stream was closed, without writing after the handler
		wg.Wait()
		rec.mu.Lock()
		defer rec.mu.Unlock()
		require.NotEmpty(t, rec.steps)
	})

	t.Run("rebuild after stream is ignored with a warning", func(t *testing.T) {
		logrus.SetOutput(io.Discard)
		hook := test.NewGlobal()
		rec := newStreamRecorder()
		streamTest{config: sse(), handler: handle(func(res *common.HttpEventResponse) {
			res.Headers["X-Foo"] = "bar"
			_, err := res.Stream(common.HttpStreamOptions{})
			require.NoError(t, err)
			res.Rebuild(http.StatusCreated, "")
			require.Equal(t, http.StatusOK, res.StatusCode)
			require.Equal(t, "bar", res.Headers["X-Foo"])
		})}.serve(t, rec)

		require.Contains(t, warnings(hook), "response already streaming, rebuild ignored")
	})

	t.Run("status code and header changes after stream are ignored with a warning", func(t *testing.T) {
		logrus.SetOutput(io.Discard)
		hook := test.NewGlobal()
		rec := newStreamRecorder()
		streamTest{config: sse(), handler: handle(func(res *common.HttpEventResponse) {
			_, err := res.Stream(common.HttpStreamOptions{})
			require.NoError(t, err)
			res.StatusCode = http.StatusCreated
			res.Headers["X-Late"] = "yes"
		})}.serve(t, rec)

		require.Equal(t, http.StatusOK, rec.status)
		require.Empty(t, rec.header.Get("X-Late"))
		w := warnings(hook)
		require.Contains(t, w, "response already streaming, statusCode change ignored")
		require.Contains(t, w, "response already streaming, headers change ignored")
	})

	t.Run("no warning without changes", func(t *testing.T) {
		logrus.SetOutput(io.Discard)
		hook := test.NewGlobal()
		streamTest{config: sse(), handler: handle(func(res *common.HttpEventResponse) {
			_, err := res.Stream(common.HttpStreamOptions{})
			require.NoError(t, err)
		})}.serve(t, newStreamRecorder())
		require.Empty(t, warnings(hook))
	})

	t.Run("streaming flag", func(t *testing.T) {
		var before, after bool
		streamTest{config: sse(), handler: handle(func(res *common.HttpEventResponse) {
			before = res.Streaming
			_, _ = res.Stream(common.HttpStreamOptions{})
			after = res.Streaming
		})}.serve(t, newStreamRecorder())
		require.False(t, before)
		require.True(t, after)
	})
}

func TestHandler_Stream_ContentSchema(t *testing.T) {
	chunk := schematest.New("object",
		schematest.WithProperty("content", schematest.New("string")),
		schematest.WithRequired("content"),
	)
	itemSchema := schematest.New("object",
		schematest.WithProperty("event", schematest.New("string")),
		schematest.WithProperty("data", schematest.New("string",
			schematest.WithContentMediaType("application/json"),
			schematest.WithContentSchema(chunk),
		)),
		schematest.WithRequired("data"),
	)

	t.Run("generated items have JSON data", func(t *testing.T) {
		rec := newStreamRecorder()
		streamTest{config: streamConfig("3.2", "text/event-stream", openapitest.WithItemSchema(itemSchema))}.serve(t, rec)

		chunks := rec.chunks()
		require.Len(t, chunks, 5)
		for _, c := range chunks {
			var data string
			for _, line := range strings.Split(c, "\n") {
				if strings.HasPrefix(line, "data: ") {
					data = strings.TrimPrefix(line, "data: ")
				}
			}
			var v map[string]any
			require.NoError(t, json.Unmarshal([]byte(data), &v), c)
			require.Contains(t, v, "content")
		}
	})

	t.Run("example with object data is written as JSON", func(t *testing.T) {
		rec := newStreamRecorder()
		streamTest{config: streamConfig("3.2", "text/event-stream",
			openapitest.WithItemSchema(itemSchema),
			examples(map[string]any{"event": "chunk", "data": map[string]any{"content": "Hi"}}),
		)}.serve(t, rec)

		require.Equal(t, []string{"event: chunk\ndata: {\"content\":\"Hi\"}\n\n"}, rec.chunks())
	})

	t.Run("send with object data", func(t *testing.T) {
		rec := newStreamRecorder()
		streamTest{config: streamConfig("3.2", "text/event-stream", openapitest.WithItemSchema(itemSchema)),
			handler: func(_ *common.HttpEventRequest, res *common.HttpEventResponse) []*common.Action {
				s, err := res.Stream(common.HttpStreamOptions{})
				require.NoError(t, err)
				require.NoError(t, s.Send(map[string]any{"data": map[string]any{"content": "Hi"}}))
				err = s.Send(map[string]any{"data": map[string]any{"foo": "bar"}})
				require.ErrorContains(t, err, "HTTP body marshalling failed.")
				return nil
			},
		}.serve(t, rec)

		require.Equal(t, []string{"data: {\"content\":\"Hi\"}\n\n"}, rec.chunks())
	})
}

// noFlushWriter is a ResponseWriter that cannot flush and has no write deadline.
type noFlushWriter struct {
	header http.Header
	body   strings.Builder
}

func (w *noFlushWriter) Header() http.Header         { return w.header }
func (w *noFlushWriter) WriteHeader(int)             {}
func (w *noFlushWriter) Write(b []byte) (int, error) { return w.body.Write(b) }

func TestHandler_GeneratedStream_FlushNotSupported(t *testing.T) {
	logrus.SetOutput(io.Discard)
	hook := test.NewGlobal()
	rw := &noFlushWriter{header: http.Header{}}
	streamTest{config: streamConfig("3.2", "application/jsonl",
		openapitest.WithItemSchema(schematest.New("string")),
		examples("a", "b", "c"),
	)}.serve(t, rw)

	// the items are still written, the missing flush is reported once
	require.Equal(t, "\"a\"\n\"b\"\n\"c\"\n", rw.body.String())
	var n int
	for _, e := range hook.AllEntries() {
		if e.Level == logrus.WarnLevel && e.Message == "HTTP response does not support flushing, stream items are sent delayed" {
			n++
		}
	}
	require.Equal(t, 1, n)
}

func TestHandler_ScriptedStream_HandlerStillRunning(t *testing.T) {
	// A handler that runs on after its action failed (e.g. the event loop stopped) may still
	// change the response while the HTTP goroutine finishes the request.
	logrus.SetOutput(io.Discard)
	stop := make(chan struct{})
	var wg sync.WaitGroup
	rec := newStreamRecorder()
	streamTest{
		config: streamConfig("3.2", "text/event-stream",
			openapitest.WithItemSchema(eventSchema()),
			examples(map[string]any{"data": "generated"}),
		),
		handler: func(_ *common.HttpEventRequest, res *common.HttpEventResponse) []*common.Action {
			_, err := res.Stream(common.HttpStreamOptions{})
			require.NoError(t, err)
			wg.Add(1)
			go func() {
				defer wg.Done()
				for {
					select {
					case <-stop:
						return
					default:
						res.StatusCode++
						res.Headers["X-Count"] = res.StatusCode
					}
				}
			}()
			return []*common.Action{{Error: &common.Error{Message: "event loop stopped"}}}
		},
	}.serve(t, rec)
	close(stop)
	wg.Wait()

	require.Equal(t, http.StatusOK, rec.status)
}

// feedTest opens a feed: ServeHTTP of a feed blocks until the feed is closed, so it runs in its own goroutine.
type feedTest struct {
	config   *openapi.Config
	registry *openapi.FeedRegistry
	// overrides is the registry of overrides, default none
	overrides *openapi.OverrideRegistry
	// handler runs as the event handler of the request, it must call res.Stream
	handler func(res *common.HttpEventResponse) []*common.Action
	// target is the URL of the request, default http://localhost/chat
	target string
	// servicePath is the base path of the server, default none
	servicePath string
	// index is the search index of the event store, default none
	index search.Index
}

// countingIndex counts how often a document is added to the index: once for every push and every update.
type countingIndex struct{ adds atomic.Int32 }

func (i *countingIndex) Add(string, any) { i.adds.Add(1) }
func (i *countingIndex) Delete(string)   {}

type openFeed struct {
	rec    *streamRecorder
	cancel context.CancelFunc
	// done is closed when ServeHTTP returned
	done chan struct{}
	sm   *events.StoreManager
}

// open starts the request and returns once the event handler has returned.
func (ft feedTest) open(t *testing.T) *openFeed {
	t.Helper()
	logrus.SetOutput(io.Discard)
	var idx search.Index = &index{}
	if ft.index != nil {
		idx = ft.index
	}
	sm := newStreamStoreManager(idx, 1000)
	ran := make(chan struct{})
	h := openapi.NewHandler(ft.config, ft.eventHandler(ran), sm, openapi.WithFeeds(ft.registry), openapi.WithOverrides(ft.overrides))

	target := ft.target
	if target == "" {
		target = "http://localhost/chat"
	}
	// the HTTP server stores the start of the request, the duration is measured from it
	ctx, cancel := context.WithCancel(context.WithValue(context.Background(), "time", time.Now()))
	if ft.servicePath != "" {
		ctx = context.WithValue(ctx, "servicePath", ft.servicePath)
	}
	r := httptest.NewRequest("GET", target, nil).WithContext(ctx)
	f := &openFeed{rec: newStreamRecorder(), cancel: cancel, done: make(chan struct{}), sm: sm}
	t.Cleanup(cancel)
	go func() {
		defer close(f.done)
		h.ServeHTTP(f.rec, r)
	}()
	select {
	case <-ran:
	case <-time.After(5 * time.Second):
		require.Fail(t, "event handler was not called")
	}
	return f
}

// eventHandler closes ran when the handler has returned, so open and the test see what it did.
func (ft feedTest) eventHandler(ran chan struct{}) enginetest.HttpEventHandlerFunc {
	return func(_ *common.HttpEventRequest, res *common.HttpEventResponse) []*common.Action {
		defer close(ran)
		return ft.handler(res)
	}
}

func (f *openFeed) requireOpenFor(t *testing.T, d time.Duration) {
	t.Helper()
	select {
	case <-f.done:
		require.Fail(t, "feed was closed")
	case <-time.After(d):
	}
}

func (f *openFeed) requireClosed(t *testing.T) {
	t.Helper()
	select {
	case <-f.done:
	case <-time.After(5 * time.Second):
		require.Fail(t, "feed was not closed")
	}
}

// openLog returns the log from the event store while the feed is open.
func (f *openFeed) openLog(t *testing.T) *openapi.HttpLog {
	t.Helper()
	logs := requestEvents(f.sm)
	require.Len(t, logs, 1)
	return logs[0].Data.(*openapi.HttpLog)
}

func (f *openFeed) log(t *testing.T) *openapi.HttpLog {
	t.Helper()
	f.requireClosed(t)
	return f.openLog(t)
}

// messages returns the logged messages of the feed, oldest first.
func (f *openFeed) messages(t *testing.T) []openapi.HttpStreamEvent {
	t.Helper()
	logs := requestEvents(f.sm)
	require.Len(t, logs, 1)
	var messages []openapi.HttpStreamEvent
	for _, e := range streamMessagesOf(f.sm, logs[0].Id) {
		messages = append(messages, *e.Data.(*openapi.HttpStreamEvent))
	}
	return messages
}

func TestHandler_Feed(t *testing.T) {
	cfg := func() *openapi.Config {
		return streamConfig("3.2", "text/event-stream",
			openapitest.WithItemSchema(eventSchema()),
			examples(map[string]any{"data": "generated"}),
		)
	}
	push := func(t *testing.T, reg *openapi.FeedRegistry, cfg *openapi.Config, data string) int {
		t.Helper()
		count, err := reg.Send(cfg, "/chat", map[string]any{"data": data})
		require.NoError(t, err)
		return count
	}
	keepOpen := func(res *common.HttpEventResponse) common.HttpStream {
		s, err := res.Stream(common.HttpStreamOptions{KeepOpen: true})
		if err != nil {
			panic(err)
		}
		return s
	}

	t.Run("stays open after the handler returned and receives pushed items", func(t *testing.T) {
		c, reg := cfg(), openapi.NewFeedRegistry()
		f := feedTest{config: c, registry: reg, handler: func(res *common.HttpEventResponse) []*common.Action {
			require.NoError(t, keepOpen(res).Send(map[string]any{"data": "hello"}))
			return nil
		}}.open(t)

		f.requireOpenFor(t, 100*time.Millisecond)
		require.Equal(t, 1, push(t, reg, c, "pushed"))
		require.Equal(t, []string{"data: hello\n\n", "data: pushed\n\n"}, f.rec.chunks())
	})

	t.Run("send in the handler already reaches the feed", func(t *testing.T) {
		c, reg := cfg(), openapi.NewFeedRegistry()
		var count int
		feedTest{config: c, registry: reg, handler: func(res *common.HttpEventResponse) []*common.Action {
			keepOpen(res)
			count = push(t, reg, c, "self")
			return nil
		}}.open(t).cancel()

		require.Equal(t, 1, count)
	})

	t.Run("closes when the client goes away and is removed from the registry", func(t *testing.T) {
		c, reg := cfg(), openapi.NewFeedRegistry()
		f := feedTest{config: c, registry: reg, handler: func(res *common.HttpEventResponse) []*common.Action {
			keepOpen(res)
			return nil
		}}.open(t)
		f.requireOpenFor(t, 50*time.Millisecond)

		f.cancel()
		f.requireClosed(t)
		require.Equal(t, 0, push(t, reg, c, "late"))
		require.Empty(t, f.rec.chunks())
	})

	t.Run("duration is set when the feed closes", func(t *testing.T) {
		c, reg := cfg(), openapi.NewFeedRegistry()
		f := feedTest{config: c, registry: reg, handler: func(res *common.HttpEventResponse) []*common.Action {
			keepOpen(res)
			return nil
		}}.open(t)
		time.Sleep(100 * time.Millisecond)
		f.cancel()

		require.GreaterOrEqual(t, f.log(t).Duration, int64(90))
	})

	t.Run("without keepOpen the stream ends with the handler", func(t *testing.T) {
		c, reg := cfg(), openapi.NewFeedRegistry()
		f := feedTest{config: c, registry: reg, handler: func(res *common.HttpEventResponse) []*common.Action {
			s, err := res.Stream(common.HttpStreamOptions{})
			require.NoError(t, err)
			require.NoError(t, s.Send(map[string]any{"data": "one"}))
			return nil
		}}.open(t)

		f.requireClosed(t)
		require.Equal(t, 0, push(t, reg, c, "late"))
	})

	t.Run("content type that does not support streaming", func(t *testing.T) {
		c, reg := streamConfig("3.2", "application/json", openapitest.WithSchema(schematest.New("string"))), openapi.NewFeedRegistry()
		var err error
		feedTest{config: c, registry: reg, handler: func(res *common.HttpEventResponse) []*common.Action {
			_, err = res.Stream(common.HttpStreamOptions{KeepOpen: true})
			return nil
		}}.open(t).requireClosed(t)

		require.EqualError(t, err, "response content type application/json does not support streaming")
	})

	t.Run("a later call with keepOpen turns a finite stream into a feed", func(t *testing.T) {
		c, reg := cfg(), openapi.NewFeedRegistry()
		var s1, s2 common.HttpStream
		f := feedTest{config: c, registry: reg, handler: func(res *common.HttpEventResponse) []*common.Action {
			s1, _ = res.Stream(common.HttpStreamOptions{})
			s2 = keepOpen(res)
			return nil
		}}.open(t)

		f.requireOpenFor(t, 100*time.Millisecond)
		require.Same(t, s1, s2)
		require.Equal(t, 1, push(t, reg, c, "pushed"))
	})

	t.Run("keepOpen false does not turn a feed back", func(t *testing.T) {
		c, reg := cfg(), openapi.NewFeedRegistry()
		f := feedTest{config: c, registry: reg, handler: func(res *common.HttpEventResponse) []*common.Action {
			keepOpen(res)
			_, err := res.Stream(common.HttpStreamOptions{KeepOpen: false})
			require.NoError(t, err)
			return nil
		}}.open(t)

		f.requireOpenFor(t, 100*time.Millisecond)
		require.Equal(t, 1, push(t, reg, c, "pushed"))
	})

	t.Run("a failed handler leaves the feed open", func(t *testing.T) {
		c, reg := cfg(), openapi.NewFeedRegistry()
		f := feedTest{config: c, registry: reg, handler: func(res *common.HttpEventResponse) []*common.Action {
			keepOpen(res)
			return []*common.Action{{Error: &common.Error{Message: "boom"}}}
		}}.open(t)

		f.requireOpenFor(t, 100*time.Millisecond)
		require.Equal(t, 1, push(t, reg, c, "pushed"))
	})

	t.Run("query and server base path are not part of the feed path", func(t *testing.T) {
		c, reg := cfg(), openapi.NewFeedRegistry()
		feedTest{
			config: c, registry: reg,
			target:      "http://localhost/api/v1/chat/?topic=a",
			servicePath: "/api/v1",
			handler: func(res *common.HttpEventResponse) []*common.Action {
				keepOpen(res)
				return nil
			}}.open(t).requireOpenFor(t, 50*time.Millisecond)

		require.Equal(t, 1, push(t, reg, c, "pushed"))
	})

	t.Run("an idle feed is not affected by the write timeout", func(t *testing.T) {
		restore := openapi.SetStreamWriteTimeout(50 * time.Millisecond)
		defer restore()
		c, reg := cfg(), openapi.NewFeedRegistry()
		h := openapi.NewHandler(c, enginetest.HttpEventHandlerFunc(func(_ *common.HttpEventRequest, res *common.HttpEventResponse) []*common.Action {
			keepOpen(res)
			return nil
		}), events.NewStoreManager(&index{}), openapi.WithFeeds(reg))
		served := make(chan struct{})
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer close(served)
			require.Nil(t, h.ServeHTTP(w, r))
		}))
		defer srv.Close()

		res, err := http.Get(srv.URL + "/chat")
		require.NoError(t, err)
		defer res.Body.Close()
		time.Sleep(200 * time.Millisecond)

		require.Equal(t, 1, push(t, reg, c, "after idle"))
		buf := make([]byte, len("data: after idle\n\n"))
		_, err = io.ReadFull(res.Body, buf)
		require.NoError(t, err)
		require.Equal(t, "data: after idle\n\n", string(buf))

		// like HttpServer.Stop: closing the server cancels the request contexts
		require.NoError(t, srv.Config.Close())
		select {
		case <-served:
		case <-time.After(5 * time.Second):
			require.Fail(t, "feed is still open after the server was closed")
		}
	})
}

func TestHandler_Feed_Log(t *testing.T) {
	cfg := func() *openapi.Config {
		return streamConfig("3.2", "text/event-stream",
			openapitest.WithItemSchema(eventSchema()),
			examples(map[string]any{"data": "generated"}),
		)
	}
	open := func(t *testing.T, idx *countingIndex, c *openapi.Config, reg *openapi.FeedRegistry) *openFeed {
		return feedTest{config: c, registry: reg, index: idx, handler: func(res *common.HttpEventResponse) []*common.Action {
			s, err := res.Stream(common.HttpStreamOptions{KeepOpen: true})
			require.NoError(t, err)
			require.NoError(t, s.Send(map[string]any{"data": "hello"}))
			return nil
		}}.open(t)
	}

	t.Run("the entry exists while the feed is open", func(t *testing.T) {
		c := cfg()
		f := open(t, &countingIndex{}, c, openapi.NewFeedRegistry())

		l := f.openLog(t).Snapshot()
		require.True(t, l.Open)
		require.Equal(t, int64(0), l.Duration)
		require.Equal(t, http.StatusOK, l.Response.StatusCode)
		require.Equal(t, "text/event-stream", l.Response.Headers["Content-Type"])
		require.Equal(t, "no-cache", l.Response.Headers["Cache-Control"])
		require.Equal(t, 1, l.Response.EventCount)
		require.Equal(t, "hello", f.messages(t)[0].Data)
	})

	t.Run("the entry is marked as open in JSON", func(t *testing.T) {
		f := open(t, &countingIndex{}, cfg(), openapi.NewFeedRegistry())

		b, err := json.Marshal(f.openLog(t).Snapshot())
		require.NoError(t, err)
		require.Contains(t, string(b), `"open":true`)
	})

	t.Run("pushed items are added to the entry and logged as messages, not indexed", func(t *testing.T) {
		c, reg, idx := cfg(), openapi.NewFeedRegistry(), &countingIndex{}
		f := open(t, idx, c, reg)
		// published at start and indexed again when the handler returned, because the trace
		// then has the handler and response steps. Items are no reason to index the entry again.
		require.Eventually(t, func() bool { return idx.adds.Load() == 2 }, 2*time.Second, 5*time.Millisecond)

		_, err := reg.Send(c, "/chat", map[string]any{"data": "pushed"})
		require.NoError(t, err)

		l := f.openLog(t).Snapshot()
		require.Equal(t, 2, l.Response.EventCount)
		messages := f.messages(t)
		require.Len(t, messages, 2)
		require.Equal(t, "pushed", messages[1].Data)
		require.Equal(t, 2, messages[1].Index)
		require.Equal(t, "data: hello\n\ndata: pushed\n\n", l.Response.Body)
		require.Equal(t, len(l.Response.Body), l.Response.Size)
		require.Equal(t, int32(2), idx.adds.Load())
	})

	t.Run("the feed is published once", func(t *testing.T) {
		f := open(t, &countingIndex{}, cfg(), openapi.NewFeedRegistry())
		f.cancel()
		f.requireClosed(t)

		require.Len(t, requestEvents(f.sm), 1)
	})

	t.Run("duration is set and open is cleared when the feed closes", func(t *testing.T) {
		idx := &countingIndex{}
		f := open(t, idx, cfg(), openapi.NewFeedRegistry())
		time.Sleep(100 * time.Millisecond)
		before := idx.adds.Load()
		f.cancel()
		l := f.log(t).Snapshot()

		require.False(t, l.Open)
		require.GreaterOrEqual(t, l.Duration, int64(90))
		b, err := json.Marshal(l)
		require.NoError(t, err)
		require.NotContains(t, string(b), `"open"`)
		require.Equal(t, before+1, idx.adds.Load(), "closing updates the index")
	})

	t.Run("actions of the handler are shown while the feed is open", func(t *testing.T) {
		idx := &countingIndex{}
		f := feedTest{config: cfg(), registry: openapi.NewFeedRegistry(), index: idx, handler: func(res *common.HttpEventResponse) []*common.Action {
			_, err := res.Stream(common.HttpStreamOptions{KeepOpen: true})
			require.NoError(t, err)
			return []*common.Action{{Error: &common.Error{Message: "boom"}}}
		}}.open(t)

		// the event handler returned, ServeHTTP sets the actions right after and updates the index
		require.Eventually(t, func() bool { return idx.adds.Load() == 2 }, 2*time.Second, 5*time.Millisecond)
		require.Eventually(t, func() bool {
			return len(f.openLog(t).Snapshot().Actions) == 1
		}, 2*time.Second, 5*time.Millisecond)
		require.Equal(t, "boom", f.openLog(t).Snapshot().Actions[0].Error.Message)
		f.requireOpenFor(t, 50*time.Millisecond)
	})

	t.Run("a later send of the retained stream reaches the client and the log", func(t *testing.T) {
		retained := make(chan common.HttpStream, 1)
		f := feedTest{config: cfg(), registry: openapi.NewFeedRegistry(), handler: func(res *common.HttpEventResponse) []*common.Action {
			s, err := res.Stream(common.HttpStreamOptions{KeepOpen: true})
			require.NoError(t, err)
			retained <- s
			return nil
		}}.open(t)

		require.NoError(t, (<-retained).Send(map[string]any{"data": "later"}))

		require.Contains(t, f.rec.body(), "data: later")
		require.Equal(t, 1, f.openLog(t).Snapshot().Response.EventCount)
		require.Equal(t, "later", f.messages(t)[0].Data)
	})

	t.Run("a finite stream is published at start and indexed again when it ends", func(t *testing.T) {
		logrus.SetOutput(io.Discard)
		idx := &countingIndex{}
		sm := newStreamStoreManager(idx, 1000)
		h := openapi.NewHandler(cfg(), enginetest.HttpEventHandlerFunc(func(_ *common.HttpEventRequest, res *common.HttpEventResponse) []*common.Action {
			s, err := res.Stream(common.HttpStreamOptions{})
			require.NoError(t, err)
			require.NoError(t, s.Send(map[string]any{"data": "one"}))
			return nil
		}), sm)

		require.Nil(t, h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "http://localhost/chat", nil)))

		logs := requestEvents(sm)
		require.Len(t, logs, 1)
		require.False(t, logs[0].Data.(*openapi.HttpLog).Open)
		require.Equal(t, 1, logs[0].Data.(*openapi.HttpLog).Response.EventCount)
		// at start, when the handler returned (handler and response step) and when it ends
		require.Equal(t, int32(3), idx.adds.Load())
	})
}

func TestHandler_Stream_Trace(t *testing.T) {
	streamTrace := func(t *testing.T, config *openapi.Config, handler enginetest.HttpEventHandlerFunc) []openapi.TraceStep {
		return streamTest{config: config, handler: handler}.serve(t, newStreamRecorder()).Trace
	}
	lastStep := func(trace []openapi.TraceStep) openapi.TraceStep { return trace[len(trace)-1] }

	t.Run("generated items", func(t *testing.T) {
		trace := streamTrace(t, streamConfig("3.2", "text/event-stream", openapitest.WithItemSchema(eventSchema())), nil)

		require.Equal(t, []openapi.TraceStepKind{
			openapi.TraceOperation, openapi.TraceRequest, openapi.TraceStatus, openapi.TraceContentType,
			openapi.TraceData, openapi.TraceResponse,
		}, kinds(trace))
		data := step(t, trace, openapi.TraceData)
		require.Equal(t, "schema", data.Source)
		require.Equal(t, 5, data.Items)
		require.Equal(t, openapi.TraceStep{Kind: openapi.TraceResponse, Response: "200", ContentTypeSource: "negotiated", BodySource: "stream"}, lastStep(trace))
	})

	t.Run("items from examples", func(t *testing.T) {
		trace := streamTrace(t, streamConfig("3.2", "text/event-stream",
			openapitest.WithItemSchema(eventSchema()),
			examples(map[string]any{"data": "one"}, map[string]any{"data": "two"})), nil)

		data := step(t, trace, openapi.TraceData)
		require.Equal(t, "examples", data.Source)
		require.Equal(t, 2, data.Items)
	})

	t.Run("item from the example", func(t *testing.T) {
		trace := streamTrace(t, streamConfig("3.2", "text/event-stream",
			openapitest.WithItemSchema(eventSchema()),
			openapitest.WithExampleValue(map[string]any{"data": "one"})), nil)

		data := step(t, trace, openapi.TraceData)
		require.Equal(t, "example", data.Source)
		require.Equal(t, 1, data.Items)
	})

	t.Run("scripted stream has no data step", func(t *testing.T) {
		trace := streamTrace(t, streamConfig("3.2", "text/event-stream", openapitest.WithItemSchema(eventSchema())),
			func(_ *common.HttpEventRequest, res *common.HttpEventResponse) []*common.Action {
				s, err := res.Stream(common.HttpStreamOptions{})
				require.NoError(t, err)
				require.NoError(t, s.Send(map[string]any{"data": "hello"}))
				return nil
			})

		require.NotContains(t, kinds(trace), openapi.TraceData)
		require.Equal(t, openapi.TraceStep{Kind: openapi.TraceResponse, Response: "200", ContentTypeSource: "negotiated", BodySource: "stream"}, lastStep(trace))
	})

	t.Run("the trace of a feed is visible while it is open", func(t *testing.T) {
		feed, l := openFeedLog(t)
		defer feed.Close()

		trace := l.Snapshot().Trace

		require.Equal(t, openapi.TraceResponse, lastStep(trace).Kind)
		require.Equal(t, "stream", lastStep(trace).BodySource)
		require.True(t, l.Snapshot().Open)
	})

	t.Run("a handler that starts the stream says so", func(t *testing.T) {
		e := scriptEngine(t, `
app.http().get('/chat', (req, res) => {}, { tags: { name: 'before' } })
app.http().get('/chat', (req, res) => { res.stream().send({ data: 'hello' }) }, { tags: { name: 'start' } })
app.http().get('/chat', (req, res) => {}, { tags: { name: 'after' } })`)

		_, trace := serveTraced(t, streamConfig("3.2", "text/event-stream", openapitest.WithItemSchema(eventSchema())),
			httptest.NewRequest(http.MethodGet, "http://localhost/chat", nil), e)

		var started []string
		for _, s := range handlerSteps(trace) {
			if s.StartedStream {
				started = append(started, s.Tags["name"])
			}
		}
		require.Equal(t, []string{"start"}, started)
		require.Len(t, handlerSteps(trace), 3)
	})
}
