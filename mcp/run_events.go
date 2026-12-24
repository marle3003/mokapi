package mcp

import (
	"fmt"
	"mokapi/js/util"
	"mokapi/providers/asyncapi3/kafka/store"
	"mokapi/providers/openapi"
	"mokapi/runtime"
	"mokapi/runtime/events"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/dop251/goja"
	log "github.com/sirupsen/logrus"
)

type Event struct {
	Id     string        `json:"id"`
	Type   string        `json:"type"`
	Time   time.Time     `json:"time"`
	Traits events.Traits `json:"traits"`
}

type HttpEvent struct {
	Event
	Api        string                  `json:"api"`
	Path       string                  `json:"path"`
	Method     string                  `json:"method"`
	StatusCode int                     `json:"statusCode"`
	Request    *openapi.HttpRequestLog `json:"request"`
	Response   *HttpResponse           `json:"response"`
}

// HttpResponse is the logged response with the messages of a streamed response that are still
// kept. The messages are only returned by getEvent(), not by getEvents().
type HttpResponse struct {
	*openapi.HttpResponseLog
	Events []openapi.HttpStreamEvent `json:"events,omitempty"`
}

// HttpStreamMessageEvent is one message of a streamed response.
type HttpStreamMessageEvent struct {
	Event
	StreamId string                   `json:"streamId"`
	Message  *openapi.HttpStreamEvent `json:"message"`
}

type KafkaEvent struct {
	Event
	Api       string `json:"api"`
	Topic     string `json:"topic"`
	Partition int    `json:"partition"`
	Offset    int64  `json:"offset"`
	Key       string `json:"key"`
	Message   string `json:"message"`
	// Error is why the message was rejected, it was not stored then
	Error string `json:"error,omitempty"`
}

type LogEvent struct {
	Event
	Level   string `json:"level"`
	Message string `json:"message"`
}

func (m *mokapi) getEvents(vTraits goja.Value, vLimit goja.Value) ([]any, error) {
	traits, err := parseTraits(vTraits, m.vm)
	if err != nil {
		return nil, err
	}

	evts := m.app.Events.GetEvents(traits)

	limit := 10
	if vLimit != nil {
		if vLimit.ExportType().Kind() != reflect.Float64 {
			return nil, fmt.Errorf("unexpected type for apiType: %s", util.JsType(vLimit.ExportType()))
		}
		limit = int(vLimit.ToInteger())
	}
	result := []any{}
	for i, evt := range evts {
		if i >= limit {
			break
		}
		result = append(result, convertEvent(evt))
	}

	return result, nil
}

func (m *mokapi) getEvent(id string) (any, error) {
	if id == "" {
		return events.Event{}, fmt.Errorf("expected id parameter in GUID format, got '%v'", id)
	}

	e := m.app.Events.GetEvent(id)
	if e.Id == "" {
		return e, fmt.Errorf("event %s not found. Use `mokapi.search('type:event ...')` to search for existing events", id)
	}
	item := convertEvent(e)
	if httpEvent, ok := item.(*HttpEvent); ok && httpEvent.Response != nil {
		httpEvent.Response.Events = m.streamMessages(id)
	}
	return item, nil
}

// streamMessages returns the messages of a stream that are still kept, oldest first.
func (m *mokapi) streamMessages(streamId string) []openapi.HttpStreamEvent {
	stored := m.app.Events.GetEvents(events.NewTraits().WithNamespace("http").WithStreamId(streamId))
	messages := make([]openapi.HttpStreamEvent, 0, len(stored))
	for _, e := range slices.Backward(stored) {
		if message, ok := e.Data.(*openapi.HttpStreamEvent); ok {
			messages = append(messages, *message)
		}
	}
	return messages
}

func parseTraits(v goja.Value, vm *goja.Runtime) (events.Traits, error) {
	traits := events.Traits{}

	if v == nil {
		return traits, nil
	}

	if v.ExportType().Kind() != reflect.Map {
		return nil, fmt.Errorf("expect object but got: %v", util.JsType(v.Export()))
	}

	obj := v.ToObject(vm)
	for _, k := range obj.Keys() {
		switch k {
		case "type":
			val := obj.Get(k)
			if val.ExportType().Kind() != reflect.String {
				return nil, fmt.Errorf("unexpected type for type: %s", util.JsType(val.ExportType()))
			}
			traits.WithNamespace(val.String())
		case "name":
			val := obj.Get(k)
			if val.ExportType().Kind() != reflect.String {
				return nil, fmt.Errorf("unexpected type for name: %s", util.JsType(val.ExportType()))
			}
			traits.WithName(val.String())
		case "method":
			val := obj.Get(k)
			if val.ExportType().Kind() != reflect.String {
				return nil, fmt.Errorf("unexpected type for method: %s", util.JsType(val.ExportType()))
			}
			traits.With("method", strings.ToUpper(val.String()))
		default:
			val := obj.Get(k)
			if val.ExportType().Kind() != reflect.String {
				return nil, fmt.Errorf("unexpected type for %s: %s", k, util.JsType(val.ExportType()))
			}
			traits.With(k, val.String())
		}
	}

	return traits, nil
}

// convertEvent maps a stored event to its MCP form.
func convertEvent(evt events.Event) any {
	var item any
	switch e := evt.Data.(type) {
	case *openapi.HttpLog:
		// the stored log is shared with the dashboard and an open stream still writes to it
		e = e.Snapshot()
		var response *HttpResponse
		if e.Response != nil {
			response = &HttpResponse{HttpResponseLog: e.Response}
		}
		httpEvent := &HttpEvent{
			Event: Event{
				Id:   evt.Id,
				Type: "http",
				Time: evt.Time,
			},
			Api:      e.Api,
			Path:     e.Path,
			Request:  e.Request,
			Response: response,
		}
		if e.Request != nil {
			httpEvent.Method = e.Request.Method
		}
		if response != nil {
			httpEvent.StatusCode = response.StatusCode
		}
		item = httpEvent
	case *openapi.HttpStreamEvent:
		item = &HttpStreamMessageEvent{
			Event: Event{
				Id:     evt.Id,
				Type:   "http",
				Time:   evt.Time,
				Traits: evt.Traits,
			},
			StreamId: evt.Traits.Get("streamId"),
			Message:  e,
		}
	case *store.KafkaMessageLog:
		kafkaEvent := &KafkaEvent{
			Event: Event{
				Id:     evt.Id,
				Type:   "kafka",
				Time:   evt.Time,
				Traits: evt.Traits,
			},
			Api:       e.Api,
			Topic:     evt.Traits.Get("topic"),
			Partition: e.Partition,
			Offset:    e.Offset,
			Error:     e.Error,
		}
		if e.Key.Value != "" {
			kafkaEvent.Key = e.Key.Value
		} else {
			kafkaEvent.Key = string(e.Key.Binary)
		}
		if e.Message.Value != "" {
			kafkaEvent.Message = e.Message.Value
		} else {
			kafkaEvent.Message = string(e.Message.Binary)
		}
		item = kafkaEvent
	case *runtime.LogData:
		item = &LogEvent{
			Event: Event{
				Id:     evt.Id,
				Type:   "log",
				Time:   evt.Time,
				Traits: evt.Traits,
			},
			Level:   e.Level,
			Message: e.Message,
		}
	default:
		log.Errorf("mcp: event type %T not supported", e)
		item = &Event{
			Id:     evt.Id,
			Type:   evt.Traits.GetNamespace(),
			Time:   evt.Time,
			Traits: evt.Traits,
		}
	}
	return item
}
