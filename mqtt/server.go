package mqtt

import (
	"context"
	"io"
	"mokapi/safe"
	"net"
	"runtime/debug"
	"sync"
	"syscall"
	"time"

	"github.com/pkg/errors"
	log "github.com/sirupsen/logrus"
)

var ErrServerClosed = errors.New("mqtt: Server closed")

type Handler interface {
	ServeMessage(rw MessageWriter, m *Message)
}

// PacketSizeLimiter can be implemented by a Handler to limit the size of packets
// a client may send.
type PacketSizeLimiter interface {
	// MaxPacketSize returns the largest packet in bytes the client may send, 0 means unlimited.
	MaxPacketSize(ctx *ClientContext) int
	// PacketTooLarge is called when a client sent a packet of size bytes above limit.
	// The server ends the connection afterwards.
	PacketTooLarge(ctx *ClientContext, size, limit int)
}

// drainTimeout is how long the server waits for the rest of a rejected packet.
const drainTimeout = 2 * time.Second

type HandlerFunc func(rw MessageWriter, m *Message)

func (f HandlerFunc) ServeMessage(rw MessageWriter, m *Message) {
	f(rw, m)
}

type MessageWriter interface {
	Write(msg *Message) error
}

type Server struct {
	Addr    string
	Handler Handler

	mu         sync.Mutex
	activeConn map[net.Conn]context.Context
	listener   net.Listener
	inShutdown safe.AtomicBool
}

func (s *Server) ListenAndServe() error {
	if s.inShutdown.IsSet() {
		return ErrServerClosed
	}
	l, err := net.Listen("tcp", s.Addr)
	if err != nil {
		return err
	}
	return s.Serve(l)
}

func (s *Server) Serve(l net.Listener) error {
	s.mu.Lock()
	// Close sets inShutdown before taking s.mu, so either we see it here or Close sees our listener.
	if s.inShutdown.IsSet() {
		s.mu.Unlock()
		_ = l.Close()
		return ErrServerClosed
	}
	s.listener = l
	s.mu.Unlock()

	for {
		conn, err := l.Accept()
		if err != nil {
			if s.inShutdown.IsSet() {
				return ErrServerClosed
			}
			log.Errorf("mqtt: accept error: %v", err)
			continue
		}

		ctx := s.trackConn(conn)
		go s.serve(conn, ctx)
	}
}

func (s *Server) serve(conn net.Conn, ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	defer func() {
		r := recover()
		if r != nil {
			log.Debugf("mqtt panic: %v", string(debug.Stack()))
			log.Errorf("mqtt panic: %v", r)
		}
		cancel()
		s.closeConn(conn)
	}()

	client := ClientFromContext(ctx)
	client.Addr = conn.RemoteAddr().String()
	client.conn = conn
	limiter, _ := s.Handler.(PacketSizeLimiter)
	for {
		if limiter != nil {
			client.MaxPacketSize = limiter.MaxPacketSize(client)
		}
		r := &Message{Context: ctx}
		err := r.Read(conn, client)
		if err != nil {
			var tooLarge *PacketTooLargeError
			switch {
			case errors.As(err, &tooLarge):
				rejectTooLargePacket(conn, client, limiter, tooLarge)
				return
			case err == io.EOF || errors.Is(err, net.ErrClosed) || errors.Is(err, syscall.ECONNRESET):
				return
			default:
				log.Errorf("mqtt: %v", err)
				return
			}
		}

		res := &messageWriter{
			conn: conn,
			ctx:  client,
		}

		s.Handler.ServeMessage(res, r)
	}
}

// rejectTooLargePacket tells an MQTT 5 client why the connection ends. Before CONNECT, and for
// MQTT 3.1.1, there is nothing to send. The rest of the packet is read and dropped before the
// connection is closed: closing a connection with unread data resets it and the client could lose
// the DISCONNECT.
func rejectTooLargePacket(conn net.Conn, client *ClientContext, limiter PacketSizeLimiter, e *PacketTooLargeError) {
	if limiter != nil {
		limiter.PacketTooLarge(client, e.Size, e.Limit)
	}

	if client.ProtocolVersion == 5 {
		msg := &Message{
			Header:  &Header{Type: DISCONNECT},
			Payload: &DisconnectRequest{Reason: DisconnectPacketTooLarge},
		}
		if err := msg.Write(conn, client); err != nil {
			return
		}
	}

	_ = conn.SetReadDeadline(time.Now().Add(drainTimeout))
	_, _ = io.CopyN(io.Discard, conn, int64(e.RemainingLength))
}

func (s *Server) closeConn(conn net.Conn) {
	s.mu.Lock()
	defer s.mu.Unlock()

	ctx, ok := s.activeConn[conn]
	if !ok {
		return
	}
	ctx.Done()
	conn.Close()
	delete(s.activeConn, conn)
}

func (s *Server) Close() {
	if s.inShutdown.IsSet() {
		return
	}
	s.inShutdown.SetTrue()

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.listener != nil {
		s.listener.Close()
	}
	for conn, ctx := range s.activeConn {
		ctx.Done()
		conn.Close()
		delete(s.activeConn, conn)
	}
}

func (s *Server) trackConn(conn net.Conn) context.Context {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.activeConn == nil {
		s.activeConn = make(map[net.Conn]context.Context)
	}

	ctx := NewClientContext(context.Background(), conn)

	s.activeConn[conn] = ctx
	return ctx
}

type messageWriter struct {
	conn net.Conn
	ctx  *ClientContext
}

func (mw messageWriter) Write(msg *Message) error {
	return msg.Write(mw.conn, mw.ctx)
}
