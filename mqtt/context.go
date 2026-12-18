package mqtt

import (
	"context"
	"net"
)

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
