package openapi

import (
	"context"
	"encoding/json"
	"fmt"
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
	"time"
	"unicode/utf8"

	log "github.com/sirupsen/logrus"
)

const logKey = "http_log"
const defaultBodyLimit = 1024 << 10

// HttpLog is the log entry of an HTTP request. A request normally finishes before the entry is
// published. The entry of a stream is published when the stream starts and the stream still writes
// to it, so after publishing it is changed with modify and read with Snapshot only.
type HttpLog struct {
	Request  *HttpRequestLog  `json:"request"`
	Response *HttpResponseLog `json:"response"`
	// Duration is 0 while the stream is open
	Duration int64 `json:"duration"`
	// Open is true while a stream that was published at its start has not ended
	Open       bool             `json:"open,omitempty"`
	Deprecated bool             `json:"deprecated"`
	Actions    []*common.Action `json:"actions"`
	Api        string           `json:"api"`
	Path       string           `json:"path"`
	ClientIP   string           `json:"clientIP"`
	// Script is the script that sent a webhook request
	Script string `json:"script,omitempty"`
	// Error is why the request failed: the error Mokapi answered with, or why a webhook or script
	// request failed after it was sent
	Error string `json:"error,omitempty"`
	// Validation are the violations if Mokapi rejected the request or the response
	events.Validation
	// Trace is how the response came about, in the order of the steps. A request without
	// operation, like a webhook call, has none.
	Trace []TraceStep `json:"trace,omitempty"`
	// Override is set if an override of the operation changed the response or was skipped
	Override *HttpOverrideLog `json:"override,omitempty"`

	mu        sync.RWMutex
	publisher *logPublisher
}

// logPublisher pushes a log to the event store once and updates it there when it has changed
// after that. The stream messages of the log are pushed to the store as their own events.
type logPublisher struct {
	eh     events.Handler
	traits events.Traits
	once   sync.Once
	// origin is the id, start time and cause of the event of the log. It is reserved when the
	// log is created, so the handlers get the id before the log is stored.
	origin    events.Origin
	published atomic.Bool
}

// HttpOverrideLog tells which override applied to a request. A skipped override changed nothing.
type HttpOverrideLog struct {
	StatusCode int `json:"statusCode,omitempty"`
	// Delay is in milliseconds
	Delay int64 `json:"delay,omitempty"`
	// Skipped is why the override was not applied, e.g. "stream"
	Skipped string `json:"skipped,omitempty"`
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
	// EventCount is the number of items sent in a streamed response, including those that are no
	// longer kept as stream messages
	EventCount int `json:"eventCount,omitempty"`
}

// HttpStreamEvent is one item of a streamed response, the data of a stream message event. Event,
// Id and Retry are fields of a server-sent event and only set if the event has them, Data is the
// text of the item without line feed or record separator.
type HttpStreamEvent struct {
	// Index is the number of the item in its stream, starting with 1
	Index int `json:"index"`
	// Offset is the time in milliseconds since status code and headers were sent
	Offset int64  `json:"offset"`
	Event  string `json:"event,omitempty"`
	Id     string `json:"id,omitempty"`
	Retry  string `json:"retry,omitempty"`
	Data   string `json:"data,omitempty"`
	// Truncated is true if Data was cut to defaultBodyLimit
	Truncated bool `json:"truncated,omitempty"`
}

// Title is the event name of a server-sent event, otherwise the start of its data.
func (e *HttpStreamEvent) Title() string {
	if e.Event != "" {
		return e.Event
	}
	return truncate(e.Data, 100)
}

// Size is the estimate of the bytes of the item. The item is final when it is stored.
func (e *HttpStreamEvent) Size() int {
	return len(e.Event) + len(e.Id) + len(e.Retry) + len(e.Data)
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

// addTrace appends a step to the trace, nothing happens for a nil log. Steps are never changed
// after they were added.
func (l *HttpLog) addTrace(step TraceStep) {
	if l == nil {
		return
	}
	l.modify(func() { l.Trace = append(l.Trace, step) })
}

// setOverride sets the override of the request, nothing happens for a nil log.
func (l *HttpLog) setOverride(o *HttpOverrideLog) {
	if l == nil {
		return
	}
	l.modify(func() { l.Override = o })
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
		Trace:      slices.Clone(l.Trace),
		Api:        l.Api,
		Path:       l.Path,
		ClientIP:   l.ClientIP,
		Script:     l.Script,
		Error:      l.Error,
		Validation: l.Validation,
	}
	if l.Response != nil {
		response := *l.Response
		response.Headers = maps.Clone(l.Response.Headers)
		s.Response = &response
	}
	if l.Override != nil {
		override := *l.Override
		s.Override = &override
	}
	return s
}

// publishTo sets where publish and republish send the log. The event is stored under origin.
func (l *HttpLog) publishTo(eh events.Handler, traits events.Traits, origin events.Origin) {
	l.publisher = &logPublisher{eh: eh, traits: traits, origin: origin}
}

// eventId is the id the log is stored with, "" if it is not going to be published.
func (l *HttpLog) eventId() string {
	if l == nil || l.publisher == nil {
		return ""
	}
	return l.publisher.origin.Id
}

// beginRequestEvent reserves the event of a request. It starts when the request arrived, not
// when the log is created.
func beginRequestEvent(r *http.Request) events.Origin {
	origin := events.Begin("")
	if t, ok := r.Context().Value("time").(time.Time); ok {
		origin.Time = t
	}
	return origin
}

// publish pushes the log to the event store, only the first call does. A stream publishes
// its log when it starts, any other request when it ends.
func (l *HttpLog) publish() {
	if l == nil || l.publisher == nil {
		return
	}
	l.publisher.once.Do(func() {
		_, err := l.publisher.eh.PushFrom(l.publisher.origin, l, l.publisher.traits)
		if err != nil {
			log.Errorf("failed to log http event: %v", err)
		}
		l.publisher.published.Store(true)
	})
}

// publishMessage pushes an item of the stream as its own event, linked to the log by the stream id.
// The data of an item over defaultBodyLimit is cut. It does nothing if the log was not published.
func (l *HttpLog) publishMessage(msg HttpStreamEvent) {
	if l == nil || l.publisher == nil || !l.publisher.published.Load() || l.publisher.origin.Id == "" {
		return
	}
	if len(msg.Data) > defaultBodyLimit {
		msg.Data = truncate(msg.Data, defaultBodyLimit)
		msg.Truncated = true
	}
	traits := maps.Clone(l.publisher.traits).WithType(TypeStreamMessage).WithStreamId(l.publisher.origin.Id)
	if err := l.publisher.eh.Push(&msg, traits); err != nil {
		log.Debugf("failed to log stream message: %v", err)
	}
}

// republish makes the event store aware of changes after the log was published. It does nothing
// for a log that was not published yet, which includes every request that is not a feed.
func (l *HttpLog) republish() {
	if l == nil || l.publisher == nil || !l.publisher.published.Load() {
		return
	}
	l.publisher.eh.Update(l)
}

// publishOpen publishes the log of a stream that was just started.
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

// Size is the estimate of the bytes of the log. It works on a snapshot, because a stream writes
// to its log while it is open. The request and the actions are final once they are set.
func (l *HttpLog) Size() int {
	s := l.Snapshot()
	n := len(s.Api) + len(s.Path) + len(s.ClientIP) + len(s.Script) + len(s.Error)
	n += s.Request.size() + s.Response.size() + common.ActionsSize(s.Actions) + s.ValidationSize()
	for _, step := range s.Trace {
		n += step.size()
	}
	if s.Override != nil {
		n += len(s.Override.Skipped)
	}
	return n
}

func (r *HttpRequestLog) size() int {
	if r == nil {
		return 0
	}
	n := len(r.Method) + len(r.Url) + len(r.ContentType) + len(r.Body)
	for _, p := range r.Parameters {
		n += len(p.Name) + len(p.Type) + len(p.Value)
		if p.Raw != nil {
			n += len(*p.Raw)
		}
	}
	return n
}

func (r *HttpResponseLog) size() int {
	if r == nil {
		return 0
	}
	return events.SizeOf(r.Headers) + len(r.Body)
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
	if scriptError := l.scriptErrors(); scriptError != "" {
		m["scriptError"] = events.IndexText(scriptError)
	}
	return m
}

// scriptErrors returns the errors of all handlers that failed, one per line. Failure returns only the first one.
func (l *HttpLog) scriptErrors() string {
	var messages []string
	for _, a := range l.Actions {
		if a.Error != nil {
			messages = append(messages, a.Error.Message)
		}
	}
	return strings.Join(messages, "\n")
}

// Failure returns why the request failed, nil if it did not. A status that a script or an example
// returns on purpose is no failure.
func (l *HttpLog) Failure() *events.Failure {
	l.mu.RLock()
	defer l.mu.RUnlock()

	if l.Error == "" {
		return common.HandlerFailure(l.Actions)
	}
	status := "Not delivered"
	if l.Response != nil {
		// a status code without a text must not leave a trailing blank
		status = strings.TrimSpace(fmt.Sprintf("%d %s", l.Response.StatusCode, http.StatusText(l.Response.StatusCode)))
	}
	return &events.Failure{Status: status, Reason: l.Error}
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
