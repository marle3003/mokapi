package openapi

import (
	"context"
	"encoding/json"
	"maps"
	"mokapi/engine/common"
	"mokapi/lib"
	"mokapi/runtime/events"
	"net/http"
	"net/textproto"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"

	log "github.com/sirupsen/logrus"
)

const logKey = "http_log"
const defaultBodyLimit = 1024 << 10

// HttpLog is the log entry of an HTTP request. A request normally finishes before the entry is
// published. The entry of an open feed is published while the feed still writes to it, so after
// publishing it is changed with modify and read with Snapshot only.
type HttpLog struct {
	Request  *HttpRequestLog  `json:"request"`
	Response *HttpResponseLog `json:"response"`
	// Duration is 0 while the feed is open
	Duration int64 `json:"duration"`
	// Open is true while a feed that was published at connect is open
	Open       bool             `json:"open,omitempty"`
	Deprecated bool             `json:"deprecated"`
	Actions    []*common.Action `json:"actions"`
	Api        string           `json:"api"`
	Path       string           `json:"path"`
	ClientIP   string           `json:"clientIP"`
	// Script is the script that sent a webhook request
	Script string `json:"script,omitempty"`
	// Error is why a webhook request failed after it was sent
	Error string `json:"error,omitempty"`

	mu        sync.RWMutex
	publisher *logPublisher
}

// logPublisher pushes a log to the event store once and updates it there when it has changed
// after that.
type logPublisher struct {
	eh        events.Handler
	traits    events.Traits
	once      sync.Once
	published atomic.Bool
}

type HttpLogInfo struct {
	Url        string `json:"url"`
	StatusCode int    `json:"statusCode"`
	Duration   int64  `json:"duration"`
	Deprecated bool   `json:"deprecated"`
}

type HttpRequestLog struct {
	Method      string          `json:"method"`
	Url         string          `json:"url"`
	Parameters  []HttpParameter `json:"parameters,omitempty"`
	ContentType string          `json:"contentType,omitempty"`
	Body        string          `json:"body,omitempty"`
}

type HttpResponseLog struct {
	StatusCode int               `json:"statusCode"`
	Headers    map[string]string `json:"headers,omitempty"`
	Body       string            `json:"body,omitempty"`
	Size       int               `json:"size"`
	// Events lists the items of a streamed response in the order they were sent
	Events []HttpStreamEvent `json:"events,omitempty"`
}

// HttpStreamEvent is one item of a streamed response. Event, Id and Retry are fields of a
// server-sent event and only set if the event has them, Data is the text of the item without
// line feed or record separator.
type HttpStreamEvent struct {
	// Offset is the time in milliseconds since status code and headers were sent
	Offset int64  `json:"offset"`
	Event  string `json:"event,omitempty"`
	Id     string `json:"id,omitempty"`
	Retry  string `json:"retry,omitempty"`
	Data   string `json:"data,omitempty"`
}

type HttpParameter struct {
	Name  string  `json:"name"`
	Type  string  `json:"type"`
	Value string  `json:"value"`
	Raw   *string `json:"raw"`
}

func NewLogEventContext(r *http.Request, deprecated bool, traits events.Traits) (context.Context, error) {
	l := &HttpLog{
		Request: &HttpRequestLog{
			Method:      r.Method,
			Url:         lib.GetUrl(r),
			ContentType: r.Header.Get("Content-Type"),
		},
		Response:   &HttpResponseLog{Headers: make(map[string]string)},
		Deprecated: deprecated,
		Api:        traits.GetName(),
		Path:       traits.Get("path"),
		ClientIP:   lib.ClientIP(r),
	}

	params, _ := FromContext(r.Context())
	if params != nil {
		l.Request.setParams("path", params.Path)
		l.Request.setParams("query", params.Query)
		l.Request.setParams("header", params.Header)
		l.Request.setParams("cookie", params.Cookie)
		if params.QueryString != nil {
			value, _ := json.Marshal(params.QueryString.Value)
			l.Request.Parameters = append(l.Request.Parameters, HttpParameter{
				Type:  "querystring",
				Value: string(value),
				Raw:   params.QueryString.Raw,
			})
		}
	}

	var parsedHeaders = map[string]bool{}
	if params != nil {
		parsedHeaders = getParsedHeaders(params.Header)
	}
	for k, v := range r.Header {
		raw := strings.Join(v, ",")
		param := HttpParameter{
			Name: k,
			Type: string(ParameterHeader),
			Raw:  &raw,
		}

		if _, ok := parsedHeaders[k]; ok {
			continue
		}
		l.Request.Parameters = append(l.Request.Parameters, param)

	}

	ctx := context.WithValue(r.Context(), logKey, l)

	return ctx, nil
}

func LogEventFromContext(ctx context.Context) (*HttpLog, bool) {
	l, ok := ctx.Value(logKey).(*HttpLog)
	return l, ok
}

// modify changes the log under its write lock.
func (l *HttpLog) modify(fn func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	fn()
}

// Snapshot returns a copy of the log that the caller can read and change without a lock, while
// the log is still written to. The request is shared, it does not change after the request started.
func (l *HttpLog) Snapshot() *HttpLog {
	l.mu.RLock()
	defer l.mu.RUnlock()

	s := &HttpLog{
		Request:    l.Request,
		Duration:   l.Duration,
		Open:       l.Open,
		Deprecated: l.Deprecated,
		Actions:    l.Actions,
		Api:        l.Api,
		Path:       l.Path,
		ClientIP:   l.ClientIP,
		Script:     l.Script,
		Error:      l.Error,
	}
	if l.Response != nil {
		response := *l.Response
		response.Headers = maps.Clone(l.Response.Headers)
		// events are only appended, clipped so the copy never writes into the log's array
		response.Events = slices.Clip(l.Response.Events)
		s.Response = &response
	}
	return s
}

// publishTo sets where publish and republish send the log.
func (l *HttpLog) publishTo(eh events.Handler, traits events.Traits) {
	l.publisher = &logPublisher{eh: eh, traits: traits}
}

// publish pushes the log to the event store, only the first call does. A feed publishes
// its log at connect, any other request when it ends.
func (l *HttpLog) publish() {
	if l == nil || l.publisher == nil {
		return
	}
	l.publisher.once.Do(func() {
		if err := l.publisher.eh.Push(l, l.publisher.traits); err != nil {
			log.Errorf("failed to log http event: %v", err)
		}
		l.publisher.published.Store(true)
	})
}

// republish makes the event store aware of changes after the log was published. It does nothing
// for a log that was not published yet, which includes every request that is not a feed.
func (l *HttpLog) republish() {
	if l == nil || l.publisher == nil || !l.publisher.published.Load() {
		return
	}
	l.publisher.eh.Update(l)
}

// publishOpen publishes the log of a feed that was just opened.
func (l *HttpLog) publishOpen() {
	if l == nil {
		return
	}
	l.modify(func() { l.Open = true })
	l.publish()
}

func (l *HttpLog) Title() string {
	if l.Request == nil {
		return ""
	}
	return l.Request.Url
}

func (l *HttpLog) IndexFields() map[string]any {
	l = l.Snapshot()
	var req map[string]any
	if l.Request != nil {
		body := l.Request.Body
		if len(l.Request.Body) > defaultBodyLimit {
			body = truncate(l.Request.Body, defaultBodyLimit)
		}

		req = map[string]any{
			"method":      l.Request.Method,
			"url":         l.Request.Url,
			"parameters":  l.Request.Parameters,
			"contentType": l.Request.ContentType,
			"body":        body,
		}
	}

	var res map[string]any
	if l.Response != nil {
		body := l.Response.Body
		if len(l.Response.Body) > defaultBodyLimit {
			body = truncate(l.Response.Body, defaultBodyLimit)
		}

		res = map[string]any{
			"statusCode": l.Response.StatusCode,
			"headers":    l.Response.Headers,
			"body":       body,
			"size":       l.Response.Size,
		}
	}

	m := map[string]any{
		"request":  req,
		"response": res,
	}
	if l.Request != nil {
		m["method"] = l.Request.Method
	}
	if l.Response != nil {
		m["statusCode"] = l.Response.StatusCode
	}
	return m
}

// addMissingHeaders adds the headers that are not in the log yet.
func (r *HttpResponseLog) addMissingHeaders(headers http.Header) {
	for k, v := range headers {
		if _, ok := r.Headers[k]; !ok {
			r.Headers[k] = strings.Join(v, ",")
		}
	}
}

func (l *HttpRequestLog) setParams(name string, params map[string]RequestParameterValue) {
	for k, v := range params {
		value, _ := json.Marshal(v.Value)
		l.Parameters = append(l.Parameters, HttpParameter{
			Name:  k,
			Type:  name,
			Value: string(value),
			Raw:   v.Raw,
		})
	}
}

func getParsedHeaders(headers map[string]RequestParameterValue) map[string]bool {
	result := map[string]bool{}
	for k := range headers {
		result[textproto.CanonicalMIMEHeaderKey(k)] = true
	}
	return result
}

func truncate(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	for limit > 0 && !utf8.RuneStart(s[limit]) {
		limit--
	}
	return s[:limit]
}
