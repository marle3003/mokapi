package store_test

import (
	"mokapi/engine/common"
	"mokapi/mqtt"
	"mokapi/providers/asyncapi3"
	"mokapi/providers/asyncapi3/asyncapi3test"
	"mokapi/providers/asyncapi3/mqtt/store"
	"mokapi/runtime/events"
	"mokapi/runtime/events/eventstest"
	"mokapi/runtime/monitor"
	"mokapi/schema/json/schema/schematest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// changeValue behaves like a handler that modified the event and was recorded as an action.
func changeValue(value string) common.EventEmitter {
	return &valueEmitter{value: value}
}

type valueEmitter struct {
	common.EventEmitter
	value string
}

func (e *valueEmitter) EmitMqtt(_ string, evt *common.MqttMessageEvent) []*common.Action {
	evt.Value = e.value
	return []*common.Action{{}}
}

func newStringTopicStore(emitter common.EventEmitter, eh events.Handler) *store.Store {
	return store.New(asyncapi3test.NewConfig(
		asyncapi3test.WithInfo("test-server", "", ""),
		asyncapi3test.WithChannel("foo", asyncapi3test.WithMessage("msg",
			asyncapi3test.WithPayload(schematest.New("string", schematest.WithEnum([]any{"on", "off"}))))),
	), emitter, eh, monitor.NewMqtt())
}

func TestPublish_ValueChangedByHandler(t *testing.T) {
	eh := &eventstest.Handler{}
	s := newStringTopicStore(changeValue(`off`), eh)
	defer s.Close()

	reason, err := s.Publish(&mqtt.PublishRequest{Topic: "foo", Data: []byte(`on`)}, store.PublishArgs{Retain: true})
	require.NoError(t, err)
	require.Equal(t, mqtt.PublishSuccess, reason)

	topic, _ := s.Topic("foo")
	require.Equal(t, `off`, string(topic.Retained.Data), "retained message")

	evts := eh.GetEvents(events.NewTraits().WithNamespace("mqtt"))
	require.Len(t, evts, 1)
	require.Equal(t, `off`, evts[0].Data.(*store.LogMessage).Message.Value, "message log")
}

func TestPublish_ValueChangedByHandlerIsValidatedAgain(t *testing.T) {
	s := newStringTopicStore(changeValue(`unknown`), &eventstest.Handler{})
	defer s.Close()

	reason, err := s.Publish(&mqtt.PublishRequest{Topic: "foo", Data: []byte(`on`)}, store.PublishArgs{Retain: true})
	require.Error(t, err)
	require.Equal(t, mqtt.PayloadFormatInvalid, reason)

	topic, _ := s.Topic("foo")
	require.Nil(t, topic.Retained)
}

// keepValueEmitter behaves like a handler that ran and recorded an action without changing the event.
type keepValueEmitter struct {
	common.EventEmitter
}

func (e *keepValueEmitter) EmitMqtt(_ string, _ *common.MqttMessageEvent) []*common.Action {
	return []*common.Action{{}}
}

func TestPublish_ValueUnchangedByHandler(t *testing.T) {
	// not valid UTF-8, string(data) would not round-trip through a replacement
	binary := []byte{0xff, 0xfe, 0x00, 0x80}

	eh := &eventstest.Handler{}
	s := store.New(asyncapi3test.NewConfig(
		asyncapi3test.WithInfo("test-server", "", ""),
		asyncapi3test.WithChannel("foo", asyncapi3test.WithMessage("msg")),
	), &keepValueEmitter{}, eh, monitor.NewMqtt())
	defer s.Close()

	_, err := s.Publish(&mqtt.PublishRequest{Topic: "foo", Data: binary}, store.PublishArgs{Retain: true, SkipValidation: true})
	require.NoError(t, err)

	topic, _ := s.Topic("foo")
	require.Equal(t, binary, topic.Retained.Data, "retained message")

	evts := eh.GetEvents(events.NewTraits().WithNamespace("mqtt"))
	require.Len(t, evts, 1)
	require.Equal(t, binary, evts[0].Data.(*store.LogMessage).Message.Binary, "message log")
}

func TestPublish_ValueSetEmptyByHandlerRemovesRetained(t *testing.T) {
	s := store.New(asyncapi3test.NewConfig(
		asyncapi3test.WithInfo("test-server", "", ""),
		asyncapi3test.WithChannel("foo", asyncapi3test.WithMessage("msg")),
	), changeValue(``), &eventstest.Handler{}, monitor.NewMqtt())
	defer s.Close()

	topic, _ := s.Topic("foo")
	topic.Retained = &store.Message{Topic: "foo", Data: []byte(`on`)}

	_, err := s.Publish(&mqtt.PublishRequest{Topic: "foo", Data: []byte(`on`)}, store.PublishArgs{Retain: true})
	require.NoError(t, err)
	require.Nil(t, topic.Retained)
}

func TestPublish_ValueSetEmptyByHandlerIsValidated(t *testing.T) {
	s := newStringTopicStore(changeValue(``), &eventstest.Handler{})
	defer s.Close()

	reason, err := s.Publish(&mqtt.PublishRequest{Topic: "foo", Data: []byte(`on`)}, store.PublishArgs{Retain: true})
	require.Error(t, err)
	require.Equal(t, mqtt.PayloadFormatInvalid, reason)
}

func TestPublish_ValueChangedByHandlerWithSkipValidation(t *testing.T) {
	s := newStringTopicStore(changeValue(`unknown`), &eventstest.Handler{})
	defer s.Close()

	_, err := s.Publish(&mqtt.PublishRequest{Topic: "foo", Data: []byte(`on`)}, store.PublishArgs{Retain: true, SkipValidation: true})
	require.NoError(t, err)

	topic, _ := s.Topic("foo")
	require.Equal(t, `unknown`, string(topic.Retained.Data))
}

// propertiesEmitter records the event it received and lets a handler change it.
type propertiesEmitter struct {
	common.EventEmitter
	received *common.MqttMessageEvent
	change   func(evt *common.MqttMessageEvent)
}

func (e *propertiesEmitter) EmitMqtt(_ string, evt *common.MqttMessageEvent) []*common.Action {
	copied := *evt
	e.received = &copied
	if e.change != nil {
		e.change(evt)
	}
	return []*common.Action{{}}
}

func newPropertiesTestStore(emitter common.EventEmitter) *store.Store {
	return store.New(asyncapi3test.NewConfig(
		asyncapi3test.WithInfo("test-server", "", ""),
		asyncapi3test.WithChannel("foo", asyncapi3test.WithMessage("msg")),
	), emitter, &eventstest.Handler{}, monitor.NewMqtt())
}

func uint32Ptr(v uint32) *uint32 { return &v }

func TestPublish_EventHasQoSAndProperties(t *testing.T) {
	emitter := &propertiesEmitter{}
	s := newPropertiesTestStore(emitter)
	defer s.Close()

	_, err := s.Publish(&mqtt.PublishRequest{
		Topic: "foo",
		Data:  []byte(`on`),
		Properties: mqtt.PublishProperties{
			ContentType:           "text/plain",
			ResponseTopic:         "reply/1",
			CorrelationData:       []byte("abc"),
			MessageExpiryInterval: uint32Ptr(60),
		},
	}, store.PublishArgs{QoS: 1})
	require.NoError(t, err)

	evt := emitter.received
	require.Equal(t, byte(1), evt.QoS)
	require.Equal(t, "text/plain", evt.ContentType)
	require.Equal(t, "reply/1", evt.ResponseTopic)
	require.Equal(t, "abc", evt.CorrelationData)
	require.Equal(t, uint32(60), *evt.MessageExpiryInterval)
}

func TestPublish_EventWithoutProperties(t *testing.T) {
	emitter := &propertiesEmitter{}
	s := newPropertiesTestStore(emitter)
	defer s.Close()

	_, err := s.Publish(&mqtt.PublishRequest{Topic: "foo", Data: []byte(`on`)}, store.PublishArgs{})
	require.NoError(t, err)

	evt := emitter.received
	require.Empty(t, evt.ContentType)
	require.Empty(t, evt.ResponseTopic)
	require.Empty(t, evt.CorrelationData)
	require.Nil(t, evt.MessageExpiryInterval)
}

func TestPublish_PropertiesChangedByHandler(t *testing.T) {
	original := uint32(60)
	req := &mqtt.PublishRequest{
		Topic: "foo",
		Data:  []byte(`on`),
		Properties: mqtt.PublishProperties{
			ContentType:           "text/plain",
			ResponseTopic:         "reply/1",
			CorrelationData:       []byte("abc"),
			MessageExpiryInterval: &original,
		},
	}
	emitter := &propertiesEmitter{change: func(evt *common.MqttMessageEvent) {
		evt.ContentType = "application/json"
		evt.ResponseTopic = "reply/2"
		evt.CorrelationData = "xyz"
		evt.MessageExpiryInterval = uint32Ptr(10)
		evt.QoS = 2
	}}
	s := newPropertiesTestStore(emitter)
	defer s.Close()

	_, err := s.Publish(req, store.PublishArgs{QoS: 1, Retain: true})
	require.NoError(t, err)

	topic, _ := s.Topic("foo")
	msg := topic.Retained
	require.Equal(t, "application/json", msg.Properties.ContentType)
	require.Equal(t, "reply/2", msg.Properties.ResponseTopic)
	require.Equal(t, []byte("xyz"), msg.Properties.CorrelationData)
	require.Equal(t, uint32(10), *msg.Properties.MessageExpiryInterval)
	require.Equal(t, byte(1), msg.QoS, "QoS is not written back")

	require.Equal(t, "text/plain", req.Properties.ContentType, "request is not modified")
	require.Equal(t, uint32(60), original, "request is not modified")
}

func TestPublish_PropertiesRemovedByHandler(t *testing.T) {
	emitter := &propertiesEmitter{change: func(evt *common.MqttMessageEvent) {
		evt.ContentType = ""
		evt.ResponseTopic = ""
		evt.CorrelationData = ""
		evt.MessageExpiryInterval = nil
	}}
	s := newPropertiesTestStore(emitter)
	defer s.Close()

	_, err := s.Publish(&mqtt.PublishRequest{
		Topic: "foo",
		Data:  []byte(`on`),
		Properties: mqtt.PublishProperties{
			ContentType:           "text/plain",
			ResponseTopic:         "reply/1",
			CorrelationData:       []byte("abc"),
			MessageExpiryInterval: uint32Ptr(60),
		},
	}, store.PublishArgs{Retain: true})
	require.NoError(t, err)

	topic, _ := s.Topic("foo")
	p := topic.Retained.Properties
	require.Empty(t, p.ContentType)
	require.Empty(t, p.ResponseTopic)
	require.Empty(t, p.CorrelationData)
	require.Nil(t, p.MessageExpiryInterval)
}

func TestPublish_NonUtf8CorrelationDataUnchangedByHandler(t *testing.T) {
	binary := []byte{0xff, 0xfe, 0x00}
	s := newPropertiesTestStore(&keepValueEmitter{})
	defer s.Close()

	_, err := s.Publish(&mqtt.PublishRequest{
		Topic:      "foo",
		Data:       []byte(`on`),
		Properties: mqtt.PublishProperties{CorrelationData: binary},
	}, store.PublishArgs{Retain: true})
	require.NoError(t, err)

	topic, _ := s.Topic("foo")
	require.Equal(t, binary, topic.Retained.Properties.CorrelationData)
}

// newBoundStore has the topic "foo" (string payload) whose operation allows QoS 1 at most and no
// retain. The emitter counts the handler calls.
func newBoundStore(emitter common.EventEmitter, eh events.Handler) *store.Store {
	cfg := asyncapi3test.NewConfig(
		asyncapi3test.WithInfo("test-server", "", ""),
		asyncapi3test.WithChannel("foo", asyncapi3test.WithMessage("msg", asyncapi3test.WithPayload(schematest.New("string")))),
	)
	qos, retain := 1, false
	cfg.Operations = map[string]*asyncapi3.OperationRef{
		"publishFoo": {Value: &asyncapi3.Operation{
			Action:   "send",
			Channel:  &asyncapi3.ChannelRef{Value: cfg.Channels["foo"].Value},
			Bindings: &asyncapi3.OperationBindings{Mqtt: asyncapi3.MqttOperationBindings{Qos: &qos, Retain: &retain}},
		}},
	}
	return store.New(cfg, emitter, eh, monitor.NewMqtt())
}

type countingEmitter struct {
	common.EventEmitter
	calls  atomic.Int32
	change func(evt *common.MqttMessageEvent)
}

func (e *countingEmitter) EmitMqtt(_ string, evt *common.MqttMessageEvent) []*common.Action {
	e.calls.Add(1)
	if e.change == nil {
		return nil
	}
	e.change(evt)
	return []*common.Action{{}}
}

func TestPublish_RejectedByBindingRunsNoHandler(t *testing.T) {
	eh := &eventstest.Handler{}
	emitter := &countingEmitter{}
	s := newBoundStore(emitter, eh)
	defer s.Close()
	publisher := newClient("publisher", s)
	defer publisher.close()
	publisher.clientCtx.ProtocolVersion = 5
	publisher.connect()

	rr := publisher.send(&mqtt.Message{
		Header:  &mqtt.Header{QoS: 2, Retain: true},
		Payload: &mqtt.PublishRequest{MessageId: 7, Topic: "foo", Data: []byte("on")},
		Context: publisher.ctx,
	})

	require.Equal(t, mqtt.PUBREC, rr.Message.Header.Type, "QoS 2 is answered with PUBREC")
	res := rr.Message.Payload.(*mqtt.PublishResponse)
	require.Equal(t, mqtt.ImplementationSpecificError, res.ReasonCode)
	require.Equal(t, "qos 2 exceeds binding qos 1 of operation publishFoo", res.Properties.ReasonString())
	require.Zero(t, emitter.calls.Load(), "handler must not run")
	topic, _ := s.Topic("foo")
	require.Nil(t, topic.Retained)

	evts := eh.GetEvents(events.NewTraits().WithNamespace("mqtt").With("type", "message"))
	require.Len(t, evts, 1)
	entry := evts[0].Data.(*store.LogMessage)
	require.Equal(t, "qos 2 exceeds binding qos 1 of operation publishFoo", entry.Error)
	require.Equal(t, "msg", entry.MessageId)
	require.Equal(t, "on", entry.Message.Value)
	require.Empty(t, entry.Actions)
}

func TestPublish_RejectedForMqtt311GetsNoAck(t *testing.T) {
	s := newBoundStore(&countingEmitter{}, &eventstest.Handler{})
	defer s.Close()
	publisher := newClient("publisher", s)
	defer publisher.close()
	publisher.clientCtx.ProtocolVersion = 4
	publisher.connect()

	rr := publisher.send(&mqtt.Message{
		Header:  &mqtt.Header{QoS: 2},
		Payload: &mqtt.PublishRequest{MessageId: 7, Topic: "foo", Data: []byte("on")},
		Context: publisher.ctx,
	})
	require.Nil(t, rr.Message)

	rr = publisher.send(&mqtt.Message{
		Header:  &mqtt.Header{QoS: 1},
		Payload: &mqtt.PublishRequest{MessageId: 8, Topic: "foo", Data: []byte("on")},
		Context: publisher.ctx,
	})
	require.Equal(t, mqtt.PublishSuccess, rr.Message.Payload.(*mqtt.PublishResponse).ReasonCode, "accepted messages are acknowledged")
}

func TestPublish_ChangeByHandlerIsNotCheckedAgainstBindings(t *testing.T) {
	emitter := &countingEmitter{change: func(evt *common.MqttMessageEvent) {
		evt.Retain = true
		evt.QoS = 2
	}}
	s := newBoundStore(emitter, &eventstest.Handler{})
	defer s.Close()

	reason, err := s.Publish(&mqtt.PublishRequest{Topic: "foo", Data: []byte("on")}, store.PublishArgs{QoS: 1})

	require.NoError(t, err)
	require.Equal(t, mqtt.PublishSuccess, reason)
	topic, _ := s.Topic("foo")
	require.NotNil(t, topic.Retained)
}

func TestPublish_SchemaErrorAfterHandlerIsRejectedAndLogged(t *testing.T) {
	eh := &eventstest.Handler{}
	s := newStringTopicStore(changeValue(`unknown`), eh)
	defer s.Close()
	publisher := newClient("publisher", s)
	defer publisher.close()
	publisher.clientCtx.ProtocolVersion = 5
	publisher.connect()

	rr := publisher.send(&mqtt.Message{
		Header:  &mqtt.Header{QoS: 1},
		Payload: &mqtt.PublishRequest{MessageId: 7, Topic: "foo", Data: []byte("on")},
		Context: publisher.ctx,
	})

	require.Equal(t, mqtt.PayloadFormatInvalid, rr.Message.Payload.(*mqtt.PublishResponse).ReasonCode)
	evts := eh.GetEvents(events.NewTraits().WithNamespace("mqtt").With("type", "message"))
	require.Len(t, evts, 1)
	entry := evts[0].Data.(*store.LogMessage)
	require.NotEmpty(t, entry.Error)
	require.Equal(t, "unknown", entry.Message.Value, "the value the handler produced")
	topic, _ := s.Topic("foo")
	require.Nil(t, topic.Retained)
}

func TestPublish_NoAckForQoS0Rejection(t *testing.T) {
	s := newBoundStore(&countingEmitter{}, &eventstest.Handler{})
	defer s.Close()
	publisher := newClient("publisher", s)
	defer publisher.close()
	publisher.clientCtx.ProtocolVersion = 5
	publisher.connect()

	rr := publisher.send(&mqtt.Message{
		Header:  &mqtt.Header{QoS: 0, Retain: true},
		Payload: &mqtt.PublishRequest{Topic: "foo", Data: []byte("on")},
		Context: publisher.ctx,
	})
	require.Nil(t, rr.Message)
}

// idEmitter records the id of the event the handlers run for.
type idEmitter struct {
	common.EventEmitter
	ids []string
}

func (e *idEmitter) EmitMqtt(id string, _ *common.MqttMessageEvent) []*common.Action {
	e.ids = append(e.ids, id)
	return nil
}

func TestPublish_EventIsReservedBeforeTheHandlers(t *testing.T) {
	emitter := &idEmitter{}
	eh := &eventstest.Handler{}
	s := newStringTopicStore(emitter, eh)
	defer s.Close()

	before := time.Now()
	_, err := s.Publish(&mqtt.PublishRequest{Topic: "foo", Data: []byte(`on`)}, store.PublishArgs{CausedBy: "job-1"})

	require.NoError(t, err)
	evts := eh.GetEvents(events.NewTraits().WithNamespace("mqtt"))
	require.Len(t, evts, 1)
	require.Equal(t, []string{evts[0].Id}, emitter.ids, "handlers get the id of the stored event")
	require.Equal(t, "job-1", evts[0].CausedBy)
	require.False(t, evts[0].Time.Before(before))
}

func TestPublish_RejectedMessageKeepsItsCause(t *testing.T) {
	emitter := &idEmitter{}
	eh := &eventstest.Handler{}
	s := newStringTopicStore(emitter, eh)
	defer s.Close()

	reason, err := s.Publish(&mqtt.PublishRequest{Topic: "foo", Data: []byte(`unknown`)}, store.PublishArgs{CausedBy: "job-1"})

	require.Error(t, err)
	require.Equal(t, mqtt.PayloadFormatInvalid, reason)
	evts := eh.GetEvents(events.NewTraits().WithNamespace("mqtt"))
	require.Len(t, evts, 1)
	require.Equal(t, []string{evts[0].Id}, emitter.ids)
	require.Equal(t, "job-1", evts[0].CausedBy)
}

func TestPublish_WithoutCauseIsRoot(t *testing.T) {
	eh := &eventstest.Handler{}
	s := newStringTopicStore(&idEmitter{}, eh)
	defer s.Close()

	_, err := s.Publish(&mqtt.PublishRequest{Topic: "foo", Data: []byte(`on`)}, store.PublishArgs{})

	require.NoError(t, err)
	require.Empty(t, eh.GetEvents(events.NewTraits().WithNamespace("mqtt"))[0].CausedBy)
}

func TestPublish_ValueRefusedAfterHandlerKeepsActions(t *testing.T) {
	eh := &eventstest.Handler{}
	s := newStringTopicStore(changeValue(`unknown`), eh)
	defer s.Close()

	_, err := s.Publish(&mqtt.PublishRequest{Topic: "foo", Data: []byte(`on`)}, store.PublishArgs{})
	require.Error(t, err)

	evts := eh.GetEvents(events.NewTraits().WithNamespace("mqtt"))
	require.Len(t, evts, 1)
	entry := evts[0].Data.(*store.LogMessage)
	require.Len(t, entry.Actions, 1)
	require.Equal(t, "Rejected", entry.Failure().Status)
}

func TestLogMessage_Failure(t *testing.T) {
	failedHandler := []*common.Action{{Error: &common.Error{Message: "boom"}}}

	require.Nil(t, (&store.LogMessage{}).Failure())
	require.Equal(t, events.Rejected("invalid"), (&store.LogMessage{Error: "invalid", Actions: failedHandler}).Failure())
	require.Equal(t, &events.Failure{Status: "Script error", Reason: "boom"}, (&store.LogMessage{Actions: failedHandler}).Failure())
}
