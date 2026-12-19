package asyncapi3_test

import (
	"encoding/json"
	"mokapi/providers/asyncapi3"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMqttBindingsServer_JSON(t *testing.T) {
	testcases := []struct {
		name   string
		config string
		test   func(t *testing.T, b *asyncapi3.ServerBindings, err error)
	}{
		{
			name:   "bindings are not an object",
			config: `{"mqtt":"foo"}`,
			test: func(t *testing.T, b *asyncapi3.ServerBindings, err error) {
				require.Error(t, err)
			},
		},
		{
			name: "all fields",
			config: `{"mqtt":{"bindingVersion":"0.2.0","clientId":"dashboard","cleanSession":false,
"lastWill":{"topic":"will","qos":1,"message":"gone","retain":true},
"keepAlive":60,"sessionExpiryInterval":30,"maximumPacketSize":1200}}`,
			test: func(t *testing.T, b *asyncapi3.ServerBindings, err error) {
				require.NoError(t, err)
				m := b.Mqtt
				require.Equal(t, "dashboard", m.ClientId)
				require.Equal(t, false, *m.CleanSession)
				require.Equal(t, &asyncapi3.MqttLastWill{Topic: "will", Qos: intPtr(1), Message: "gone", Retain: boolPtr(true)}, m.LastWill)
				require.Equal(t, 60, *m.KeepAlive)
				require.Equal(t, 30, *m.SessionExpiryInterval)
				require.Equal(t, 1200, *m.MaximumPacketSize)
			},
		},
		{
			name:   "nothing set",
			config: `{"mqtt":{"bindingVersion":"0.2.0"}}`,
			test: func(t *testing.T, b *asyncapi3.ServerBindings, err error) {
				require.NoError(t, err)
				require.True(t, b.Mqtt.IsSet())
				require.Nil(t, b.Mqtt.CleanSession)
				require.Nil(t, b.Mqtt.LastWill)
				require.Nil(t, b.Mqtt.KeepAlive)
			},
		},
		{
			name:   "sessionExpiryInterval as schema is not typed",
			config: `{"mqtt":{"sessionExpiryInterval":{"type":"integer"}}}`,
			test: func(t *testing.T, b *asyncapi3.ServerBindings, err error) {
				require.NoError(t, err)
				require.Nil(t, b.Mqtt.SessionExpiryInterval)
			},
		},
		{
			name:   "clientId is not a string",
			config: `{"mqtt":{"clientId":1}}`,
			test: func(t *testing.T, b *asyncapi3.ServerBindings, err error) {
				require.EqualError(t, err, "invalid clientId: cannot unmarshal float64 to string: 1")
			},
		},
		{
			name:   "cleanSession is not a bool",
			config: `{"mqtt":{"cleanSession":"yes"}}`,
			test: func(t *testing.T, b *asyncapi3.ServerBindings, err error) {
				require.EqualError(t, err, "invalid cleanSession: cannot unmarshal string to bool: yes")
			},
		},
		{
			name:   "keepAlive is not an integer",
			config: `{"mqtt":{"keepAlive":1.5}}`,
			test: func(t *testing.T, b *asyncapi3.ServerBindings, err error) {
				require.EqualError(t, err, "invalid keepAlive: cannot unmarshal float64 to int: 1.5")
			},
		},
		{
			name:   "keepAlive is negative",
			config: `{"mqtt":{"keepAlive":-1}}`,
			test: func(t *testing.T, b *asyncapi3.ServerBindings, err error) {
				require.EqualError(t, err, "invalid keepAlive: expected at least 0, got -1")
			},
		},
		{
			name:   "lastWill is not an object",
			config: `{"mqtt":{"lastWill":"foo"}}`,
			test: func(t *testing.T, b *asyncapi3.ServerBindings, err error) {
				require.EqualError(t, err, "invalid lastWill: cannot unmarshal string to object: foo")
			},
		},
		{
			name:   "lastWill qos out of range",
			config: `{"mqtt":{"lastWill":{"topic":"t","qos":3}}}`,
			test: func(t *testing.T, b *asyncapi3.ServerBindings, err error) {
				require.EqualError(t, err, "invalid lastWill: invalid qos: expected 0 to 2, got 3")
			},
		},
		{
			name:   "lastWill retain is not a bool",
			config: `{"mqtt":{"lastWill":{"retain":"yes"}}}`,
			test: func(t *testing.T, b *asyncapi3.ServerBindings, err error) {
				require.EqualError(t, err, "invalid lastWill.retain: cannot unmarshal string to bool: yes")
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			b := &asyncapi3.ServerBindings{}
			err := json.Unmarshal([]byte(tc.config), b)
			tc.test(t, b, err)
		})
	}
}

func TestMqttBindingsOperation_JSON(t *testing.T) {
	testcases := []struct {
		name   string
		config string
		test   func(t *testing.T, b *asyncapi3.OperationBindings, err error)
	}{
		{
			name:   "all fields",
			config: `{"mqtt":{"bindingVersion":"0.2.0","qos":2,"retain":true,"messageExpiryInterval":60}}`,
			test: func(t *testing.T, b *asyncapi3.OperationBindings, err error) {
				require.NoError(t, err)
				require.Equal(t, 2, *b.Mqtt.Qos)
				require.Equal(t, true, *b.Mqtt.Retain)
				require.Equal(t, 60, *b.Mqtt.MessageExpiryInterval)
			},
		},
		{
			name:   "retain false is not nil",
			config: `{"mqtt":{"retain":false,"qos":0}}`,
			test: func(t *testing.T, b *asyncapi3.OperationBindings, err error) {
				require.NoError(t, err)
				require.Equal(t, false, *b.Mqtt.Retain)
				require.Equal(t, 0, *b.Mqtt.Qos)
				require.Nil(t, b.Mqtt.MessageExpiryInterval)
			},
		},
		{
			name:   "messageExpiryInterval as schema is not typed",
			config: `{"mqtt":{"messageExpiryInterval":{"type":"integer","minimum":1}}}`,
			test: func(t *testing.T, b *asyncapi3.OperationBindings, err error) {
				require.NoError(t, err)
				require.Nil(t, b.Mqtt.MessageExpiryInterval)
			},
		},
		{
			name:   "qos is 3",
			config: `{"mqtt":{"qos":3}}`,
			test: func(t *testing.T, b *asyncapi3.OperationBindings, err error) {
				require.EqualError(t, err, "invalid qos: expected 0 to 2, got 3")
			},
		},
		{
			name:   "qos is negative",
			config: `{"mqtt":{"qos":-1}}`,
			test: func(t *testing.T, b *asyncapi3.OperationBindings, err error) {
				require.EqualError(t, err, "invalid qos: expected 0 to 2, got -1")
			},
		},
		{
			name:   "qos is a string",
			config: `{"mqtt":{"qos":"1"}}`,
			test: func(t *testing.T, b *asyncapi3.OperationBindings, err error) {
				require.EqualError(t, err, "invalid qos: cannot unmarshal string to int: 1")
			},
		},
		{
			name:   "retain is not a bool",
			config: `{"mqtt":{"retain":1}}`,
			test: func(t *testing.T, b *asyncapi3.OperationBindings, err error) {
				require.EqualError(t, err, "invalid retain: cannot unmarshal float64 to bool: 1")
			},
		},
		{
			name:   "messageExpiryInterval is negative",
			config: `{"mqtt":{"messageExpiryInterval":-5}}`,
			test: func(t *testing.T, b *asyncapi3.OperationBindings, err error) {
				require.EqualError(t, err, "invalid messageExpiryInterval: expected at least 0, got -5")
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			b := &asyncapi3.OperationBindings{}
			err := json.Unmarshal([]byte(tc.config), b)
			tc.test(t, b, err)
		})
	}
}

func TestMqttBindingsMessage_JSON(t *testing.T) {
	testcases := []struct {
		name   string
		config string
		test   func(t *testing.T, b *asyncapi3.MessageBinding, err error)
	}{
		{
			name: "all fields, responseTopic as string",
			config: `{"mqtt":{"bindingVersion":"0.2.0","contentType":"text/plain","payloadFormatIndicator":1,
"correlationData":{"type":"string","format":"uuid"},"responseTopic":"home/ack"}}`,
			test: func(t *testing.T, b *asyncapi3.MessageBinding, err error) {
				require.NoError(t, err)
				require.Equal(t, "text/plain", b.Mqtt.ContentType)
				require.Equal(t, 1, *b.Mqtt.PayloadFormatIndicator)
				require.NotNil(t, b.Mqtt.CorrelationData)
				s, err := b.Mqtt.CorrelationData.JsonSchema()
				require.NoError(t, err)
				require.Equal(t, "uuid", s.Format)
				topic, err := b.Mqtt.ResponseTopic.JsonSchema()
				require.NoError(t, err)
				require.Equal(t, "home/ack", *topic.Const)
			},
		},
		{
			name:   "responseTopic as schema",
			config: `{"mqtt":{"responseTopic":{"type":"string","pattern":"^home/"}}}`,
			test: func(t *testing.T, b *asyncapi3.MessageBinding, err error) {
				require.NoError(t, err)
				s, err := b.Mqtt.ResponseTopic.JsonSchema()
				require.NoError(t, err)
				require.Equal(t, "^home/", s.Pattern)
			},
		},
		{
			name:   "correlationData as reference",
			config: `{"mqtt":{"correlationData":{"$ref":"#/components/schemas/id"}}}`,
			test: func(t *testing.T, b *asyncapi3.MessageBinding, err error) {
				require.NoError(t, err)
				require.Equal(t, "#/components/schemas/id", b.Mqtt.CorrelationData.Ref)
			},
		},
		{
			name:   "payloadFormatIndicator is 2",
			config: `{"mqtt":{"payloadFormatIndicator":2}}`,
			test: func(t *testing.T, b *asyncapi3.MessageBinding, err error) {
				require.EqualError(t, err, "invalid payloadFormatIndicator: expected 0 to 1, got 2")
			},
		},
		{
			name:   "contentType is not a string",
			config: `{"mqtt":{"contentType":true}}`,
			test: func(t *testing.T, b *asyncapi3.MessageBinding, err error) {
				require.EqualError(t, err, "invalid contentType: cannot unmarshal bool to string: true")
			},
		},
		{
			name:   "correlationData is not a schema",
			config: `{"mqtt":{"correlationData":5}}`,
			test: func(t *testing.T, b *asyncapi3.MessageBinding, err error) {
				require.EqualError(t, err, "invalid correlationData: cannot unmarshal float64 to schema: 5")
			},
		},
		{
			name:   "responseTopic is not a string or schema",
			config: `{"mqtt":{"responseTopic":true}}`,
			test: func(t *testing.T, b *asyncapi3.MessageBinding, err error) {
				require.EqualError(t, err, "invalid responseTopic: cannot unmarshal bool to schema: true")
			},
		},
		{
			name:   "correlationData is not a valid schema",
			config: `{"mqtt":{"correlationData":{"type":5}}}`,
			test: func(t *testing.T, b *asyncapi3.MessageBinding, err error) {
				require.Error(t, err)
				require.Contains(t, err.Error(), "invalid correlationData")
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			b := &asyncapi3.MessageBinding{}
			err := json.Unmarshal([]byte(tc.config), b)
			tc.test(t, b, err)
		})
	}
}

func TestMqttBindingsChannel_JSON(t *testing.T) {
	b := &asyncapi3.ChannelBindings{}
	require.NoError(t, json.Unmarshal([]byte(`{"mqtt":{"bindingVersion":"0.2.0"}}`), b))
	require.True(t, b.Mqtt.IsSet())

	require.Error(t, json.Unmarshal([]byte(`{"mqtt":"foo"}`), &asyncapi3.ChannelBindings{}))
}

func intPtr(i int) *int    { return &i }
func boolPtr(b bool) *bool { return &b }

func TestMqttBindingsMessage_ResponseTopicIsWrittenAsInRead(t *testing.T) {
	testcases := []struct {
		name     string
		config   string
		expected string
	}{
		{
			name:     "plain string",
			config:   `{"mqtt":{"responseTopic":"home/ack"}}`,
			expected: `{"responseTopic":"home/ack"}`,
		},
		{
			name:     "schema with pattern",
			config:   `{"mqtt":{"responseTopic":{"type":"string","pattern":"^home/"}}}`,
			expected: `{"responseTopic":{"type":"string","pattern":"^home/"}}`,
		},
		{
			name:     "schema with a const that is not a string",
			config:   `{"mqtt":{"responseTopic":{"const":5}}}`,
			expected: `{"responseTopic":{"const":5}}`,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			var b asyncapi3.MessageBinding
			require.NoError(t, json.Unmarshal([]byte(tc.config), &b))

			out, err := json.Marshal(b.Mqtt)
			require.NoError(t, err)
			require.JSONEq(t, tc.expected, string(out))
		})
	}
}
