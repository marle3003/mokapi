package mqtt_test

import (
	"context"
	"mokapi/mqtt"
	"net"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

// writeCounter is a connection that records every single Write call.
type writeCounter struct {
	net.Conn
	mu     sync.Mutex
	writes [][]byte
}

func (c *writeCounter) Write(b []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.writes = append(c.writes, append([]byte(nil), b...))
	return len(b), nil
}

func newPublishMessage() *mqtt.Message {
	return &mqtt.Message{
		Header:  &mqtt.Header{Type: mqtt.PUBLISH},
		Payload: &mqtt.PublishRequest{Topic: "foo/bar", Data: []byte("hello")},
	}
}

// Two goroutines write to the same connection (e.g. SUBACK and a retained PUBLISH),
// so every packet has to reach the connection with a single Write, otherwise the
// bytes of the packets interleave and the client loses the framing.
func TestMessage_Write_SingleWritePerPacket(t *testing.T) {
	client, server := net.Pipe()
	defer func() { _ = client.Close(); _ = server.Close() }()
	conn := &writeCounter{Conn: server}
	ctx := &mqtt.ClientContext{ProtocolVersion: 5}

	err := newPublishMessage().Write(conn, ctx)

	require.NoError(t, err)
	require.Len(t, conn.writes, 1)
}

func TestClientContext_Send_SingleWritePerPacket(t *testing.T) {
	client, server := net.Pipe()
	defer func() { _ = client.Close(); _ = server.Close() }()
	conn := &writeCounter{Conn: server}
	clientCtx := mqtt.ClientFromContext(mqtt.NewClientContext(context.Background(), conn))

	err := clientCtx.Send(newPublishMessage())

	require.NoError(t, err)
	require.Len(t, conn.writes, 1)
}
