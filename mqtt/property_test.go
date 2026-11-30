package mqtt_test

import (
	"bytes"
	"mokapi/mqtt"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestProperties_AssignedClientIdentifier(t *testing.T) {
	ctx := &mqtt.ClientContext{ProtocolVersion: 5}
	msg := &mqtt.Message{
		Header: &mqtt.Header{Type: mqtt.CONNACK},
		Payload: &mqtt.ConnectResponse{
			ReasonCode: mqtt.Success,
			Properties: mqtt.Properties{mqtt.AssignedClientIdentifier: "mokapi-1234"},
		},
	}

	var b bytes.Buffer
	require.NoError(t, msg.Write(&b, ctx))
	require.Equal(t, []byte{
		0x20,       // Packet type
		0x11,       // length
		0x00,       // session present
		0x00,       // reason code
		0x0e,       // properties length
		0x12,       // Assigned Client Identifier
		0x00, 0x0b, // length
		'm', 'o', 'k', 'a', 'p', 'i', '-', '1', '2', '3', '4',
	}, b.Bytes())

	read := &mqtt.Message{}
	require.NoError(t, read.Read(&b, ctx))
	res := read.Payload.(*mqtt.ConnectResponse)
	require.Equal(t, "mokapi-1234", res.Properties[mqtt.AssignedClientIdentifier])
}
