package mqtt

import (
	"context"
	"net"
	"time"
)

// disconnectWriteTimeout is how long a DISCONNECT of the server may take. A client that doesn't
// read must not block the goroutine that ends its connection.
const disconnectWriteTimeout = 2 * time.Second

const clientKey = "client"

type ClientContext struct {
	Addr            string
	ClientId        string
	ProtocolVersion byte
	ServerAddress   string
	// MaxPacketSize is the largest packet the server accepts from this client, 0 means unlimited.
	MaxPacketSize int

	conn net.Conn
}

func ClientFromContext(ctx context.Context) *ClientContext {
	if ctx == nil {
		return nil
	}

	return ctx.Value(clientKey).(*ClientContext)
}

func NewClientContext(ctx context.Context, conn net.Conn) context.Context {
	return context.WithValue(ctx, clientKey, &ClientContext{Addr: conn.RemoteAddr().String(), ServerAddress: conn.LocalAddr().String(), conn: conn})
}

func (c *ClientContext) Send(r *Message) error {
	return r.Write(c.conn, c)
}

// Close closes the connection of the client. It does not wait for anything, so a handler can call it
// while it holds locks.
func (c *ClientContext) Close() {
	_ = c.conn.Close()
}

// Disconnect sends a DISCONNECT with the reason to an MQTT 5 client (MQTT 3.1.1 has none) and closes
// the connection. It takes at most disconnectWriteTimeout, so it can be called without holding locks of
// the caller, and from any goroutine: it is safe with concurrent writes and with concurrent calls.
func (c *ClientContext) Disconnect(reason DisconnectReason) {
	_ = c.sendDisconnect(reason)
	c.Close()
}

// sendDisconnect only sends. The write deadline stays, the connection is closed or only drained afterwards.
func (c *ClientContext) sendDisconnect(reason DisconnectReason) error {
	if c.ProtocolVersion != 5 {
		return nil
	}
	_ = c.conn.SetWriteDeadline(time.Now().Add(disconnectWriteTimeout))
	return c.Send(&Message{
		Header:  &Header{Type: DISCONNECT},
		Payload: &DisconnectRequest{Reason: reason},
	})
}
