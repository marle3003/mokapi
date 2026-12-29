package mqtt

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mokapi/buffer"
)

var ErrPacketTooLarge = errors.New("mqtt: packet too large")

// PacketTooLargeError reports a packet that exceeds the limit of ClientContext.MaxPacketSize.
// Size is the whole packet: fixed header and remaining length included.
type PacketTooLargeError struct {
	Size            int
	Limit           int
	RemainingLength int
}

func (e *PacketTooLargeError) Error() string {
	return fmt.Sprintf("%v: packet size %d exceeds limit %d", ErrPacketTooLarge, e.Size, e.Limit)
}

func (e *PacketTooLargeError) Unwrap() error { return ErrPacketTooLarge }

type Message struct {
	Header  *Header
	Payload Payload
	Context context.Context
}

type Payload interface {
	Write(e *Encoder, h *Header)
	Read(d *Decoder, h *Header)
}

type MessageOptions func(*Message)

func (m *Message) WithContext(ctx context.Context) *Message {
	m.Context = ctx
	return m
}

// Write writes the packet with a single Write call. A connection is used by several
// goroutines (the answer to a request and messages published to the client), a packet
// written in pieces could be interleaved with another one.
func (m *Message) Write(w io.Writer, ctx *ClientContext) error {
	b := buffer.NewPageBuffer()
	defer b.Unref()

	e := NewEncoder(b, ctx.ProtocolVersion)
	if m.Payload == nil {
		return fmt.Errorf("mqtt: message has no payload")
	}
	m.Payload.Write(e, m.Header)

	m.Header.Size = b.Size()
	var packet bytes.Buffer
	if err := m.Header.Write(&packet); err != nil {
		return err
	}
	if _, err := b.WriteTo(&packet); err != nil {
		return err
	}

	_, err := w.Write(packet.Bytes())
	return err
}

func (m *Message) Read(reader io.Reader, ctx *ClientContext) error {
	d := NewDecoder(reader, 5, ctx.ProtocolVersion)
	m.Header = readHeader(d)
	if d.err != nil {
		return d.err
	}
	if limit := ctx.MaxPacketSize; limit > 0 {
		// the limit is checked before the body is read so that a client can't make us allocate it
		size := 1 + remainingLengthBytes(m.Header.Size) + m.Header.Size
		if size > limit {
			return &PacketTooLargeError{Size: size, Limit: limit, RemainingLength: m.Header.Size}
		}
	}
	d.leftSize = m.Header.Size

	switch m.Header.Type {
	case CONNECT:
		m.Payload = &ConnectRequest{}
	case CONNACK:
		m.Payload = &ConnectResponse{}
	case PUBLISH:
		m.Payload = &PublishRequest{}
	case PUBACK, PUBREC, PUBREL, PUBCOMP:
		m.Payload = &PublishResponse{}
	case SUBSCRIBE:
		m.Payload = &SubscribeRequest{}
	case SUBACK:
		m.Payload = &SubscribeResponse{}
	case UNSUBSCRIBE:
		m.Payload = &UnsubscribeRequest{}
	case UNSUBACK:
		m.Payload = &UnsubscribeResponse{}
	case PINGREQ:
		m.Payload = &PingRequest{}
	case PINGRESP:
		m.Payload = &PingResponse{}
	case DISCONNECT:
		m.Payload = &DisconnectRequest{}
	default:
		return fmt.Errorf("unknown MQTT protocol type %d", m.Header.Type)
	}

	m.Payload.Read(d, m.Header)

	if d.err != nil {
		return d.err
	}

	if d.leftSize > 0 {
		return fmt.Errorf("mqtt: remaining length %d is not zero", d.leftSize)
	}

	// The version belongs to the connection and other goroutines read it, so a second CONNECT
	// (a protocol violation) doesn't change it.
	if m.Header.Type == CONNECT && ctx.ProtocolVersion == 0 {
		ctx.ProtocolVersion = m.Payload.(*ConnectRequest).Version
	}

	return nil
}
