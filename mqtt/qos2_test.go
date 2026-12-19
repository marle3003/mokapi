package mqtt_test

import (
	"bytes"
	"mokapi/mqtt"
	"testing"

	"github.com/stretchr/testify/require"
)

// The QoS 2 handshake PUBREC, PUBREL and PUBCOMP (MQTT 3.1.1 3.5 to 3.7, MQTT 5 3.5 to 3.7) must
// be readable, otherwise the server ends the connection of a client that follows the protocol.
func TestMessage_Read_Qos2Handshake(t *testing.T) {
	testcases := []struct {
		name    string
		version byte
		packet  []byte
		typ     mqtt.Type
		id      uint16
	}{
		{name: "PUBREC MQTT 3.1.1", version: 4, packet: []byte{0x50, 0x02, 0x00, 0x0a}, typ: mqtt.PUBREC, id: 10},
		{name: "PUBREL MQTT 3.1.1 has the fixed flags 0x02", version: 4, packet: []byte{0x62, 0x02, 0x00, 0x0a}, typ: mqtt.PUBREL, id: 10},
		{name: "PUBCOMP MQTT 3.1.1", version: 4, packet: []byte{0x70, 0x02, 0x00, 0x0a}, typ: mqtt.PUBCOMP, id: 10},
		{name: "PUBREC MQTT 5", version: 5, packet: []byte{0x50, 0x04, 0x00, 0x0a, 0x00, 0x00}, typ: mqtt.PUBREC, id: 10},
		{name: "PUBREL MQTT 5", version: 5, packet: []byte{0x62, 0x04, 0x00, 0x0a, 0x00, 0x00}, typ: mqtt.PUBREL, id: 10},
		{name: "PUBCOMP MQTT 5", version: 5, packet: []byte{0x70, 0x04, 0x00, 0x0a, 0x00, 0x00}, typ: mqtt.PUBCOMP, id: 10},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			m := &mqtt.Message{}
			err := m.Read(bytes.NewReader(tc.packet), &mqtt.ClientContext{ProtocolVersion: tc.version})
			require.NoError(t, err)
			require.Equal(t, tc.typ, m.Header.Type)
		})
	}
}

// MQTT 5 3.5.2.1: the reason code and the properties of a PUBREL can be left out if the reason
// code is 0x00 and there are no properties, the remaining length is then 2.
func TestMessage_Read_Qos2HandshakeV5WithoutReasonCode(t *testing.T) {
	m := &mqtt.Message{}
	err := m.Read(bytes.NewReader([]byte{0x62, 0x02, 0x00, 0x0a}), &mqtt.ClientContext{ProtocolVersion: 5})
	require.NoError(t, err)
	require.Equal(t, mqtt.PUBREL, m.Header.Type)
}

// The same short form is valid for a PUBACK (MQTT 5 3.4.2.1). A subscriber that acknowledges a QoS 1
// message this way must not end its connection.
func TestMessage_Read_PubackV5WithoutReasonCode(t *testing.T) {
	m := &mqtt.Message{}
	err := m.Read(bytes.NewReader([]byte{0x40, 0x02, 0x00, 0x0a}), &mqtt.ClientContext{ProtocolVersion: 5})
	require.NoError(t, err)
	require.Equal(t, uint16(10), m.Payload.(*mqtt.PublishResponse).MessageId)
}

func TestMessage_Write_Pubrel(t *testing.T) {
	testcases := []struct {
		name     string
		version  byte
		expected []byte
	}{
		{name: "MQTT 3.1.1", version: 4, expected: []byte{0x62, 0x02, 0x00, 0x0a}},
		{name: "MQTT 5", version: 5, expected: []byte{0x62, 0x04, 0x00, 0x0a, 0x00, 0x00}},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			m := &mqtt.Message{
				Header:  &mqtt.Header{Type: mqtt.PUBREL, QoS: 1},
				Payload: &mqtt.PublishResponse{MessageId: 10},
			}
			var b bytes.Buffer
			require.NoError(t, m.Write(&b, &mqtt.ClientContext{ProtocolVersion: tc.version}))
			require.Equal(t, tc.expected, b.Bytes())
		})
	}
}

// MQTT 5 3.4.2.1: the properties can be left out if the packet ends after the reason code.
func TestMessage_Read_AcknowledgementV5WithReasonCodeOnly(t *testing.T) {
	m := &mqtt.Message{}
	err := m.Read(bytes.NewReader([]byte{0x50, 0x03, 0x00, 0x0a, 0x83}), &mqtt.ClientContext{ProtocolVersion: 5})
	require.NoError(t, err)

	r := m.Payload.(*mqtt.PublishResponse)
	require.Equal(t, uint16(10), r.MessageId)
	require.Equal(t, mqtt.ImplementationSpecificError, r.ReasonCode)
	require.Empty(t, r.Properties)
}

func TestMessage_Read_AcknowledgementV5WithProperties(t *testing.T) {
	// reason code 0x92, properties: reason string "no"
	packet := []byte{0x70, 0x09, 0x00, 0x0a, 0x92, 0x05, 0x1f, 0x00, 0x02, 'n', 'o'}
	m := &mqtt.Message{}
	err := m.Read(bytes.NewReader(packet), &mqtt.ClientContext{ProtocolVersion: 5})
	require.NoError(t, err)

	r := m.Payload.(*mqtt.PublishResponse)
	require.Equal(t, mqtt.PacketIdentifierNotFound, r.ReasonCode)
	require.Equal(t, "no", r.Properties.ReasonString())
}

// MQTT 3.1.1 acknowledgements have no reason code: more bytes than the packet identifier are an error.
func TestMessage_Read_AcknowledgementV4WithExtraBytes(t *testing.T) {
	m := &mqtt.Message{}
	err := m.Read(bytes.NewReader([]byte{0x40, 0x03, 0x00, 0x0a, 0x00}), &mqtt.ClientContext{ProtocolVersion: 4})
	require.Error(t, err)
}
