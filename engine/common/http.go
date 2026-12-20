package common

import (
	"fmt"
	"mokapi/lib/jsonpreview"
	"reflect"
	"strings"
)

type HttpEventResponse struct {
	Headers         map[string]any `json:"headers"`
	StatusCode      int            `json:"statusCode"`
	Body            string         `json:"body"`
	Data            any            `json:"data"`
	Schema          any            `json:"schema"`
	Context         map[string]any `json:"context"`
	StopPropagation bool           `json:"-"`

	Rebuild func(statusCode int, contentType string) `json:"-"`
	// Stream commits status code and headers and returns the stream of the response.
	// It is nil if the response cannot be streamed, e.g. in tests.
	Stream func(opts HttpStreamOptions) (HttpStream, error) `json:"-"`
	// Streaming is true once a handler has called Stream.
	Streaming bool `json:"-"`
}

// HttpStreamOptions are the options of HttpEventResponse.Stream.
type HttpStreamOptions struct {
	// KeepOpen keeps the stream open after the handlers returned, until the client disconnects,
	// Mokapi stops or the route is gone. A later call with true turns a finite stream into
	// an open one, a call with false never turns it back.
	KeepOpen bool
}

// HttpStream writes the items of a streaming response one by one, e.g. server-sent events.
type HttpStream interface {
	// Send validates, encodes, writes and flushes one item.
	Send(item any) error
}

type HttpEventRequest struct {
	Method      string         `json:"method"`
	Url         Url            `json:"url"`
	Body        any            `json:"body"`
	Path        map[string]any `json:"path"`
	Query       map[string]any `json:"query"`
	Header      map[string]any `json:"header"`
	Cookie      map[string]any `json:"cookie"`
	QueryString any            `json:"querystring"`

	Api         string `json:"api"`
	Key         string `json:"key"`
	OperationId string `json:"operationId"`
	Operation   any    `json:"operation"`
}

type Url struct {
	Scheme string `json:"scheme"`
	Host   string `json:"host"`
	Port   int    `json:"port"`
	Path   string `json:"path"`
	Query  string `json:"query"`
}

func (r *HttpEventRequest) String() string {
	s := r.Method + " " + r.Url.String()
	if r.Api != "" {
		s += fmt.Sprintf(" [API: %s]", r.Api)
	}
	if r.OperationId != "" {
		s += fmt.Sprintf(" [OperationId: %s]", r.OperationId)
	}
	return s
}

func (r *HttpEventRequest) Snapshot() any {
	if r == nil {
		return r
	}

	type alias HttpEventRequest
	return struct {
		*alias
		Body jsonpreview.Truncated `json:"body"`
	}{
		alias: (*alias)(r),
		Body:  jsonpreview.Truncated{V: r.Body, Limit: 256 << 10},
	}
}

func (u Url) String() string {
	sb := strings.Builder{}
	sb.WriteString(u.Scheme)
	if sb.Len() > 0 {
		sb.WriteString("://")
	}
	sb.WriteString(u.Host)
	sb.WriteString(u.Path)
	if len(u.Query) > 0 {
		sb.WriteString("?" + u.Query)
	}
	return sb.String()
}

func (r *HttpEventResponse) HasBody() bool {
	return len(r.Body) > 0 || r.Data != nil
}

func (r *HttpEventResponse) Snapshot() any {
	if r == nil {
		return r
	}

	limit := 256 << 10
	type alias HttpEventResponse
	return struct {
		*alias
		Body jsonpreview.Truncated `json:"body"`
		Data jsonpreview.Truncated `json:"data"`
	}{
		alias: (*alias)(r),
		Body:  jsonpreview.Truncated{V: r.Body, Limit: limit},
		Data:  jsonpreview.Truncated{V: r.Data, Limit: limit},
	}
}

func HttpEventHandler(req *HttpEventRequest, res *HttpEventResponse, resources any) (bool, error) {
	resource := getResource(req.Url, resources)
	if resource == nil {
		return false, nil
	}
	res.Data = resource
	return true, nil
}

func getResource(u Url, resources any) any {
	paths := strings.Split(u.Path, "/")
	val := reflect.ValueOf(resources)
	for _, path := range paths[:len(paths)-1] {
		v := val
		if v.Kind() == reflect.Interface {
			v = v.Elem()
		}
		if v.Kind() != reflect.Map {
			break
		}
		v = v.MapIndex(reflect.ValueOf(path))
		if v.IsValid() {
			val = v
		}
	}

	if val.Kind() == reflect.Interface {
		val = val.Elem()
	}

	if val.Kind() != reflect.Map {
		return nil
	}
	resource := val.MapIndex(reflect.ValueOf(paths[len(paths)-1]))
	if !resource.IsValid() {
		return nil
	}
	return resource.Interface()
}

type HttpFilter struct {
	Api         string
	Method      string
	Path        string
	OperationId string
}

// HttpFeedClient pushes items to the open feeds of HTTP APIs, see HttpEventResponse.Stream.
type HttpFeedClient interface {
	// Send sends item to the feeds that path addresses and returns how many received it.
	// api is optional if only one API has a route for path.
	Send(api, path string, item any) (int, error)
}
