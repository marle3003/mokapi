package mqtt_test

import (
	"bytes"
	"mokapi/mqtt"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDisconnect_ReadRequest(t *testing.T) {
	testcases := []struct {
		name string
		in   []byte
		ctx  *mqtt.ClientContext
		test func(t *testing.T, r *mqtt.Message, err error)
	}{
		{
			name: "disconnect no reason",
			in: []byte{
				0xE0, // Protocol Type
				0x0,  // length
			},
			ctx: &mqtt.ClientContext{},
			test: func(t *testing.T, r *mqtt.Message, err error) {
				require.NoError(t, err)
				require.IsType(t, &mqtt.DisconnectRequest{}, r.Payload)
				msg := r.Payload.(*mqtt.DisconnectRequest)
				require.Equal(t, mqtt.DisconnectNormal, msg.Reason)
			},
		},
		{
			name: "disconnect no reason",
			in: []byte{
				0xE0,      // Protocol Type
				0x8,       // Remaining Length: 1 (Reason) + 1 (PropLen) + 3 (StrLen) + 3 (Data) = 8
				0x80,      // Reason: Unspecified error
				0x06,      // Property length
				0x1F,      // Property ID: Reason String
				0x0, 0x03, // String length
				'f', 'o', 'o',
			},
			ctx: &mqtt.ClientContext{ProtocolVersion: 5},
			test: func(t *testing.T, r *mqtt.Message, err error) {
				require.NoError(t, err)
				require.IsType(t, &mqtt.DisconnectRequest{}, r.Payload)
				msg := r.Payload.(*mqtt.DisconnectRequest)
				require.Equal(t, mqtt.DisconnectReason(128), msg.Reason)
				require.Equal(t, "foo", msg.Properties.ReasonString())
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			r := &mqtt.Message{}
			err := r.Read(bytes.NewReader(tc.in), tc.ctx)
			tc.test(t, r, err)
		})
	}
}

func TestDisconnect_PacketTooLarge(t *testing.T) {
	t.Run("write", func(t *testing.T) {
		m := &mqtt.Message{
			Header:  &mqtt.Header{Type: mqtt.DISCONNECT},
			Payload: &mqtt.DisconnectRequest{Reason: mqtt.DisconnectPacketTooLarge},
		}
		var b bytes.Buffer
		err := m.Write(&b, &mqtt.ClientContext{ProtocolVersion: 5})
		require.NoError(t, err)
		require.Equal(t, []byte{0xE0, 0x01, 0x95}, b.Bytes())
	})

	t.Run("read MQTT 5 without properties", func(t *testing.T) {
		m := &mqtt.Message{}
		err := m.Read(bytes.NewReader([]byte{0xE0, 0x01, 0x95}), &mqtt.ClientContext{ProtocolVersion: 5})
		require.NoError(t, err)
		require.Equal(t, mqtt.DisconnectPacketTooLarge, m.Payload.(*mqtt.DisconnectRequest).Reason)
	})

	t.Run("read MQTT 5 without reason", func(t *testing.T) {
		m := &mqtt.Message{}
		err := m.Read(bytes.NewReader([]byte{0xE0, 0x00}), &mqtt.ClientContext{ProtocolVersion: 5})
		require.NoError(t, err)
		require.Equal(t, mqtt.DisconnectNormal, m.Payload.(*mqtt.DisconnectRequest).Reason)
	})
}
