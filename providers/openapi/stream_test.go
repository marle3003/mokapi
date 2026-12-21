package openapi

import (
	"mokapi/media"
	"mokapi/providers/openapi/schema"
	"mokapi/providers/openapi/schema/schematest"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEncodeStreamItem(t *testing.T) {
	chunk := schematest.New("object",
		schematest.WithProperty("content", schematest.New("string")),
		schematest.WithProperty("index", schematest.New("integer")),
	)
	sseEvent := schematest.New("object",
		schematest.WithProperty("event", schematest.New("string")),
		schematest.WithProperty("data", &schema.Schema{}),
		schematest.WithProperty("id", schematest.New("string")),
		schematest.WithProperty("retry", schematest.New("integer")),
	)

	testcases := []struct {
		name        string
		contentType string
		schema      *schema.Schema
		item        any
		exp         string
		// event is what the log records for the item, without offset
		event HttpStreamEvent
	}{
		{
			name:        "sse data",
			contentType: "text/event-stream",
			schema:      sseEvent,
			item:        map[string]any{"data": "hello"},
			exp:         "data: hello\n\n",
			event:       HttpStreamEvent{Data: "hello"},
		},
		{
			name:        "sse all fields",
			contentType: "text/event-stream",
			schema:      sseEvent,
			item:        map[string]any{"event": "chunk", "data": "hello", "id": "42", "retry": 3000},
			exp:         "event: chunk\nid: 42\nretry: 3000\ndata: hello\n\n",
			event:       HttpStreamEvent{Event: "chunk", Id: "42", Retry: "3000", Data: "hello"},
		},
		{
			name:        "sse with charset parameter",
			contentType: "text/event-stream; charset=utf-8",
			schema:      sseEvent,
			item:        map[string]any{"data": "hello"},
			exp:         "data: hello\n\n",
			event:       HttpStreamEvent{Data: "hello"},
		},
		{
			name:        "sse multi-line data",
			contentType: "text/event-stream",
			schema:      sseEvent,
			item:        map[string]any{"data": "first\nsecond\r\nthird"},
			exp:         "data: first\ndata: second\ndata: third\n\n",
			event:       HttpStreamEvent{Data: "first\nsecond\nthird"},
		},
		{
			name:        "sse object data as json",
			contentType: "text/event-stream",
			schema:      sseEvent,
			item:        map[string]any{"event": "chunk", "data": map[string]any{"content": "Hi", "index": 1}},
			exp:         "event: chunk\ndata: {\"content\":\"Hi\",\"index\":1}\n\n",
			event:       HttpStreamEvent{Event: "chunk", Data: `{"content":"Hi","index":1}`},
		},
		{
			name:        "sse number data as json",
			contentType: "text/event-stream",
			schema:      sseEvent,
			item:        map[string]any{"data": 12},
			exp:         "data: 12\n\n",
			event:       HttpStreamEvent{Data: "12"},
		},
		{
			name:        "sse event without data",
			contentType: "text/event-stream",
			schema:      sseEvent,
			item:        map[string]any{"event": "ping"},
			exp:         "event: ping\n\n",
			event:       HttpStreamEvent{Event: "ping"},
		},
		{
			name:        "jsonl",
			contentType: "application/jsonl",
			schema:      chunk,
			item:        map[string]any{"content": "Hi", "index": 1},
			exp:         "{\"content\":\"Hi\",\"index\":1}\n",
			event:       HttpStreamEvent{Data: `{"content":"Hi","index":1}`},
		},
		{
			name:        "ndjson",
			contentType: "application/x-ndjson",
			schema:      schematest.New("string"),
			item:        "Hi",
			exp:         "\"Hi\"\n",
			event:       HttpStreamEvent{Data: `"Hi"`},
		},
		{
			name:        "json-seq",
			contentType: "application/json-seq",
			schema:      chunk,
			item:        map[string]any{"content": "Hi", "index": 1},
			exp:         "\x1e{\"content\":\"Hi\",\"index\":1}\n",
			event:       HttpStreamEvent{Data: `{"content":"Hi","index":1}`},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			b, event, err := encodeStreamItem(media.ParseContentType(tc.contentType), tc.item, tc.schema)
			require.NoError(t, err)
			require.Equal(t, tc.exp, string(b))
			require.Equal(t, tc.event, event)
		})
	}
}

func TestEncodeStreamItem_Invalid(t *testing.T) {
	chunk := schematest.New("object", schematest.WithProperty("index", schematest.New("integer")))
	sseEvent := schematest.New("object", schematest.WithProperty("event", schematest.New("string")))

	testcases := []struct {
		name        string
		contentType string
		schema      *schema.Schema
		item        any
		exp         string
	}{
		{
			name:        "jsonl",
			contentType: "application/jsonl",
			schema:      chunk,
			item:        map[string]any{"index": "foo"},
			exp:         "HTTP body marshalling failed.\n\nBody: {\n  \"index\": \"foo\"\n}\n\nValidation error count 1:\n\t- #/index/type: invalid type, expected integer but got string",
		},
		{
			name:        "sse",
			contentType: "text/event-stream",
			schema:      sseEvent,
			item:        map[string]any{"event": 12},
			exp:         "HTTP body marshalling failed.\n\nBody: {\n  \"event\": 12\n}\n\nValidation error count 1:\n\t- #/event/type: invalid type, expected string but got integer",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			b, _, err := encodeStreamItem(media.ParseContentType(tc.contentType), tc.item, tc.schema)
			require.EqualError(t, err, tc.exp)
			require.Nil(t, b)
		})
	}
}

func TestEncodeStreamItem_NotAStreamingType(t *testing.T) {
	_, _, err := encodeStreamItem(media.ParseContentType("application/json"), "foo", schematest.New("string"))
	require.EqualError(t, err, "response content type application/json does not support streaming")
}

func TestEncodeStreamItem_ContentSchema(t *testing.T) {
	chunk := schematest.New("object",
		schematest.WithProperty("content", schematest.New("string")),
		schematest.WithProperty("index", schematest.New("integer")),
		schematest.WithRequired("content"),
	)
	jsonData := func(opts ...schematest.SchemaOptions) *schema.Schema {
		opts = append([]schematest.SchemaOptions{
			schematest.WithContentMediaType("application/json"),
			schematest.WithContentSchema(chunk),
		}, opts...)
		return schematest.New("string", opts...)
	}
	sseEvent := func(data *schema.Schema) *schema.Schema {
		return schematest.New("object",
			schematest.WithProperty("event", schematest.New("string")),
			schematest.WithProperty("data", data),
		)
	}
	ct := media.ParseContentType("text/event-stream")

	t.Run("object data is written as JSON", func(t *testing.T) {
		b, event, err := encodeStreamItem(ct, map[string]any{"event": "chunk", "data": map[string]any{"content": "Hi", "index": 1}}, sseEvent(jsonData()))
		require.NoError(t, err)
		require.Equal(t, "event: chunk\ndata: {\"content\":\"Hi\",\"index\":1}\n\n", string(b))
		// the log shows the JSON text that was sent
		require.Equal(t, HttpStreamEvent{Event: "chunk", Data: `{"content":"Hi","index":1}`}, event)
	})

	t.Run("JSON string data is written as is", func(t *testing.T) {
		b, _, err := encodeStreamItem(ct, map[string]any{"data": `{"content":"Hi"}`}, sseEvent(jsonData()))
		require.NoError(t, err)
		require.Equal(t, "data: {\"content\":\"Hi\"}\n\n", string(b))
	})

	t.Run("data that does not match contentSchema", func(t *testing.T) {
		item := map[string]any{"data": map[string]any{"index": "foo"}}
		b, _, err := encodeStreamItem(ct, item, sseEvent(jsonData()))
		require.Nil(t, b)
		require.Error(t, err)
		require.Contains(t, err.Error(), "HTTP body marshalling failed.")
		require.Contains(t, err.Error(), `"index": "foo"`)
		require.Contains(t, err.Error(), "Validation error count")
	})

	t.Run("JSON text must satisfy the keywords of the string", func(t *testing.T) {
		_, _, err := encodeStreamItem(ct, map[string]any{"data": map[string]any{"content": "Hi"}}, sseEvent(jsonData(schematest.WithMaxLength(5))))
		require.Error(t, err)
		require.Contains(t, err.Error(), "HTTP body marshalling failed.")
	})

	t.Run("object data without contentSchema is validated by the data schema", func(t *testing.T) {
		_, _, err := encodeStreamItem(ct, map[string]any{"data": map[string]any{"content": "Hi"}}, sseEvent(schematest.New("string")))
		require.Error(t, err)
	})

	t.Run("without item schema", func(t *testing.T) {
		b, _, err := encodeStreamItem(ct, map[string]any{"data": map[string]any{"content": "Hi"}}, nil)
		require.NoError(t, err)
		require.Equal(t, "data: {\"content\":\"Hi\"}\n\n", string(b))
	})

	t.Run("contentSchema is ignored for other media types than JSON", func(t *testing.T) {
		data := schematest.New("string",
			schematest.WithContentMediaType("text/plain"),
			schematest.WithContentSchema(chunk),
		)
		_, _, err := encodeStreamItem(ct, map[string]any{"data": map[string]any{"content": "Hi"}}, sseEvent(data))
		require.Error(t, err)
	})
}

// startTestStream commits a stream of the given content type and item schema on a recorder.
func startTestStream(t *testing.T, contentType string, itemSchema *schema.Schema) (*responseStream, *httptest.ResponseRecorder) {
	t.Helper()
	rec := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "http://localhost/chat", nil)
	mt := &MediaType{ItemSchema: itemSchema}
	return startResponseStream(rec, r, nil, media.ParseContentType(contentType), mt, http.StatusOK), rec
}

func TestResponseStream_Send(t *testing.T) {
	chunk := schematest.New("object", schematest.WithProperty("index", schematest.New("integer")))
	sseEvent := schematest.New("object",
		schematest.WithProperty("event", schematest.New("string")),
		schematest.WithProperty("data", schematest.New("string")),
	)

	testcases := []struct {
		name        string
		contentType string
		schema      *schema.Schema
		item        any
		exp         string
	}{
		{name: "sse", contentType: "text/event-stream", schema: sseEvent, item: map[string]any{"event": "a", "data": "b"}, exp: "event: a\ndata: b\n\n"},
		{name: "jsonl", contentType: "application/jsonl", schema: chunk, item: map[string]any{"index": 1}, exp: "{\"index\":1}\n"},
		{name: "json-seq", contentType: "application/json-seq", schema: chunk, item: map[string]any{"index": 1}, exp: "\x1e{\"index\":1}\n"},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			s, rec := startTestStream(t, tc.contentType, tc.schema)
			require.NoError(t, s.Send(tc.item))
			require.Equal(t, tc.exp, rec.Body.String())
		})
	}

	t.Run("invalid item is not written and the stream stays open", func(t *testing.T) {
		s, rec := startTestStream(t, "application/jsonl", chunk)
		require.Error(t, s.Send(map[string]any{"index": "foo"}))
		require.Empty(t, rec.Body.String())
		require.NoError(t, s.Send(map[string]any{"index": 2}))
		require.Equal(t, "{\"index\":2}\n", rec.Body.String())
	})
}

func TestResponseStream_PrepareAndWrite(t *testing.T) {
	chunk := schematest.New("object", schematest.WithProperty("index", schematest.New("integer")))

	t.Run("prepare writes nothing", func(t *testing.T) {
		s, rec := startTestStream(t, "application/jsonl", chunk)
		b, event, err := s.prepare(map[string]any{"index": 1})
		require.NoError(t, err)
		require.Equal(t, "{\"index\":1}\n", string(b))
		require.Equal(t, HttpStreamEvent{Data: "{\"index\":1}"}, event)
		require.Empty(t, rec.Body.String())
	})

	t.Run("prepare rejects an invalid item", func(t *testing.T) {
		s, _ := startTestStream(t, "application/jsonl", chunk)
		_, _, err := s.prepare(map[string]any{"index": "foo"})
		require.Error(t, err)
	})

	t.Run("write sends prepared bytes", func(t *testing.T) {
		s, rec := startTestStream(t, "application/jsonl", chunk)
		b, event, err := s.prepare(map[string]any{"index": 1})
		require.NoError(t, err)
		require.NoError(t, s.write(b, event))
		require.Equal(t, "{\"index\":1}\n", rec.Body.String())
	})

	t.Run("write to a closed stream", func(t *testing.T) {
		s, rec := startTestStream(t, "application/jsonl", chunk)
		b, event, err := s.prepare(map[string]any{"index": 1})
		require.NoError(t, err)
		s.Close()
		require.ErrorIs(t, s.write(b, event), errStreamClosed)
		require.Empty(t, rec.Body.String())
	})
}
