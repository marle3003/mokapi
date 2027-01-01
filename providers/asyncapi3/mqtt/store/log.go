package store

import (
	"encoding/base64"
	engine "mokapi/engine/common"
	"mokapi/mqtt"
	"mokapi/runtime/events"
	"unicode/utf8"
)

type LogMessage struct {
	Topic      string           `json:"topic"`
	Message    *LogValue        `json:"message"`
	QoS        byte             `json:"qos"`
	Properties *LogProperties   `json:"properties,omitempty"`
	Retain     bool             `json:"retain"`
	MessageId  string           `json:"messageId"`
	Api        string           `json:"api"`
	ClientId   string           `json:"clientId"`
	ScriptFile string           `json:"script"`
	Actions    []*engine.Action `json:"actions"`
	Error      string           `json:"error,omitempty"`
	// Validation are the violations if the payload was rejected
	events.Validation
}

// LogProperties are the MQTT 5 properties of a message. CorrelationData is
// shown as text, or as Base64 only if it is not valid UTF-8.
type LogProperties struct {
	ContentType            string  `json:"contentType,omitempty"`
	PayloadFormatIndicator *byte   `json:"payloadFormatIndicator,omitempty"`
	ResponseTopic          string  `json:"responseTopic,omitempty"`
	CorrelationData        string  `json:"correlationData,omitempty"`
	CorrelationDataBase64  string  `json:"correlationDataBase64,omitempty"`
	MessageExpiryInterval  *uint32 `json:"messageExpiryInterval,omitempty"`
}

// newLogProperties returns nil if no property is set, so that the JSON omits it.
func newLogProperties(p mqtt.PublishProperties) *LogProperties {
	if p.ContentType == "" && p.PayloadFormatIndicator == nil && p.ResponseTopic == "" &&
		len(p.CorrelationData) == 0 && p.MessageExpiryInterval == nil {
		return nil
	}

	l := &LogProperties{
		ContentType:            p.ContentType,
		PayloadFormatIndicator: p.PayloadFormatIndicator,
		ResponseTopic:          p.ResponseTopic,
		MessageExpiryInterval:  p.MessageExpiryInterval,
	}
	if utf8.Valid(p.CorrelationData) {
		l.CorrelationData = string(p.CorrelationData)
	} else {
		l.CorrelationDataBase64 = base64.StdEncoding.EncodeToString(p.CorrelationData)
	}
	return l
}

type EventMqttInfo struct {
	Topic   string    `json:"topic"`
	Message *LogValue `json:"message"`
}

type LogValue struct {
	Value  string `json:"value"`
	Binary []byte `json:"binary"`
}

func (l *LogMessage) Title() string {
	return l.Topic
}

// Size is the estimate of the bytes of the message. The log is complete when it is stored.
func (l *LogMessage) Size() int {
	n := len(l.Topic) + len(l.MessageId) + len(l.Api) + len(l.ClientId) + len(l.ScriptFile) + len(l.Error)
	n += l.Message.Size() + l.Properties.size()
	return n + engine.ActionsSize(l.Actions) + l.ValidationSize()
}

// Size is the estimate of the bytes of a value, 0 for nil.
func (v *LogValue) Size() int {
	if v == nil {
		return 0
	}
	return len(v.Value) + len(v.Binary)
}

func (p *LogProperties) size() int {
	if p == nil {
		return 0
	}
	return len(p.ContentType) + len(p.ResponseTopic) + len(p.CorrelationData) + len(p.CorrelationDataBase64)
}

// IndexFields makes the payload searchable. A message without text is searched by its bytes, like
// in a Kafka record.
func (l *LogMessage) IndexFields() map[string]any {
	if l.Message == nil {
		return map[string]any{"message": ""}
	}
	return map[string]any{"message": events.IndexPayload(l.Message.Value, l.Message.Binary)}
}

// Failure returns why the message was rejected or its handler failed, nil if neither.
func (l *LogMessage) Failure() *events.Failure {
	if l.Error != "" {
		return events.Rejected(l.Error)
	}
	return engine.HandlerFailure(l.Actions)
}

type RequestLogEvent struct {
	Api      string     `json:"api"`
	Type     mqtt.Type  `json:"type"`
	Request  RequestLog `json:"request"`
	Response any        `json:"response"`
}

func (r *RequestLogEvent) Title() string {
	return r.Request.Title()
}

// Size counts the name of the API and the request. The response is left out, it is small
// compared to a message.
func (r *RequestLogEvent) Size() int {
	if r.Request == nil {
		return len(r.Api)
	}
	return len(r.Api) + r.Request.Size()
}

// Failure returns why the server rejected a connect or ended a connection, nil if it did not.
func (r *RequestLogEvent) Failure() *events.Failure {
	if res, ok := r.Response.(ConnectResponse); ok && res.Error != "" {
		return events.Rejected(res.Error)
	}
	if req, ok := r.Request.(*DisconnectRequest); ok && req.Error != "" {
		return events.Rejected(req.Error)
	}
	return nil
}

type RequestLog interface {
	Title() string
	// Size is the estimate of the bytes of the request data.
	Size() int
}

type ConnectRequest struct {
	Version      byte            `json:"version"`
	CleanSession bool            `json:"cleanSession"`
	KeepAlive    uint16          `json:"keepAlive"`
	Message      *PublishMessage `json:"message,omitempty"`
	Username     string          `json:"username,omitempty"`
	Password     string          `json:"password,omitempty"`
}

func (r *ConnectRequest) Title() string {
	return "Connect"
}

func (r *ConnectRequest) Size() int {
	n := len(r.Username) + len(r.Password)
	if r.Message != nil {
		n += len(r.Message.Topic) + len(r.Message.Message)
	}
	return n
}

type PublishMessage struct {
	QoS     byte   `json:"qos"`
	Retain  bool   `json:"retain"`
	Topic   string `json:"topic"`
	Message string `json:"value"`
}

type ConnectResponse struct {
	SessionPresent bool      `json:"sessionPresent"`
	ReasonCode     mqtt.Code `json:"reasonCode"`
	Error          string    `json:"error,omitempty"`
}

type SubscribeRequest struct {
	MessageId uint16           `json:"messageId"`
	Topics    []SubscribeTopic `json:"topics"`
}

func (r *SubscribeRequest) Title() string {
	return "Subscribe"
}

func (r *SubscribeRequest) Size() int {
	n := 0
	for _, t := range r.Topics {
		n += len(t.Name)
	}
	return n
}

type SubscribeTopic struct {
	Name string `json:"name"`
	QoS  byte   `json:"qos"`
}

type SubscribeResponse struct {
	ReasonCodes []mqtt.SubscriptionReason `json:"reasonCodes"`
}

type DisconnectRequest struct {
	Reason mqtt.DisconnectReason `json:"reason"`
	// Error is set if the server ended the connection, the client did not ask for it.
	Error string `json:"error,omitempty"`
}

func (r *DisconnectRequest) Title() string {
	return "Disconnect"
}

func (r *DisconnectRequest) Size() int {
	return len(r.Error)
}

func (s *Store) logRequest(req RequestLog, res any, ctx *mqtt.ClientContext) {
	log := &RequestLogEvent{Api: s.cfg.Info.Name, Request: req}

	switch req.(type) {
	case *ConnectRequest:
		log.Type = mqtt.CONNECT
	case *SubscribeRequest:
		log.Type = mqtt.SUBSCRIBE
	case *DisconnectRequest:
		log.Type = mqtt.DISCONNECT
	}

	log.Response = res
	t := events.NewTraits().
		WithNamespace("mqtt").
		WithName(s.cfg.Info.Name).
		With("type", "request")
	if ctx != nil {
		t.With("clientId", ctx.ClientId)
	}
	_ = s.eh.Push(log, t)
}
