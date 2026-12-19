package store

import (
	"errors"
	"fmt"
	"mokapi/mqtt"
	"mokapi/providers/asyncapi3"
	"mokapi/providers/asyncapi3/asyncapi3test"
	"mokapi/schema/json/schema/schematest"
	"testing"

	"github.com/stretchr/testify/require"
)

func intPtr(v int) *int    { return &v }
func boolPtr(v bool) *bool { return &v }
func bytePtr(v byte) *byte { return &v }

type operationSpec struct {
	action string
	qos    *int
	retain *bool
}

// newCheckedChannel returns the channel "sensors" with the message "reading" (an object with
// the number celsius) and an operation for every spec, named by the action and its position.
func newCheckedChannel(messageIndicator *int, ops ...operationSpec) *asyncapi3.Channel {
	cfg := asyncapi3test.NewConfig(
		asyncapi3test.WithChannel("sensors",
			asyncapi3test.WithMessage("reading",
				asyncapi3test.WithContentType("application/json"),
				asyncapi3test.WithPayload(schematest.New("object", schematest.WithProperty("celsius", schematest.New("number")))),
			),
		),
	)
	ch := cfg.Channels["sensors"].Value
	if messageIndicator != nil {
		ch.Messages["reading"].Value.Bindings = &asyncapi3.MessageBinding{
			Mqtt: asyncapi3.MqttMessageBindings{PayloadFormatIndicator: messageIndicator},
		}
	}
	for i, spec := range ops {
		op := &asyncapi3.Operation{Action: spec.action, Channel: &asyncapi3.ChannelRef{Value: ch}}
		if spec.qos != nil || spec.retain != nil {
			op.Bindings = &asyncapi3.OperationBindings{Mqtt: asyncapi3.MqttOperationBindings{Qos: spec.qos, Retain: spec.retain}}
		}
		name := spec.action + string(rune('A'+i))
		if cfg.Operations == nil {
			cfg.Operations = map[string]*asyncapi3.OperationRef{}
		}
		cfg.Operations[name] = &asyncapi3.OperationRef{Value: op}
	}
	return ch
}

func TestCheckPublish(t *testing.T) {
	const valid = `{"celsius":20}`

	testcases := []struct {
		name    string
		channel *asyncapi3.Channel
		payload []byte
		qos     byte
		retain  bool
		props   mqtt.PublishProperties

		reason    mqtt.PublishReason
		err       string
		messageId string
	}{
		{
			name:    "no channel is not checked",
			channel: nil,
			payload: []byte("\xff"),
			qos:     2,
			retain:  true,
		},
		{
			name:    "nothing set is not checked",
			channel: newCheckedChannel(nil, operationSpec{action: "send"}),
			payload: []byte(valid),
			qos:     2,
			retain:  true,
		},
		{
			name:    "qos below binding",
			channel: newCheckedChannel(nil, operationSpec{action: "send", qos: intPtr(1)}),
			payload: []byte(valid),
			qos:     0,
		},
		{
			name:    "qos equal to binding",
			channel: newCheckedChannel(nil, operationSpec{action: "send", qos: intPtr(1)}),
			payload: []byte(valid),
			qos:     1,
		},
		{
			name:      "qos above binding",
			channel:   newCheckedChannel(nil, operationSpec{action: "send", qos: intPtr(1)}),
			payload:   []byte(valid),
			qos:       2,
			reason:    mqtt.ImplementationSpecificError,
			err:       "qos 2 exceeds binding qos 1 of operation sendA",
			messageId: "reading",
		},
		{
			name:      "retain flag against retain false",
			channel:   newCheckedChannel(nil, operationSpec{action: "send", retain: boolPtr(false)}),
			payload:   []byte(valid),
			retain:    true,
			reason:    mqtt.ImplementationSpecificError,
			err:       "retain is not allowed by binding of operation sendA",
			messageId: "reading",
		},
		{
			name:    "no retain flag with retain false",
			channel: newCheckedChannel(nil, operationSpec{action: "send", retain: boolPtr(false)}),
			payload: []byte(valid),
		},
		{
			name:    "retain flag with retain true",
			channel: newCheckedChannel(nil, operationSpec{action: "send", retain: boolPtr(true)}),
			payload: []byte(valid),
			retain:  true,
		},
		{
			name:    "no retain flag with retain true",
			channel: newCheckedChannel(nil, operationSpec{action: "send", retain: boolPtr(true)}),
			payload: []byte(valid),
		},
		{
			name:    "retain flag with retain unset",
			channel: newCheckedChannel(nil, operationSpec{action: "send"}),
			payload: []byte(valid),
			retain:  true,
		},
		{
			name:    "schema error",
			channel: newCheckedChannel(nil, operationSpec{action: "send", qos: intPtr(0)}),
			payload: []byte(`{"celsius":"hot"}`),
			qos:     2,
			reason:  mqtt.PayloadFormatInvalid,
			err:     "Validation error count 1:\n\t- #/celsius/type: invalid type, expected number but got string",
		},
		{
			name:    "invalid UTF-8 without any indicator",
			channel: newCheckedChannel(nil),
			payload: []byte(`{"celsius":20,"a":"` + "\xff" + `"}`),
		},
		{
			name:      "valid UTF-8 with message indicator",
			channel:   newCheckedChannel(intPtr(1)),
			payload:   []byte(valid),
			messageId: "reading",
		},
		{
			name:      "invalid UTF-8 with message indicator",
			channel:   newCheckedChannel(intPtr(1)),
			payload:   []byte(`{"celsius":20,"a":"` + "\xff" + `"}`),
			reason:    mqtt.PayloadFormatInvalid,
			err:       "payload is not valid UTF-8 (payloadFormatIndicator 1 of message reading)",
			messageId: "reading",
		},
		{
			name:    "invalid UTF-8 with message indicator 0",
			channel: newCheckedChannel(intPtr(0)),
			payload: []byte(`{"celsius":20,"a":"` + "\xff" + `"}`),
		},
		{
			name:    "invalid UTF-8 with client property",
			channel: newCheckedChannel(nil),
			payload: []byte(`{"celsius":20,"a":"` + "\xff" + `"}`),
			props:   mqtt.PublishProperties{PayloadFormatIndicator: bytePtr(1)},
			reason:  mqtt.PayloadFormatInvalid,
			err:     "payload is not valid UTF-8 (payloadFormatIndicator 1 of publish)",

			messageId: "reading",
		},
		{
			name:    "invalid UTF-8 with client property 0",
			channel: newCheckedChannel(nil),
			payload: []byte(`{"celsius":20,"a":"` + "\xff" + `"}`),
			props:   mqtt.PublishProperties{PayloadFormatIndicator: bytePtr(0)},
		},
		{
			name: "send operation wins over receive operation",
			channel: newCheckedChannel(nil,
				operationSpec{action: "receive", qos: intPtr(2)},
				operationSpec{action: "send", qos: intPtr(0)},
			),
			payload:   []byte(valid),
			qos:       1,
			reason:    mqtt.ImplementationSpecificError,
			err:       "qos 1 exceeds binding qos 0 of operation sendB",
			messageId: "reading",
		},
		{
			name:    "channel without message uses the operation",
			channel: channelWithoutMessage(operationSpec{action: "send", qos: intPtr(1)}),
			payload: []byte("anything"),
			qos:     2,
			reason:  mqtt.ImplementationSpecificError,
			err:     "qos 2 exceeds binding qos 1 of operation sendA",
		},
		{
			name:    "channel without message and operation",
			channel: channelWithoutMessage(),
			payload: []byte("anything"),
			qos:     2,
			retain:  true,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			rej := checkPublish(tc.channel, tc.payload, tc.qos, tc.retain, tc.props)

			if tc.reason == 0 {
				require.Nil(t, rej)
				return
			}
			require.NotNil(t, rej)
			require.Equal(t, tc.reason, rej.Reason)
			require.EqualError(t, rej.Err, tc.err)
			require.Equal(t, tc.messageId, rej.MessageId)
		})
	}
}

func channelWithoutMessage(ops ...operationSpec) *asyncapi3.Channel {
	cfg := asyncapi3test.NewConfig(asyncapi3test.WithChannel("sensors"))
	ch := cfg.Channels["sensors"].Value
	for i, spec := range ops {
		op := &asyncapi3.Operation{
			Action:   spec.action,
			Channel:  &asyncapi3.ChannelRef{Value: ch},
			Bindings: &asyncapi3.OperationBindings{Mqtt: asyncapi3.MqttOperationBindings{Qos: spec.qos, Retain: spec.retain}},
		}
		if cfg.Operations == nil {
			cfg.Operations = map[string]*asyncapi3.OperationRef{}
		}
		cfg.Operations[spec.action+string(rune('A'+i))] = &asyncapi3.OperationRef{Value: op}
	}
	return ch
}

func TestOperationName(t *testing.T) {
	op := &asyncapi3.Operation{}

	testcases := []struct {
		name     string
		channel  *asyncapi3.Channel
		expected string
	}{
		{
			name: "key of the operation in the document",
			channel: &asyncapi3.Channel{Name: "sensors", Config: &asyncapi3.Config{
				Operations: map[string]*asyncapi3.OperationRef{"sendReading": {Value: op}},
			}},
			expected: "sendReading",
		},
		{
			name:     "operation without key falls back to the channel name",
			channel:  &asyncapi3.Channel{Name: "sensors"},
			expected: "sensors",
		},
		{
			name:     "operation without key and channel name",
			channel:  &asyncapi3.Channel{},
			expected: "unnamed",
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.expected, operationName(tc.channel, op))
		})
	}
}

func TestSchemaError(t *testing.T) {
	inner := errors.New("invalid type")

	testcases := []struct {
		name     string
		err      error
		expected error
	}{
		{"wrapped error is unwrapped", fmt.Errorf("message validation failed: %w", inner), inner},
		{"plain error is kept", inner, inner},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.expected, schemaError(tc.err))
		})
	}
}
