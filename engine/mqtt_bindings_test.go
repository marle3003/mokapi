package engine_test

import (
	"io"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/config/static"
	"mokapi/engine"
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"mokapi/providers/asyncapi3"
	"mokapi/providers/asyncapi3/mqtt/store"
	"mokapi/runtime"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// mqttBindingsSpec is parsed from YAML because the order of the operations in the
// document decides which operation applies.
const mqttBindingsSpec = `
asyncapi: 3.0.0
info:
  title: foo
  version: '1.0'
channels:
  single:
    address: single
    messages:
      temp:
        contentType: application/json
        payload:
          type: string
          const: warm
        bindings:
          mqtt:
            payloadFormatIndicator: 1
            responseTopic: reply/temp
            correlationData:
              type: string
              const: abc
  multi:
    address: multi
    messages:
      a:
        contentType: application/json
        payload:
          type: string
          const: a
        bindings:
          mqtt:
            contentType: text/a
            responseTopic: reply/a
      b:
        contentType: text/b
        payload:
          type: string
          const: b
        bindings:
          mqtt:
            responseTopic:
              type: string
              enum: [reply/b]
  plain:
    address: plain
    messages:
      msg:
        payload:
          type: string
          const: x
operations:
  receiveMultiAll:
    action: receive
    channel:
      $ref: '#/channels/multi'
    bindings:
      mqtt:
        qos: 2
        messageExpiryInterval: 5
  sendMultiA:
    action: send
    channel:
      $ref: '#/channels/multi'
    messages:
      - $ref: '#/channels/multi/messages/a'
    bindings:
      mqtt:
        qos: 1
        retain: true
        messageExpiryInterval: 60
  sendSingle:
    action: send
    channel:
      $ref: '#/channels/single'
    bindings:
      mqtt:
        qos: 1
        retain: true
        messageExpiryInterval: 60
`

func TestMqttClient_Publish_Bindings(t *testing.T) {
	logrus.SetOutput(io.Discard)

	u32 := func(v uint32) *uint32 { return &v }
	set := func(v bool) common.Optional[bool] { return common.Optional[bool]{IsSet: true, Value: v} }

	testcases := []struct {
		name string
		args common.MqttPublishArgs
		test func(t *testing.T, retained *store.Message)
	}{
		{
			name: "operation and message binding are the defaults",
			args: common.MqttPublishArgs{Topic: "single"},
			test: func(t *testing.T, m *store.Message) {
				require.NotNil(t, m, "retain from operation")
				require.Equal(t, byte(1), m.QoS)
				require.Equal(t, u32(60), m.Properties.MessageExpiryInterval)
				require.Equal(t, "application/json", m.Properties.ContentType)
				require.Equal(t, "reply/temp", m.Properties.ResponseTopic)
				require.Equal(t, []byte("abc"), m.Properties.CorrelationData)
				require.Equal(t, byte(1), *m.Properties.PayloadFormatIndicator)
			},
		},
		{
			name: "script arguments override the bindings",
			args: common.MqttPublishArgs{
				Topic:                 "single",
				QoS:                   common.Optional[byte]{IsSet: true, Value: 0},
				Retain:                set(true),
				MessageExpiryInterval: common.Optional[uint32]{IsSet: true, Value: 0},
				ContentType:           "text/plain",
				ResponseTopic:         "my/reply",
				CorrelationData:       "id-1",
			},
			test: func(t *testing.T, m *store.Message) {
				require.NotNil(t, m)
				require.Equal(t, byte(0), m.QoS)
				require.Equal(t, u32(0), m.Properties.MessageExpiryInterval)
				require.Equal(t, "text/plain", m.Properties.ContentType)
				require.Equal(t, "my/reply", m.Properties.ResponseTopic)
				require.Equal(t, []byte("id-1"), m.Properties.CorrelationData)
			},
		},
		{
			name: "retain false overrides retain true of the binding",
			args: common.MqttPublishArgs{Topic: "single", Retain: set(false)},
			test: func(t *testing.T, m *store.Message) {
				require.Nil(t, m)
			},
		},
		{
			name: "without bindings: QoS 0, only the contentType of the message",
			args: common.MqttPublishArgs{Topic: "plain", Retain: set(true)},
			test: func(t *testing.T, m *store.Message) {
				require.NotNil(t, m)
				require.Equal(t, byte(0), m.QoS)
				require.Nil(t, m.Properties.MessageExpiryInterval)
				require.Nil(t, m.Properties.PayloadFormatIndicator)
				require.Empty(t, m.Properties.ResponseTopic)
				require.Empty(t, m.Properties.CorrelationData)
			},
		},
		{
			name: "no retain without binding or argument",
			args: common.MqttPublishArgs{Topic: "plain"},
			test: func(t *testing.T, m *store.Message) {
				require.Nil(t, m)
			},
		},
		{
			name: "messageId selects the operation of the message",
			args: common.MqttPublishArgs{Topic: "multi", MessageId: "b", Retain: set(true)},
			test: func(t *testing.T, m *store.Message) {
				// sendMultiA does not include b, so receiveMultiAll applies
				require.Equal(t, byte(2), m.QoS)
				require.Equal(t, u32(5), m.Properties.MessageExpiryInterval)
				require.Equal(t, "text/b", m.Properties.ContentType, "message contentType")
				require.Equal(t, "reply/b", m.Properties.ResponseTopic, "generated from schema")
			},
		},
		{
			name: "message binding contentType wins over message contentType",
			args: common.MqttPublishArgs{Topic: "multi", MessageId: "a"},
			test: func(t *testing.T, m *store.Message) {
				require.NotNil(t, m, "retain from sendMultiA")
				require.Equal(t, byte(1), m.QoS)
				require.Equal(t, "text/a", m.Properties.ContentType)
				require.Equal(t, "reply/a", m.Properties.ResponseTopic)
			},
		},
		{
			name: "data selects the message by its payload",
			args: common.MqttPublishArgs{Topic: "multi", Data: common.Optional[any]{IsSet: true, Value: "b"}, Retain: set(true)},
			test: func(t *testing.T, m *store.Message) {
				require.Equal(t, byte(2), m.QoS)
				require.Equal(t, "reply/b", m.Properties.ResponseTopic)
			},
		},
		{
			name: "raw value on a channel with one message uses that message",
			args: common.MqttPublishArgs{Topic: "single", Value: []byte("raw")},
			test: func(t *testing.T, m *store.Message) {
				require.Equal(t, byte(1), m.QoS)
				require.Equal(t, "application/json", m.Properties.ContentType)
				require.Equal(t, "reply/temp", m.Properties.ResponseTopic)
			},
		},
		{
			name: "raw value on a channel with several messages: operation only",
			args: common.MqttPublishArgs{Topic: "multi", Value: []byte("raw")},
			test: func(t *testing.T, m *store.Message) {
				// send before receive: sendMultiA, but no message binding properties
				require.NotNil(t, m)
				require.Equal(t, byte(1), m.QoS)
				require.Equal(t, u32(60), m.Properties.MessageExpiryInterval)
				require.Empty(t, m.Properties.ContentType)
				require.Empty(t, m.Properties.ResponseTopic)
				require.Nil(t, m.Properties.PayloadFormatIndicator)
			},
		},
		{
			name: "raw value with messageId uses the message",
			args: common.MqttPublishArgs{Topic: "multi", MessageId: "a", Value: []byte("raw")},
			test: func(t *testing.T, m *store.Message) {
				require.Equal(t, "reply/a", m.Properties.ResponseTopic)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			var cfg *asyncapi3.Config
			require.NoError(t, yaml.Unmarshal([]byte(mqttBindingsSpec), &cfg))

			app := runtime.New(&static.Config{}, &dynamictest.Reader{})
			info, err := app.Mqtt.Add(getConfig(cfg), enginetest.NewEngine())
			require.NoError(t, err)

			args := tc.args
			_, err = engine.NewMqttClient(app).Publish(&args)
			require.NoError(t, err)

			topic, ok := info.Topic(args.Topic)
			require.True(t, ok)
			tc.test(t, topic.Retained)
		})
	}
}

func TestMqttClient_Publish_BindingsSchemaError(t *testing.T) {
	logrus.SetOutput(io.Discard)

	var cfg *asyncapi3.Config
	require.NoError(t, yaml.Unmarshal([]byte(`
asyncapi: 3.0.0
info:
  title: foo
  version: '1.0'
channels:
  ch:
    address: ch
    messages:
      m:
        bindings:
          mqtt:
            correlationData:
              type: string
              format: ipv6
              pattern: '^$'
              minLength: 5
`), &cfg))
	app := runtime.New(&static.Config{}, &dynamictest.Reader{})
	_, err := app.Mqtt.Add(getConfig(cfg), enginetest.NewEngine())
	require.NoError(t, err)

	_, err = engine.NewMqttClient(app).Publish(&common.MqttPublishArgs{Topic: "ch"})
	require.ErrorContains(t, err, "unable to generate mqtt correlationData")
}
