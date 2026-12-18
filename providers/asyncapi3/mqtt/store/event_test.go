package store_test

import (
	"io"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/engine"
	"mokapi/engine/enginetest"
	"mokapi/mqtt"
	"mokapi/providers/asyncapi3/asyncapi3test"
	"mokapi/providers/asyncapi3/mqtt/store"
	"mokapi/runtime/events"
	"mokapi/runtime/events/eventstest"
	"mokapi/runtime/monitor"
	"mokapi/try"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

func TestEvent(t *testing.T) {
	logrus.SetOutput(io.Discard)

	testcases := []struct {
		name   string
		engine *engine.Engine
		test   func(t *testing.T, s *store.Store, eh events.Handler, m *monitor.Mqtt)
	}{
		{
			name: "publish event",
			engine: func() *engine.Engine {
				script := `import { on } from 'mokapi'
export default function() {
  on('mqtt', function(msg) {
    console.log(msg.api, msg.topic, msg.value)
  }, { track: true })
}
`

				e := enginetest.NewEngine()
				err := e.AddScript(dynamic.ConfigEvent{
					Config: dynamictest.NewConfig(script, dynamictest.WithInfo(dynamic.ConfigInfo{Url: try.MustUrl("foo.js")}), dynamictest.WithRaw([]byte(script))),
					Event:  dynamic.Create,
				})
				require.NoError(t, err)
				return e
			}(),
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
				evts := eh.GetEvents(events.NewTraits().WithNamespace("mqtt"))
				require.Len(t, evts, 2)
				d := evts[1].Data.(*store.LogMessage)
				require.Equal(t, "test-server /foo/bar hello world", d.Actions[0].Logs[0].Message)
			},
		},
		{
			name: "update retain",
			engine: func() *engine.Engine {
				script := `import { on } from 'mokapi'
export default function() {
  on('mqtt', function(msg) {
    msg.retain = true
  }, { track: true })
}
`

				e := enginetest.NewEngine()
				err := e.AddScript(dynamic.ConfigEvent{
					Config: dynamictest.NewConfig(script, dynamictest.WithInfo(dynamic.ConfigInfo{Url: try.MustUrl("foo.js")}), dynamictest.WithRaw([]byte(script))),
					Event:  dynamic.Create,
				})
				require.NoError(t, err)
				return e
			}(),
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

				publisher.send(&mqtt.Message{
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
				topic, _ := s.Topic("/foo/bar")
				require.NotNil(t, topic.Retained)

				evts := eh.GetEvents(events.NewTraits().WithNamespace("mqtt"))
				require.Len(t, evts, 2)
				d := evts[1].Data.(*store.LogMessage)
				require.True(t, d.Retain)
			},
		},
		{
			name: "read and change properties",
			engine: func() *engine.Engine {
				script := `import { on } from 'mokapi'
export default function() {
  on('mqtt', function(msg) {
    console.log(msg.qos, msg.contentType, msg.responseTopic, msg.correlationData, msg.messageExpiryInterval)
    msg.responseTopic = 'reply/changed'
    msg.correlationData = 'changed'
    msg.messageExpiryInterval = 5
    msg.qos = 0
  }, { track: true })
}
`

				e := enginetest.NewEngine()
				err := e.AddScript(dynamic.ConfigEvent{
					Config: dynamictest.NewConfig(script, dynamictest.WithInfo(dynamic.ConfigInfo{Url: try.MustUrl("foo.js")}), dynamictest.WithRaw([]byte(script))),
					Event:  dynamic.Create,
				})
				require.NoError(t, err)
				return e
			}(),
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

				expiry := uint32(60)
				publisher.send(&mqtt.Message{
					Header: &mqtt.Header{QoS: 1, Retain: true},
					Payload: &mqtt.PublishRequest{
						Topic: "/foo/bar",
						Data:  []byte("hello world"),
						Properties: mqtt.PublishProperties{
							ContentType:           "text/plain",
							ResponseTopic:         "reply/1",
							CorrelationData:       []byte("abc"),
							MessageExpiryInterval: &expiry,
						},
					},
					Context: publisher.ctx,
				})

				evts := eh.GetEvents(events.NewTraits().WithNamespace("mqtt"))
				require.Len(t, evts, 2)
				d := evts[1].Data.(*store.LogMessage)
				require.Equal(t, "1 text/plain reply/1 abc 60", d.Actions[0].Logs[0].Message)

				topic, _ := s.Topic("/foo/bar")
				p := topic.Retained.Properties
				require.Equal(t, "reply/changed", p.ResponseTopic)
				require.Equal(t, []byte("changed"), p.CorrelationData)
				require.Equal(t, uint32(5), *p.MessageExpiryInterval)
				require.Equal(t, byte(1), topic.Retained.QoS, "QoS is read-only")
			},
		},
		{
			name: "properties not set",
			engine: func() *engine.Engine {
				script := `import { on } from 'mokapi'
export default function() {
  on('mqtt', function(msg) {
    console.log(JSON.stringify([msg.contentType, msg.responseTopic, msg.correlationData, msg.messageExpiryInterval]))
  }, { track: true })
}
`

				e := enginetest.NewEngine()
				err := e.AddScript(dynamic.ConfigEvent{
					Config: dynamictest.NewConfig(script, dynamictest.WithInfo(dynamic.ConfigInfo{Url: try.MustUrl("foo.js")}), dynamictest.WithRaw([]byte(script))),
					Event:  dynamic.Create,
				})
				require.NoError(t, err)
				return e
			}(),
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

				publisher.send(&mqtt.Message{
					Header:  &mqtt.Header{},
					Payload: &mqtt.PublishRequest{Topic: "/foo/bar", Data: []byte("hello world")},
					Context: publisher.ctx,
				})

				evts := eh.GetEvents(events.NewTraits().WithNamespace("mqtt"))
				require.Len(t, evts, 2)
				d := evts[1].Data.(*store.LogMessage)
				require.Equal(t, `["","","",null]`, d.Actions[0].Logs[0].Message)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			eh := &eventstest.Handler{}
			m := monitor.NewMqtt()
			s := store.New(
				asyncapi3test.NewConfig(asyncapi3test.WithInfo("test-server", "", "")),
				tc.engine,
				eh,
				m,
			)
			defer s.Close()

			tc.test(t, s, eh, m)
		})
	}
}
