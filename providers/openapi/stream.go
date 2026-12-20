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
	"slices"
	"strings"
	"sync"
	"time"

	log "github.com/sirupsen/logrus"
)

const (
	// generatedItemCount and generatedItemInterval describe a stream without a script and without examples.
	generatedItemCount    = 5
	generatedItemInterval = 100 * time.Millisecond
)

// streamWriteTimeout limits how long a single item may take to reach the client. The deadline is
// set for every item, so an idle feed is not affected by it. It is a variable for tests only.
var streamWriteTimeout = 10 * time.Second

var errStreamClosed = errors.New("client closed the stream")

var (
	jsonContentType     = media.ParseContentType("application/json")
	recordSeparator     = []byte{0x1e}
	serverSentEventKeys = []string{"event", "id", "retry"}
)

// encodeStreamItem validates item against the item schema and returns the bytes that are
// written to the client for it (one SSE event, one JSON line or one JSON text sequence record)
// together with the item as it is listed in the log, without the offset.
func encodeStreamItem(ct media.ContentType, item any, itemSchema *schema.Schema) ([]byte, HttpStreamEvent, error) {
	switch ct.Key() {
	case "text/event-stream":
		return encodeServerSentEvent(item, itemSchema)
	case "application/jsonl", "application/x-ndjson":
		return encodeJsonItem(item, itemSchema, nil)
	case "application/json-seq":
		return encodeJsonItem(item, itemSchema, recordSeparator)
	}
	return nil, HttpStreamEvent{}, newNotStreamingError(ct)
}

// encodeJsonItem writes the JSON text of item as one line, after prefix if there is one.
func encodeJsonItem(item any, itemSchema *schema.Schema, prefix []byte) ([]byte, HttpStreamEvent, error) {
	b, err := marshalJson(item, itemSchema)
	if err != nil {
		return nil, HttpStreamEvent{}, err
	}
	return slices.Concat(prefix, b, []byte{'\n'}), HttpStreamEvent{Data: string(b)}, nil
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
func encodeServerSentEvent(item any, itemSchema *schema.Schema) ([]byte, HttpStreamEvent, error) {
	item, err := dataToJsonText(item, itemSchema)
	if err != nil {
		return nil, HttpStreamEvent{}, err
	}
	if _, err = (&parser.Parser{}).ParseWith(item, schema.ConvertToJsonSchema(itemSchema)); err != nil {
		return nil, HttpStreamEvent{}, newMarshalError(item, err)
	}
	// the item itself is written, so the keys of a nested object are sorted instead of in random order
	b, err := json.Marshal(item)
	if err != nil {
		return nil, HttpStreamEvent{}, newMarshalError(item, err)
	}
	var fields map[string]json.RawMessage
	if err = json.Unmarshal(b, &fields); err != nil {
		return nil, HttpStreamEvent{}, newMarshalError(item, fmt.Errorf("server-sent event must be an object"))
	}

	var event HttpStreamEvent
	lines := map[string]*string{"event": &event.Event, "id": &event.Id, "retry": &event.Retry}
	var sb strings.Builder
	for _, key := range serverSentEventKeys {
		if raw, ok := fields[key]; ok && !isJsonNull(raw) {
			*lines[key] = jsonText(raw)
			fmt.Fprintf(&sb, "%s: %s\n", key, *lines[key])
		}
	}
	if raw, ok := fields["data"]; ok && !isJsonNull(raw) {
		event.Data = normalizeNewlines(jsonText(raw))
		for _, line := range strings.Split(event.Data, "\n") {
			fmt.Fprintf(&sb, "data: %s\n", line)
		}
	}
	sb.WriteString("\n")
	return []byte(sb.String()), event, nil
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
	// log receives status code, headers, the sent text (capped at defaultBodyLimit), the size of
	// all sent bytes and the events that fit into the same limit; may be nil
	log *HttpLog

	mu     sync.Mutex
	closed bool
	// started is when status code and headers were committed, the offsets of the events count from it
	started time.Time
	// eventsFull is set by the first item that does not fit into the log, later items are not
	// listed either so that the events have no gap
	eventsFull bool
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
	s.log = logHttp
	s.commit(statusCode)
	return s
}

// commit sends status code and headers to the client.
func (s *responseStream) commit(status int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.started = time.Now()
	if s.contentType.Key() == "text/event-stream" && s.rw.Header().Get("Cache-Control") == "" {
		s.rw.Header().Set("Cache-Control", "no-cache")
	}
	if status > 0 {
		s.rw.WriteHeader(status)
	}
	s.flush()
	if s.log != nil {
		s.log.modify(func() {
			if status > 0 {
				s.log.Response.StatusCode = status
			}
			s.log.Response.addMissingHeaders(s.rw.Header())
		})
	}
}

// Send writes one item to the client. Errors from the item itself (it does not match the
// item schema) leave the stream open, all other errors mean the client is gone.
func (s *responseStream) Send(item any) error {
	b, event, err := s.prepare(item)
	if err != nil {
		return err
	}
	return s.write(b, event)
}

// prepare validates and encodes an item without writing it. It needs no lock, so a sender can
// check an item for many streams before any of them receives it.
func (s *responseStream) prepare(item any) ([]byte, HttpStreamEvent, error) {
	return encodeStreamItem(s.contentType, item, s.itemSchema)
}

// write sends an item that prepare has encoded and adds it to the log.
func (s *responseStream) write(b []byte, event HttpStreamEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed || s.ctx.Err() != nil {
		s.closed = true
		return errStreamClosed
	}

	// not every ResponseWriter supports deadlines, the stream then relies on the client's context
	_ = s.ctrl.SetWriteDeadline(time.Now().Add(streamWriteTimeout))
	if _, err := s.rw.Write(b); err != nil {
		log.Debugf("write stream item failed: %v", err)
		s.closed = true
		s.clearWriteDeadline()
		return errStreamClosed
	}
	s.flush()
	s.logItem(b, event)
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

// logItem adds a sent item to the log and, if the log is published already, updates it in the
// event store. It must be called with the lock held.
func (s *responseStream) logItem(sent []byte, event HttpStreamEvent) {
	if s.log == nil {
		return
	}
	s.log.modify(func() {
		response := s.log.Response
		if !s.eventsFull && len(response.Body)+len(sent) <= defaultBodyLimit {
			event.Offset = time.Since(s.started).Milliseconds()
			response.Events = append(response.Events, event)
		} else {
			s.eventsFull = true
		}
		response.Size += len(sent)
		if remaining := defaultBodyLimit - len(response.Body); remaining > 0 {
			response.Body += truncate(string(sent), remaining)
		}
	})
	s.log.republish()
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
