package mqtt_test

import (
	"bytes"
	"mokapi/mqtt"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMessage_Read_PacketSizeLimit(t *testing.T) {
	// header of a PUBLISH with the given remaining length, the body is never sent: a check
	// before the body is read ends with ErrPacketTooLarge, otherwise with an unexpected EOF
	publishHeader := func(remaining ...byte) []byte {
		return append([]byte{0x30}, remaining...)
	}
	read := func(in []byte, limit int) (*mqtt.Message, error) {
		m := &mqtt.Message{}
		err := m.Read(bytes.NewReader(in), &mqtt.ClientContext{MaxPacketSize: limit})
		return m, err
	}

	t.Run("above the limit", func(t *testing.T) {
		// 1 (type) + 2 (length) + 200 (remaining length) = 203
		_, err := read(publishHeader(0xC8, 0x01), 202)
		require.ErrorIs(t, err, mqtt.ErrPacketTooLarge)

		var tooLarge *mqtt.PacketTooLargeError
		require.ErrorAs(t, err, &tooLarge)
		require.Equal(t, 203, tooLarge.Size)
		require.Equal(t, 202, tooLarge.Limit)
		require.Equal(t, 200, tooLarge.RemainingLength)
	})

	t.Run("exactly the limit is accepted", func(t *testing.T) {
		body := append([]byte{0x00, 0x03, 'f', 'o', 'o'}, bytes.Repeat([]byte{'x'}, 5)...)
		in := append(publishHeader(byte(len(body))), body...)
		m, err := read(in, len(in))
		require.NoError(t, err)
		require.Equal(t, "foo", m.Payload.(*mqtt.PublishRequest).Topic)
	})

	t.Run("one byte above the limit", func(t *testing.T) {
		body := []byte{0x00, 0x03, 'f', 'o', 'o'}
		in := append(publishHeader(byte(len(body))), body...)
		_, err := read(in, len(in)-1)
		require.ErrorIs(t, err, mqtt.ErrPacketTooLarge)
	})

	t.Run("remaining length of four bytes counts all length bytes", func(t *testing.T) {
		// remaining length 128^3 = 2097152 needs 4 bytes: packet size 1 + 4 + 2097152
		in := publishHeader(0x80, 0x80, 0x80, 0x01)
		size := 1 + 4 + 2097152

		_, err := read(in, size-1)
		var tooLarge *mqtt.PacketTooLargeError
		require.ErrorAs(t, err, &tooLarge)
		require.Equal(t, size, tooLarge.Size)

		_, err = read(in, size)
		require.NotErrorIs(t, err, mqtt.ErrPacketTooLarge)
	})

	t.Run("no limit is unlimited", func(t *testing.T) {
		_, err := read(publishHeader(0xFF, 0xFF, 0xFF, 0x7F), 0)
		require.NotErrorIs(t, err, mqtt.ErrPacketTooLarge)
	})
}

func TestPacketTooLargeError(t *testing.T) {
	err := &mqtt.PacketTooLargeError{Size: 1300, Limit: 1200, RemainingLength: 1297}

	require.Equal(t, "mqtt: packet too large: packet size 1300 exceeds limit 1200", err.Error())
	require.ErrorIs(t, err, mqtt.ErrPacketTooLarge)
}
