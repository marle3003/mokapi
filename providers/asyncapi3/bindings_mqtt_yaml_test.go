package asyncapi3_test

import (
	"mokapi/providers/asyncapi3"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestMqttBindings_Yaml(t *testing.T) {
	testcases := []struct {
		name   string
		config string
		test   func(t *testing.T, config *asyncapi3.Config, err error)
	}{
		{
			name: "server bindings",
			config: `
servers:
  test:
    bindings:
      mqtt:
        bindingVersion: 0.2.0
        clientId: dashboard
        cleanSession: true
        lastWill:
          topic: will
          qos: 1
          message: gone
          retain: false
        keepAlive: 60
        sessionExpiryInterval: 30
        maximumPacketSize: 1200
`,
			test: func(t *testing.T, config *asyncapi3.Config, err error) {
				require.NoError(t, err)
				m := config.Servers.Lookup("test").Value.Bindings.Mqtt
				require.Equal(t, "dashboard", m.ClientId)
				require.Equal(t, true, *m.CleanSession)
				require.Equal(t, &asyncapi3.MqttLastWill{Topic: "will", Qos: intPtr(1), Message: "gone", Retain: boolPtr(false)}, m.LastWill)
				require.Equal(t, 60, *m.KeepAlive)
				require.Equal(t, 30, *m.SessionExpiryInterval)
				require.Equal(t, 1200, *m.MaximumPacketSize)
			},
		},
		{
			name: "server bindings are not an object",
			config: `
servers:
  test:
    bindings:
      mqtt: foo
`,
			test: func(t *testing.T, config *asyncapi3.Config, err error) {
				require.Error(t, err)
			},
		},
		{
			name: "server keepAlive is a string",
			config: `
servers:
  test:
    bindings:
      mqtt:
        keepAlive: foo
`,
			test: func(t *testing.T, config *asyncapi3.Config, err error) {
				require.EqualError(t, err, "invalid keepAlive: cannot unmarshal string to int: foo")
			},
		},
		{
			name: "server lastWill qos is 3",
			config: `
servers:
  test:
    bindings:
      mqtt:
        lastWill:
          qos: 3
`,
			test: func(t *testing.T, config *asyncapi3.Config, err error) {
				require.EqualError(t, err, "invalid lastWill: invalid qos: expected 0 to 2, got 3")
			},
		},
		{
			name: "channel bindings",
			config: `
channels:
  test:
    bindings:
      mqtt:
        bindingVersion: 0.2.0
`,
			test: func(t *testing.T, config *asyncapi3.Config, err error) {
				require.NoError(t, err)
				require.True(t, config.Channels["test"].Value.Bindings.Mqtt.IsSet())
			},
		},
		{
			name: "operation bindings",
			config: `
operations:
  test:
    action: send
    bindings:
      mqtt:
        qos: 1
        retain: true
        messageExpiryInterval: 60
`,
			test: func(t *testing.T, config *asyncapi3.Config, err error) {
				require.NoError(t, err)
				m := config.Operations["test"].Value.Bindings.Mqtt
				require.Equal(t, 1, *m.Qos)
				require.Equal(t, true, *m.Retain)
				require.Equal(t, 60, *m.MessageExpiryInterval)
			},
		},
		{
			name: "operation qos is 3",
			config: `
operations:
  test:
    action: send
    bindings:
      mqtt:
        qos: 3
`,
			test: func(t *testing.T, config *asyncapi3.Config, err error) {
				require.EqualError(t, err, "invalid qos: expected 0 to 2, got 3")
			},
		},
		{
			name: "operation retain is a string",
			config: `
operations:
  test:
    action: send
    bindings:
      mqtt:
        retain: "yes"
`,
			test: func(t *testing.T, config *asyncapi3.Config, err error) {
				require.EqualError(t, err, "invalid retain: cannot unmarshal string to bool: yes")
			},
		},
		{
			name: "operation messageExpiryInterval is negative",
			config: `
operations:
  test:
    action: send
    bindings:
      mqtt:
        messageExpiryInterval: -1
`,
			test: func(t *testing.T, config *asyncapi3.Config, err error) {
				require.EqualError(t, err, "invalid messageExpiryInterval: expected at least 0, got -1")
			},
		},
		{
			name: "message bindings",
			config: `
components:
  messages:
    test:
      bindings:
        mqtt:
          contentType: text/plain
          payloadFormatIndicator: 0
          correlationData:
            type: string
            format: uuid
          responseTopic: home/ack
`,
			test: func(t *testing.T, config *asyncapi3.Config, err error) {
				require.NoError(t, err)
				m := config.Components.Messages["test"].Value.Bindings.Mqtt
				require.Equal(t, "text/plain", m.ContentType)
				require.Equal(t, 0, *m.PayloadFormatIndicator)
				s, err := m.CorrelationData.JsonSchema()
				require.NoError(t, err)
				require.Equal(t, "uuid", s.Format)
				topic, err := m.ResponseTopic.JsonSchema()
				require.NoError(t, err)
				require.Equal(t, "home/ack", *topic.Const)
			},
		},
		{
			name: "message responseTopic as schema",
			config: `
components:
  messages:
    test:
      bindings:
        mqtt:
          responseTopic:
            type: string
            pattern: ^home/
`,
			test: func(t *testing.T, config *asyncapi3.Config, err error) {
				require.NoError(t, err)
				m := config.Components.Messages["test"].Value.Bindings.Mqtt
				s, err := m.ResponseTopic.JsonSchema()
				require.NoError(t, err)
				require.Equal(t, "^home/", s.Pattern)
			},
		},
		{
			name: "message payloadFormatIndicator is 2",
			config: `
components:
  messages:
    test:
      bindings:
        mqtt:
          payloadFormatIndicator: 2
`,
			test: func(t *testing.T, config *asyncapi3.Config, err error) {
				require.EqualError(t, err, "invalid payloadFormatIndicator: expected 0 to 1, got 2")
			},
		},
		{
			name: "message correlationData is a string",
			config: `
components:
  messages:
    test:
      bindings:
        mqtt:
          correlationData: foo
`,
			test: func(t *testing.T, config *asyncapi3.Config, err error) {
				require.EqualError(t, err, "invalid correlationData: cannot unmarshal string to schema: foo")
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			config := &asyncapi3.Config{}
			err := yaml.Unmarshal([]byte(tc.config), config)
			tc.test(t, config, err)
		})
	}
}
