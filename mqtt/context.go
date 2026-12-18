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
