package openapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"mokapi/lib"
	"mokapi/media"
	"mokapi/providers/openapi/schema"
	"mokapi/schema/encoding"
	"mokapi/schema/json/parser"
	jsonSchema "mokapi/schema/json/schema"
	"net/http"
	"strings"
	"sync"
	"time"

	log "github.com/sirupsen/logrus"
)

const (
	// generatedItemCount and generatedItemInterval describe a stream without a script and without examples.
	generatedItemCount    = 5
	generatedItemInterval = 100 * time.Millisecond
	// streamWriteTimeout limits how long a single item may take to reach the client.
	streamWriteTimeout = 10 * time.Second
)

var errStreamClosed = errors.New("client closed the stream")

var (
	jsonContentType     = media.ParseContentType("application/json")
	recordSeparator     = []byte{0x1e}
	serverSentEventKeys = []string{"event", "id", "retry"}
)

// encodeStreamItem validates item against the item schema and returns the bytes that are
// written to the client for it: one SSE event, one JSON line or one JSON text sequence record.
func encodeStreamItem(ct media.ContentType, item any, itemSchema *schema.Schema) ([]byte, error) {
	switch ct.Key() {
	case "text/event-stream":
		return encodeServerSentEvent(item, itemSchema)
	case "application/jsonl", "application/x-ndjson":
		b, err := marshalJson(item, itemSchema)
		if err != nil {
			return nil, err
		}
		return append(b, '\n'), nil
	case "application/json-seq":
		b, err := marshalJson(item, itemSchema)
		if err != nil {
			return nil, err
		}
		return append(append(recordSeparator, b...), '\n'), nil
	}
	return nil, newNotStreamingError(ct)
}

func newNotStreamingError(ct media.ContentType) error {
	return fmt.Errorf("response content type %v does not support streaming", ct.Key())
}

func marshalJson(item any, itemSchema *schema.Schema) ([]byte, error) {
	b, err := itemSchema.Marshal(item, jsonContentType)
	if err != nil {
		return nil, newMarshalError(item, err)
	}
	return b, nil
}

// encodeServerSentEvent writes the fields event, id, retry and data of an event object. A string
// data is written as is, one "data:" line per line of text, any other value as JSON.
func encodeServerSentEvent(item any, itemSchema *schema.Schema) ([]byte, error) {
	item, err := dataToJsonText(item, itemSchema)
	if err != nil {
		return nil, err
	}
	if _, err = (&parser.Parser{}).ParseWith(item, schema.ConvertToJsonSchema(itemSchema)); err != nil {
		return nil, newMarshalError(item, err)
	}
	// the item itself is written, so the keys of a nested object are sorted instead of in random order
	b, err := json.Marshal(item)
	if err != nil {
		return nil, newMarshalError(item, err)
	}
	var fields map[string]json.RawMessage
	if err = json.Unmarshal(b, &fields); err != nil {
		return nil, newMarshalError(item, fmt.Errorf("server-sent event must be an object"))
	}

	var sb strings.Builder
	for _, key := range serverSentEventKeys {
		if raw, ok := fields[key]; ok && !isJsonNull(raw) {
			fmt.Fprintf(&sb, "%s: %s\n", key, jsonText(raw))
		}
	}
	if raw, ok := fields["data"]; ok && !isJsonNull(raw) {
		for _, line := range strings.Split(normalizeNewlines(jsonText(raw)), "\n") {
			fmt.Fprintf(&sb, "data: %s\n", line)
		}
	}
	sb.WriteString("\n")
	return []byte(sb.String()), nil
}

// dataToJsonText replaces a non-string data of an event by its JSON text, if the schema of data
// describes JSON text with contentSchema. The data is validated against contentSchema, the
// event with the JSON text against the item schema.
func dataToJsonText(item any, itemSchema *schema.Schema) (any, error) {
	event, ok := item.(map[string]any)
	if !ok {
		return item, nil
	}
	data := event["data"]
	if _, isText := data.(string); data == nil || isText {
		return item, nil
	}

	var dataSchema *jsonSchema.Schema
	if js := schema.ConvertToJsonSchema(itemSchema); js != nil {
		dataSchema = js.Properties.Get("data")
	}
	if !dataSchema.IsJsonContent() {
		return item, nil
	}
	b, err := encoding.NewEncoder(dataSchema.ContentSchema).Write(data, jsonContentType)
	if err != nil {
		return nil, newMarshalError(item, err)
	}
	withText := maps.Clone(event)
	withText["data"] = string(b)
	return withText, nil
}

// jsonText returns a JSON string as plain text and any other JSON value in its compact JSON form.
func jsonText(raw json.RawMessage) string {
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, raw); err != nil {
		return string(raw)
	}
	return compact.String()
}

func isJsonNull(raw json.RawMessage) bool {
	return string(raw) == "null"
}

func normalizeNewlines(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

// newMarshalError is the error for a body or an item that does not match its schema.
func newMarshalError(body any, err error) error {
	return fmt.Errorf("HTTP body marshalling failed.\n\nBody: %v\n\n%w", lib.PrettyPrint(body), err)
}

// responseStream writes the items of a streaming response. Every item is validated, encoded,
// written and flushed on its own. It is safe for concurrent use and rejects items once
// the client is gone or the stream is closed.
type responseStream struct {
	rw          http.ResponseWriter
	ctrl        *http.ResponseController
	ctx         context.Context
	contentType media.ContentType
	itemSchema  *schema.Schema
	// logResponse receives the sent text, capped at defaultBodyLimit, and the size of all sent bytes; may be nil
	logResponse *HttpResponseLog

	mu     sync.Mutex
	closed bool
	// flushNotSupported is set once the missing flush support has been logged
	flushNotSupported bool
}

// startResponseStream commits status code and headers and returns the stream that writes the items.
func startResponseStream(rw http.ResponseWriter, r *http.Request, logHttp *HttpLog, contentType media.ContentType, mediaType *MediaType, statusCode int) *responseStream {
	s := &responseStream{
		rw:          rw,
		ctrl:        http.NewResponseController(rw),
		ctx:         r.Context(),
		contentType: contentType,
		itemSchema:  mediaType.StreamItemSchema(),
	}
	if logHttp != nil {
		s.logResponse = logHttp.Response
	}
	s.commit(statusCode)
	return s
}

// commit sends status code and headers to the client.
func (s *responseStream) commit(status int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.contentType.Key() == "text/event-stream" && s.rw.Header().Get("Cache-Control") == "" {
		s.rw.Header().Set("Cache-Control", "no-cache")
	}
	if status > 0 {
		s.rw.WriteHeader(status)
		if s.logResponse != nil {
			s.logResponse.StatusCode = status
		}
	}
	s.flush()
}

// Send writes one item to the client. Errors from the item itself (it does not match the
// item schema) leave the stream open, all other errors mean the client is gone.
func (s *responseStream) Send(item any) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed || s.ctx.Err() != nil {
		s.closed = true
		return errStreamClosed
	}

	b, err := encodeStreamItem(s.contentType, item, s.itemSchema)
	if err != nil {
		return err
	}

	// not every ResponseWriter supports deadlines, the stream then relies on the client's context
	_ = s.ctrl.SetWriteDeadline(time.Now().Add(streamWriteTimeout))
	if _, err = s.rw.Write(b); err != nil {
		log.Debugf("write stream item failed: %v", err)
		s.closed = true
		s.clearWriteDeadline()
		return errStreamClosed
	}
	s.flush()
	s.record(b)
	return nil
}

// Close ends the stream, later items are rejected.
func (s *responseStream) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	s.clearWriteDeadline()
}

// clearWriteDeadline must be called with the lock held. The server does not reset the deadline
// for the next request on a reused connection, so it must not stay behind.
func (s *responseStream) clearWriteDeadline() {
	_ = s.ctrl.SetWriteDeadline(time.Time{})
}

// flush must be called with the lock held.
func (s *responseStream) flush() {
	if err := s.ctrl.Flush(); err != nil && errors.Is(err, http.ErrNotSupported) && !s.flushNotSupported {
		s.flushNotSupported = true
		log.Warn("HTTP response does not support flushing, stream items are sent delayed")
	}
}

func (s *responseStream) record(b []byte) {
	if s.logResponse == nil {
		return
	}
	s.logResponse.Size += len(b)
	if remaining := defaultBodyLimit - len(s.logResponse.Body); remaining > 0 {
		s.logResponse.Body += truncate(string(b), remaining)
	}
}

// sendAll writes the items at a fixed pace until the last one is sent or the stream is closed.
func (s *responseStream) sendAll(items []any, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for i, item := range items {
		if i > 0 {
			select {
			case <-ticker.C:
			case <-s.ctx.Done():
				return
			}
		}
		if err := s.Send(item); err != nil {
			if !errors.Is(err, errStreamClosed) {
				log.Errorf("stream item %v is invalid, stream ends: %v", i+1, err)
			}
			return
		}
	}
}
