package store_test

import (
	"context"
	"fmt"
	"io"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"mokapi/mqtt"
	"mokapi/mqtt/mqtttest"
	"mokapi/providers/asyncapi3"
	"mokapi/providers/asyncapi3/asyncapi3test"
	"mokapi/providers/asyncapi3/mqtt/store"
	"mokapi/runtime/events"
	"mokapi/runtime/events/eventstest"
	"mokapi/runtime/metrics"
	"mokapi/runtime/monitor"
	"mokapi/schema/json/schema"
	"mokapi/schema/json/schema/schematest"
	"net"
	"os"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

func TestPublish(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T, s *store.Store, eh events.Handler, m *monitor.Mqtt)
	}{
		{
			name: "publish QoS=0 topic not specified",
			test: func(t *testing.T, s *store.Store, eh events.Handler, m *monitor.Mqtt) {
				publisher := newClient("publisher", s)
				defer publisher.close()

				publisher.connect()

				rr := publisher.send(&mqtt.Message{
					Header: &mqtt.Header{
						QoS:    0,
						Retain: false,
					},
					Payload: &mqtt.PublishRequest{
						Topic: "/foo/bar",
						Data:  []byte("hello world"),
					},
					Context: publisher.ctx,
				})
				require.Nil(t, rr.Message)
			},
		},
		{
			name: "publish QoS=1 topic not specified",
			test: func(t *testing.T, s *store.Store, eh events.Handler, m *monitor.Mqtt) {
				publisher := newClient("publisher", s)
				publisher.clientCtx.ProtocolVersion = 5
				defer publisher.close()

				publisher.connect()

				rr := publisher.send(&mqtt.Message{
					Header: &mqtt.Header{
						QoS:    1,
						Retain: false,
					},
					Payload: &mqtt.PublishRequest{
						MessageId: uint16(123),
						Topic:     "/foo/bar",
						Data:      []byte("hello world"),
					},
					Context: publisher.ctx,
				})
				require.NotNil(t, rr.Message)
				res := rr.Message.Payload.(*mqtt.PublishResponse)
				require.Equal(t, uint16(123), res.MessageId)
				require.Equal(t, mqtt.TopicNameInvalid, res.ReasonCode)
			},
		},
		{
			name: "publish QoS=1 topic specified",
			test: func(t *testing.T, s *store.Store, eh events.Handler, m *monitor.Mqtt) {
				s.Update(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("test-server", "", ""),
					asyncapi3test.WithChannel("/foo/bar",
						asyncapi3test.WithMessage("msg-name"),
					),
				))

				publisher := newClient("publisher", s)
				defer publisher.close()

				publisher.connect()

				rr := publisher.send(&mqtt.Message{
					Header: &mqtt.Header{
						QoS:    1,
						Retain: false,
					},
					Payload: &mqtt.PublishRequest{
						MessageId: uint16(123),
						Topic:     "/foo/bar",
						Data:      []byte("hello world"),
					},
					Context: publisher.ctx,
				})
				require.NotNil(t, rr.Message)
				res := rr.Message.Payload.(*mqtt.PublishResponse)
				require.Equal(t, uint16(123), res.MessageId)
				require.Equal(t, mqtt.PublishSuccess, res.ReasonCode)

				evts := eh.GetEvents(events.NewTraits().WithNamespace("mqtt").With("type", "message"))
				require.Len(t, evts, 1)
				d := evts[0].Data.(*store.LogMessage)
				require.Equal(t, "/foo/bar", d.Topic)
				require.Equal(t, "publisher", d.ClientId)
				require.Equal(t, "msg-name", d.MessageId)
				require.Equal(t, "hello world", d.Message.Value)
				require.Equal(t, "publisher", d.ClientId)

				require.Equal(t, float64(1), m.Messages.Sum(metrics.NewQuery()))
				require.Equal(t, float64(1), m.Messages.WithLabel("test-server", "/foo/bar").Value())
				require.Greater(t, m.LastMessage.WithLabel("test-server", "/foo/bar").Value(), float64(1))
			},
		},
		{
			name: "script message records the script file in the event",
			test: func(t *testing.T, s *store.Store, eh events.Handler, m *monitor.Mqtt) {
				s.Update(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("test-server", "", ""),
					asyncapi3test.WithChannel("/foo/bar",
						asyncapi3test.WithMessage("msg-name"),
					),
				))

				reason, err := s.Publish(
					&mqtt.PublishRequest{Topic: "/foo/bar", Data: []byte("hello world")},
					store.PublishArgs{ClientId: "mokapi-script", ScriptFile: "script.js"},
				)
				require.NoError(t, err)
				require.Equal(t, mqtt.PublishSuccess, reason)

				evts := eh.GetEvents(events.NewTraits().WithNamespace("mqtt").With("type", "message"))
				require.Len(t, evts, 1)
				d := evts[0].Data.(*store.LogMessage)
				require.Equal(t, "mokapi-script", d.ClientId)
				require.Equal(t, "script.js", d.ScriptFile)
			},
		},
		{
			name: "publish QoS=1 topic specified message not valid",
			test: func(t *testing.T, s *store.Store, eh events.Handler, m *monitor.Mqtt) {
				s.Update(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("test-server", "", ""),
					asyncapi3test.WithChannel("/foo/bar",
						asyncapi3test.WithMessage("bar", asyncapi3test.WithPayload(schematest.New("integer"))),
					),
				))

				publisher := newClient("publisher", s)
				publisher.clientCtx.ProtocolVersion = 5
				defer publisher.close()

				publisher.connect()

				rr := publisher.send(&mqtt.Message{
					Header: &mqtt.Header{
						QoS:    1,
						Retain: false,
					},
					Payload: &mqtt.PublishRequest{
						MessageId: uint16(123),
						Topic:     "/foo/bar",
						Data:      []byte("hello world"),
					},
					Context: publisher.ctx,
				})
				require.NotNil(t, rr.Message)
				res := rr.Message.Payload.(*mqtt.PublishResponse)
				require.Equal(t, uint16(123), res.MessageId)
				require.Equal(t, mqtt.PayloadFormatInvalid, res.ReasonCode)
			},
		},
		{
			name: "publish with one consumer QoS=1",
			test: func(t *testing.T, s *store.Store, eh events.Handler, m *monitor.Mqtt) {
				s.Update(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("test-server", "", ""),
					asyncapi3test.WithChannel("/foo/bar",
						asyncapi3test.WithMessage("bar", asyncapi3test.WithPayload(schematest.New("string"))),
					),
				))

				publisher := newClient("publisher", s)
				defer publisher.close()
				consumer := newClient("consumer", s)
				defer consumer.close()

				publisher.connect()
				consumer.connect()

				// subscribe
				consumer.send(&mqtt.Message{
					Payload: &mqtt.SubscribeRequest{
						MessageId: 1,
						Topics: []mqtt.SubscribeTopic{
							{
								Name: "/foo/bar",
								QoS:  1,
							},
						},
					},
					Context: consumer.ctx,
				})

				// publish
				publisher.send(&mqtt.Message{
					Header: &mqtt.Header{
						QoS:    1,
						Retain: false,
					},
					Payload: &mqtt.PublishRequest{
						MessageId: 11,
						Topic:     "/foo/bar",
						Data:      []byte("hello world"),
					},
					Context: publisher.ctx,
				})

				_ = consumer.conn.SetReadDeadline(time.Now().Add(1 * time.Second))
				res := &mqtt.Message{}
				err := res.Read(consumer.conn, consumer.clientCtx)
				require.NoError(t, err)
				require.NotNil(t, res)
				pub := res.Payload.(*mqtt.PublishRequest)
				require.Equal(t, uint16(1), pub.MessageId)
				require.Equal(t, "/foo/bar", pub.Topic)
				require.Equal(t, []byte("hello world"), pub.Data)
			},
		},
		{
			name: "consumer subscribes after published retain message QoS=1",
			test: func(t *testing.T, s *store.Store, eh events.Handler, m *monitor.Mqtt) {
				s.Update(asyncapi3test.NewConfig(asyncapi3test.WithChannel("/foo/bar")))

				publisher := newClient("publisher", s)
				defer publisher.close()
				consumer := newClient("consumer", s)
				defer consumer.close()

				publisher.connect()
				consumer.connect()

				// publish
				publisher.send(&mqtt.Message{
					Header: &mqtt.Header{
						QoS:    1,
						Retain: true,
					},
					Payload: &mqtt.PublishRequest{
						MessageId: 11,
						Topic:     "/foo/bar",
						Data:      []byte("hello world"),
					},
					Context: publisher.ctx,
				})

				time.Sleep(500 * time.Millisecond)
				// subscribe
				consumer.send(&mqtt.Message{
					Payload: &mqtt.SubscribeRequest{
						MessageId: 1,
						Topics: []mqtt.SubscribeTopic{
							{
								Name: "/foo/bar",
								QoS:  1,
							},
						},
					},
					Context: consumer.ctx,
				})

				consumer.conn.SetReadDeadline(time.Now().Add(1 * time.Second))
				res := &mqtt.Message{}
				err := res.Read(consumer.conn, consumer.clientCtx)
				require.NoError(t, err)
				require.NotNil(t, res)
				pub := res.Payload.(*mqtt.PublishRequest)
				require.Equal(t, uint16(1), pub.MessageId)
				require.Equal(t, "/foo/bar", pub.Topic)
				require.Equal(t, []byte("hello world"), pub.Data)
			},
		},
		{
			name: "retained publish with empty payload removes the retained message",
			test: func(t *testing.T, s *store.Store, eh events.Handler, m *monitor.Mqtt) {
				s.Update(asyncapi3test.NewConfig(asyncapi3test.WithChannel("/foo/bar")))

				publisher := newClient("publisher", s)
				defer publisher.close()
				publisher.connect()

				publishRetained(publisher, "/foo/bar", []byte("hello world"))
				publishRetained(publisher, "/foo/bar", []byte{})

				topic, ok := s.Topic("/foo/bar")
				require.True(t, ok)
				require.Nil(t, topic.Retained)
			},
		},
		{
			name: "consumer subscribes after retained message was removed by empty payload",
			test: func(t *testing.T, s *store.Store, eh events.Handler, m *monitor.Mqtt) {
				s.Update(asyncapi3test.NewConfig(asyncapi3test.WithChannel("/foo/bar")))

				publisher := newClient("publisher", s)
				defer publisher.close()
				publisher.connect()

				publishRetained(publisher, "/foo/bar", []byte("hello world"))
				publishRetained(publisher, "/foo/bar", []byte{})
				// connect after publishing, so no asynchronous delivery of the earlier messages can reach the consumer
				consumer := newClient("consumer", s)
				defer consumer.close()
				consumer.connect()
				subscribe(consumer, "/foo/bar")

				consumer.conn.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
				res := &mqtt.Message{}
				err := res.Read(consumer.conn, consumer.clientCtx)
				require.True(t, os.IsTimeout(err), "no retained message expected, got: %v", err)
			},
		},
		{
			name: "connected consumer receives retained message with empty payload",
			test: func(t *testing.T, s *store.Store, eh events.Handler, m *monitor.Mqtt) {
				s.Update(asyncapi3test.NewConfig(asyncapi3test.WithChannel("/foo/bar")))

				publisher := newClient("publisher", s)
				defer publisher.close()
				consumer := newClient("consumer", s)
				defer consumer.close()
				publisher.connect()
				consumer.connect()
				subscribe(consumer, "/foo/bar")

				publishRetained(publisher, "/foo/bar", []byte{})

				consumer.conn.SetReadDeadline(time.Now().Add(1 * time.Second))
				res := &mqtt.Message{}
				err := res.Read(consumer.conn, consumer.clientCtx)
				require.NoError(t, err)
				pub := res.Payload.(*mqtt.PublishRequest)
				require.Equal(t, "/foo/bar", pub.Topic)
				require.Empty(t, pub.Data)
			},
		},
		{
			name: "empty payload without retain keeps the retained message",
			test: func(t *testing.T, s *store.Store, eh events.Handler, m *monitor.Mqtt) {
				s.Update(asyncapi3test.NewConfig(asyncapi3test.WithChannel("/foo/bar")))

				publisher := newClient("publisher", s)
				defer publisher.close()
				publisher.connect()

				publishRetained(publisher, "/foo/bar", []byte("hello world"))
				publisher.send(&mqtt.Message{
					Header:  &mqtt.Header{QoS: 0, Retain: false},
					Payload: &mqtt.PublishRequest{Topic: "/foo/bar", Data: []byte{}},
					Context: publisher.ctx,
				})

				topic, ok := s.Topic("/foo/bar")
				require.True(t, ok)
				require.NotNil(t, topic.Retained)
				require.Equal(t, []byte("hello world"), topic.Retained.Data)
			},
		},
		{
			name: "consumer subscribes but is offline when publishing QoS=1",
			test: func(t *testing.T, s *store.Store, eh events.Handler, m *monitor.Mqtt) {
				s.RetryInterval = 500 * time.Millisecond
				s.Update(asyncapi3test.NewConfig(asyncapi3test.WithChannel("/foo/bar")))

				publisher := newClient("publisher", s)
				defer publisher.close()
				consumer := newClient("consumer", s)
				defer consumer.close()

				publisher.connect()
				consumer.connect()

				// subscribe
				consumer.send(&mqtt.Message{
					Payload: &mqtt.SubscribeRequest{
						MessageId: 1,
						Topics: []mqtt.SubscribeTopic{
							{
								Name: "/foo/bar",
								QoS:  1,
							},
						},
					},
					Context: consumer.ctx,
				})

				consumer.close()
				time.Sleep(500 * time.Millisecond)

				// publish
				publisher.send(&mqtt.Message{
					Header: &mqtt.Header{
						QoS:    1,
						Retain: true,
					},
					Payload: &mqtt.PublishRequest{
						MessageId: 11,
						Topic:     "/foo/bar",
						Data:      []byte("hello world"),
					},
					Context: publisher.ctx,
				})

				time.Sleep(500 * time.Millisecond)

				consumer = newClient("consumer", s)
				defer consumer.close()
				connected := consumer.connectAsync()

				consumer.conn.SetReadDeadline(time.Now().Add(1 * time.Second))
				res := &mqtt.Message{}
				err := res.Read(consumer.conn, consumer.clientCtx)
				require.NoError(t, err)
				require.NotNil(t, res)
				pub := res.Payload.(*mqtt.PublishRequest)
				require.Equal(t, uint16(1), pub.MessageId)
				require.Equal(t, "/foo/bar", pub.Topic)
				require.Equal(t, []byte("hello world"), pub.Data)
				<-connected

				// broker should send the message again because no ACK was sent
				consumer.conn.SetReadDeadline(time.Now().Add(1 * time.Second))
				res = &mqtt.Message{}
				err = res.Read(consumer.conn, consumer.clientCtx)
				require.NoError(t, err)
				require.NotNil(t, res)
				pub = res.Payload.(*mqtt.PublishRequest)
				require.Equal(t, uint16(1), pub.MessageId)
				require.Equal(t, "/foo/bar", pub.Topic)
				require.Equal(t, []byte("hello world"), pub.Data)

				consumer.send(&mqtt.Message{
					Header: &mqtt.Header{
						Type: mqtt.PUBACK,
					},
					Payload: &mqtt.PublishResponse{MessageId: pub.MessageId},
					Context: consumer.ctx,
				})

				// no further message should be received
				consumer.requireNothingReceivedFor(t, 1*time.Second)
			},
		},
		{
			name: "publish topic with parameter",
			test: func(t *testing.T, s *store.Store, eh events.Handler, m *monitor.Mqtt) {
				s.Update(asyncapi3test.NewConfig(
					asyncapi3test.WithInfo("test-server", "", ""),
					asyncapi3test.WithChannel("sensors/{sensorId}/data",
						asyncapi3test.WithParameter(
							"sensorId", &asyncapi3.Parameter{},
						),
					),
				))

				publisher := newClient("publisher", s)
				defer publisher.close()

				publisher.connect()

				rr := publisher.send(&mqtt.Message{
					Header: &mqtt.Header{
						QoS:    1,
						Retain: false,
					},
					Payload: &mqtt.PublishRequest{
						MessageId: uint16(123),
						Topic:     "sensors/1234z/data",
						Data:      []byte("hello world"),
					},
					Context: publisher.ctx,
				})
				require.NotNil(t, rr.Message)
				res := rr.Message.Payload.(*mqtt.PublishResponse)
				require.Equal(t, uint16(123), res.MessageId)
				require.Equal(t, mqtt.PublishSuccess, res.ReasonCode)

				evts := eh.GetEvents(events.
					NewTraits().
					WithNamespace("mqtt").
					WithName("test-server").
					With("topic", "sensors/{sensorId}/data").
					With("type", "message"),
				)
				require.Len(t, evts, 1)
				d := evts[0].Data.(*store.LogMessage)
				require.Equal(t, "sensors/1234z/data", d.Topic)
				require.Equal(t, "publisher", d.ClientId)
				require.Equal(t, "hello world", d.Message.Value)
				require.Equal(t, "namespace=mqtt, name=test-server, clientId=publisher, instance=sensors/1234z/data, topic=sensors/{sensorId}/data, type=message", evts[0].Traits.String())

				require.Equal(t, 1.0, m.Messages.Sum(
					metrics.NewQuery(metrics.ByLabel("topic", "sensors/{sensorId}/data"))),
				)
				require.Equal(t, 0.0, m.Messages.WithLabel("test-server", "sensors/{sensorId}/data").Value())
				require.Greater(t, m.LastMessage.WithLabel("test-server", "sensors/{sensorId}/data", "sensors/1234z/data").Value(), float64(1))
				require.Equal(t, 1.0, m.Messages.Sum(
					metrics.NewQuery(
						metrics.ByLabel("topic", "sensors/{sensorId}/data"),
						metrics.ByLabel("instance", "sensors/1234z/data"),
					),
				))
			},
		},
		{
			name: "a message to an unknown topic is a failed event, but not counted",
			test: func(t *testing.T, _ *store.Store, _ events.Handler, m *monitor.Mqtt) {
				sm := &events.StoreManager{}
				sm.SetStore(5, events.NewTraits().WithNamespace("mqtt").WithName("test-server"))
				s := store.New(asyncapi3test.NewConfig(asyncapi3test.WithInfo("test-server", "", "")),
					enginetest.NewEngine(), sm, m)
				defer s.Close()
				publisher := newClient("publisher", s)
				defer publisher.close()
				publisher.connect()

				publisher.send(&mqtt.Message{
					Header:  &mqtt.Header{QoS: 0},
					Payload: &mqtt.PublishRequest{Topic: "/unknown", Data: []byte("hello")},
					Context: publisher.ctx,
				})

				evts := sm.GetEvents(events.NewTraits().WithNamespace("mqtt").With("type", "message"))
				require.Len(t, evts, 1)
				require.Equal(t, "namespace=mqtt, name=test-server, clientId=publisher, topic=/unknown, type=message", evts[0].Traits.String())
				d := evts[0].Data.(*store.LogMessage)
				require.Equal(t, "/unknown", d.Topic)
				require.Equal(t, "hello", d.Message.Value)
				require.Equal(t, "publisher", d.ClientId)
				require.Equal(t, events.Rejected("topic /unknown not found"), d.Failure())
				require.Equal(t, 0.0, m.Messages.Sum(metrics.NewQuery()))
				require.Equal(t, 0.0, m.LastMessage.Value(metrics.NewQuery()))
			},
		},
	}

	logrus.SetOutput(io.Discard)

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			eh := &eventstest.Handler{}
			m := monitor.NewMqtt()
			s := store.New(
				asyncapi3test.NewConfig(asyncapi3test.WithInfo("test-server", "", "")),
				enginetest.NewEngine(),
				eh,
				m,
			)
			defer s.Close()

			tc.test(t, s, eh, m)
		})
	}
}

func TestPublish_ValidationErrors(t *testing.T) {
	price := "/price"
	typeViolation := []events.ValidationError{{Path: &price, Keyword: "type", Message: "invalid type, expected number but got string"}}
	schemaOfPrice := schematest.New("object", schematest.WithProperty("price", schematest.New("number")))

	manyProperties := schematest.New("object")
	var many []string
	for i := range 21 {
		name := fmt.Sprintf("p%02d", i)
		schematest.WithProperty(name, schematest.New("number"))(manyProperties)
		many = append(many, fmt.Sprintf(`"%s":"x"`, name))
	}

	// publishFunc sends the message the way a client or a script does
	type publishFunc func(t *testing.T, s *store.Store, topic string, data []byte, qos byte)
	client := publishFunc(func(_ *testing.T, s *store.Store, topic string, data []byte, qos byte) {
		publisher := newClient("publisher", s)
		defer publisher.close()
		publisher.connect()
		publisher.send(&mqtt.Message{
			Header:  &mqtt.Header{QoS: qos},
			Payload: &mqtt.PublishRequest{MessageId: 1, Topic: topic, Data: data},
			Context: publisher.ctx,
		})
	})
	script := publishFunc(func(_ *testing.T, s *store.Store, topic string, data []byte, qos byte) {
		_, _ = s.Publish(&mqtt.PublishRequest{Topic: topic, Data: data}, store.PublishArgs{QoS: qos, ScriptFile: "script.js"})
	})

	testcases := []struct {
		name       string
		schema     *schema.Schema
		emitter    common.EventEmitter
		publish    publishFunc
		topic      string
		data       string
		violations []events.ValidationError
		count      int
		// length is the number of violations, if they aren't compared one by one
		length int
	}{
		{name: "client", publish: client, data: `{"price":"1"}`, violations: typeViolation},
		{name: "script", publish: script, data: `{"price":"1"}`, violations: typeViolation},
		{name: "value changed by a handler", emitter: changeValue(`{"price":"1"}`), publish: client, data: `{"price":1}`, violations: typeViolation},
		{
			name:    "malformed JSON",
			publish: client,
			data:    `hello`,
			violations: []events.ValidationError{{
				Message: "invalid json format: invalid character 'h' looking for beginning of value",
			}},
		},
		{name: "cut list", schema: manyProperties, publish: client, data: "{" + strings.Join(many, ",") + "}", length: 20, count: 21},
		{name: "unknown topic", publish: client, topic: "/unknown", data: `{"price":"1"}`},
		{name: "binding", publish: client, data: `{"price":1}`},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.schema == nil {
				tc.schema = schemaOfPrice
			}
			if tc.emitter == nil {
				tc.emitter = enginetest.NewEngine()
			}
			if tc.topic == "" {
				tc.topic = "/foo"
			}
			cfg := asyncapi3test.NewConfig(
				asyncapi3test.WithInfo("test-server", "", ""),
				asyncapi3test.WithChannel("/foo",
					asyncapi3test.WithMessage("foo",
						asyncapi3test.WithContentType("application/json"),
						asyncapi3test.WithPayload(tc.schema),
					),
				),
			)
			var qos byte = 1
			if tc.name == "binding" {
				ch := cfg.Channels["/foo"]
				asyncapi3test.WithOperation("send",
					asyncapi3test.WithOperationAction("send"),
					asyncapi3test.WithOperationChannel(ch.Value),
				)(cfg)
				cfg.Operations["send"].Value.Bindings = &asyncapi3.OperationBindings{Mqtt: asyncapi3.MqttOperationBindings{Qos: new(0)}}
				require.NoError(t, cfg.Parse(dynamictest.NewConfig(cfg), &dynamictest.Reader{}))
			}
			eh := &eventstest.Handler{}
			s := store.New(cfg, tc.emitter, eh, monitor.NewMqtt())
			defer s.Close()

			tc.publish(t, s, tc.topic, []byte(tc.data), qos)

			evts := eh.GetEvents(events.NewTraits().WithNamespace("mqtt").With("type", "message"))
			require.Len(t, evts, 1)
			l := evts[0].Data.(*store.LogMessage)
			require.NotEmpty(t, l.Error)
			requireNoControlCharacters(t, l.Error)
			require.Equal(t, tc.count, l.ValidationErrorCount)
			if tc.length > 0 {
				require.Len(t, l.ValidationErrors, tc.length)
			} else {
				require.Equal(t, tc.violations, l.ValidationErrors)
			}
		})
	}
}

// MQTT 5 (1.5.4) forbids control characters in UTF-8 strings. Clients such as
// mosquitto_pub reject the whole PUBACK as malformed otherwise and never see the reason code.
func TestPublish_QoS1ReasonString(t *testing.T) {
	publishQoS1 := func(t *testing.T, emitter common.EventEmitter, payload *schema.Schema, data string) *mqtt.PublishResponse {
		s := store.New(asyncapi3test.NewConfig(
			asyncapi3test.WithInfo("test-server", "", ""),
			asyncapi3test.WithChannel("/foo/bar",
				asyncapi3test.WithMessage("bar",
					asyncapi3test.WithContentType("application/json"),
					asyncapi3test.WithPayload(payload),
				),
			),
		), emitter, &eventstest.Handler{}, monitor.NewMqtt())
		defer s.Close()

		publisher := newClient("publisher", s)
		publisher.clientCtx.ProtocolVersion = 5
		defer publisher.close()
		publisher.connect()

		rr := publisher.send(&mqtt.Message{
			Header: &mqtt.Header{QoS: 1},
			Payload: &mqtt.PublishRequest{
				MessageId: uint16(123),
				Topic:     "/foo/bar",
				Data:      []byte(data),
			},
			Context: publisher.ctx,
		})

		res := rr.Message.Payload.(*mqtt.PublishResponse)
		require.Equal(t, mqtt.PayloadFormatInvalid, res.ReasonCode)
		return res
	}

	t.Run("single validation error", func(t *testing.T) {
		res := publishQoS1(t, enginetest.NewEngine(), schematest.New("integer"), `"hello world"`)

		require.Equal(t,
			"1 validation error: /: invalid type, expected integer but got string (type)",
			res.Properties.ReasonString())
	})

	t.Run("several validation errors", func(t *testing.T) {
		payload := schematest.New("object",
			schematest.WithProperty("a", schematest.New("integer")),
			schematest.WithProperty("b", schematest.New("integer")),
		)
		res := publishQoS1(t, enginetest.NewEngine(), payload, `{"a": "x", "b": "y"}`)

		reason := res.Properties.ReasonString()
		require.Contains(t, reason, "2 validation errors: ")
		require.Contains(t, reason, "/a: invalid type, expected integer but got string (type)")
		require.Contains(t, reason, "; /b: invalid type, expected integer but got string (type)")
		requireNoControlCharacters(t, reason)
	})

	t.Run("value changed by handler", func(t *testing.T) {
		res := publishQoS1(t, changeValue(`"hello world"`), schematest.New("integer"), `1`)

		require.Equal(t,
			"1 validation error: /: invalid type, expected integer but got string (type)",
			res.Properties.ReasonString())
	})
}

func requireNoControlCharacters(t *testing.T, s string) {
	for _, r := range s {
		require.Falsef(t, unicode.IsControl(r), "contains control character %U: %q", r, s)
	}
}

type client struct {
	ctx       context.Context
	clientCtx *mqtt.ClientContext
	conn      net.Conn
	handler   mqtt.Handler
}

func newClient(clientId string, handler mqtt.Handler) *client {
	ctx, conn := mqtttest.NewTestClientContext()
	c := &client{
		ctx:       ctx,
		clientCtx: mqtt.ClientFromContext(ctx),
		conn:      conn,
		handler:   handler,
	}
	c.clientCtx.ClientId = clientId
	return c
}

func (c *client) close() {
	c.conn.Close()
}

func (c *client) connect() *mqtttest.MessageRecorder {
	rr := mqtttest.NewRecorder()
	c.handler.ServeMessage(rr, &mqtt.Message{
		Payload: &mqtt.ConnectRequest{
			ClientId: c.clientCtx.ClientId,
		},
		Context: c.ctx,
	})
	return rr
}

// connectKeepingSession sets a Session Expiry Interval, without one the session of an MQTT 5 client
// ends with its connection (MQTT 5 3.1.2.11.2).
func (c *client) connectKeepingSession() *mqtttest.MessageRecorder {
	return c.send(&mqtt.Message{
		Payload: &mqtt.ConnectRequest{
			ClientId:   c.clientCtx.ClientId,
			Properties: mqtt.Properties{mqtt.SessionExpiryInterval: int32(60)},
		},
		Context: c.ctx,
	})
}

// connectAsync handles the CONNECT on its own goroutine. The store sends the queued messages of a
// resumed session before it returns, and a pipe blocks the sender until the test reads them. The
// channel is closed when the CONNECT is handled.
func (c *client) connectAsync() <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.connect()
	}()
	return done
}

func publishRetained(c *client, topic string, data []byte) {
	c.send(&mqtt.Message{
		Header:  &mqtt.Header{QoS: 0, Retain: true},
		Payload: &mqtt.PublishRequest{Topic: topic, Data: data},
		Context: c.ctx,
	})
}

func subscribe(c *client, topic string) {
	c.send(&mqtt.Message{
		Payload: &mqtt.SubscribeRequest{
			MessageId: 1,
			Topics:    []mqtt.SubscribeTopic{{Name: topic, QoS: 0}},
		},
		Context: c.ctx,
	})
}

func (c *client) send(r *mqtt.Message) *mqtttest.MessageRecorder {
	rr := mqtttest.NewRecorder()
	c.handler.ServeMessage(rr, r)
	return rr
}

func TestTopic_Config(t *testing.T) {
	ch := asyncapi3test.NewChannel(
		asyncapi3test.WithChannelAddress("foo"),
		asyncapi3test.WithMessage("typed", asyncapi3test.WithPayload(schematest.New("object"))),
	)
	s := store.New(
		asyncapi3test.NewConfig(
			asyncapi3test.WithInfo("test-server", "", ""),
			asyncapi3test.AddChannel("foo", ch),
		),
		enginetest.NewEngine(), &eventstest.Handler{}, monitor.NewMqtt(),
	)
	defer s.Close()

	topic, ok := s.Topic("foo")
	require.True(t, ok)
	require.Same(t, ch, topic.Config())
}
