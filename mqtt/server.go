package mqtt

import (
	"context"
	"io"
	"mokapi/safe"
	"net"
	"os"
	"runtime/debug"
	"sync"
	"syscall"
	"time"

	"github.com/pkg/errors"
	log "github.com/sirupsen/logrus"
)

var (
	ErrServerClosed = errors.New("mqtt: Server closed")
	// ErrServerRemoved is the reason when a server is closed while the service it belongs to goes
	// on, see Server.Remove.
	ErrServerRemoved = errors.New("mqtt: Server removed")
	// ErrKeepAliveTimeout is the reason when a client sent nothing within 1.5 times its keep alive.
	ErrKeepAliveTimeout = errors.New("mqtt: keep alive timeout")
)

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

// ConnectionObserver can be implemented by a Handler to learn that a connection has ended.
type ConnectionObserver interface {
	// ConnectionClosed is called exactly once for every connection, on the goroutine of the
	// connection, after the server released its own lock. The connection is already closed, whatever
	// the cause: also after a DISCONNECT, a packet that is too large or a panic of the handler.
	// reason is nil if the client is gone, otherwise ErrKeepAliveTimeout, ErrServerRemoved or
	// ErrServerClosed. A panic of this method is recovered and logged.
	ConnectionClosed(ctx *ClientContext, reason error)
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
	// closeReason is why the server closed its connections, set before it closes the first one.
	closeReason error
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
	client := ClientFromContext(ctx)
	client.Addr = conn.RemoteAddr().String()
	client.conn = conn
	limiter, _ := s.Handler.(PacketSizeLimiter)
	observer, _ := s.Handler.(ConnectionObserver)

	// reason is why the loop ended, nil if the client is gone
	var reason error

	// outermost, so that it also catches a panic of the hook
	defer func() {
		r := recover()
		if r != nil {
			log.Debugf("mqtt panic: %v", string(debug.Stack()))
			log.Errorf("mqtt panic: %v", r)
		}
	}()
	defer func() {
		cancel()
		s.closeConn(conn)
		if observer != nil {
			observer.ConnectionClosed(client, s.endOfConnection(reason))
		}
	}()

	connected := false
	var keepAlive time.Duration
	for {
		if limiter != nil {
			client.MaxPacketSize = limiter.MaxPacketSize(client)
		}
		// The deadline starts with each read, so the time a handler takes doesn't count.
		_ = conn.SetReadDeadline(deadlineAfter(keepAlive))
		r := &Message{Context: ctx}
		err := r.Read(conn, client)
		if err != nil {
			var tooLarge *PacketTooLargeError
			switch {
			case errors.As(err, &tooLarge):
				rejectTooLargePacket(conn, client, limiter, tooLarge)
				return
			case errors.Is(err, os.ErrDeadlineExceeded):
				// os.IsTimeout is also true for a timeout of the TCP connection
				reason = ErrKeepAliveTimeout
				_ = client.sendDisconnect(DisconnectKeepAliveTimeout)
				return
			case err == io.EOF || errors.Is(err, net.ErrClosed) || errors.Is(err, syscall.ECONNRESET):
				return
			default:
				log.Errorf("mqtt: %v", err)
				return
			}
		}

		if connect, ok := r.Payload.(*ConnectRequest); ok {
			// a second CONNECT is a protocol violation (MQTT 3.1.1 [MQTT-3.1.0-2])
			if connected {
				client.Disconnect(DisconnectProtocolError)
				return
			}
			connected = true
			keepAlive = keepAliveTimeout(connect.KeepAlive)
		}

		res := &messageWriter{
			conn: conn,
			ctx:  client,
		}

		s.Handler.ServeMessage(res, r)

		if r.Header.Type == DISCONNECT {
			return
		}
	}
}

// keepAliveTimeout is the time a client may stay silent: 1.5 times its keep alive (MQTT 3.1.1
// 3.1.2.10). Keep alive 0 turns it off.
func keepAliveTimeout(keepAlive uint16) time.Duration {
	return time.Duration(keepAlive) * time.Second * 3 / 2
}

// deadlineAfter returns the zero time, no deadline, for a timeout of 0.
func deadlineAfter(timeout time.Duration) time.Time {
	if timeout == 0 {
		return time.Time{}
	}
	return time.Now().Add(timeout)
}

// endOfConnection is the reason for the hook. A closed server wins, it closed the connection.
func (s *Server) endOfConnection(reason error) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closeReason != nil {
		return s.closeReason
	}
	return reason
}

// rejectTooLargePacket tells an MQTT 5 client why the connection ends. Before CONNECT, and for
// MQTT 3.1.1, there is nothing to send. The rest of the packet is read and dropped before the
// connection is closed: closing a connection with unread data resets it and the client could lose
// the DISCONNECT.
func rejectTooLargePacket(conn net.Conn, client *ClientContext, limiter PacketSizeLimiter, e *PacketTooLargeError) {
	if limiter != nil {
		limiter.PacketTooLarge(client, e.Size, e.Limit)
	}

	if err := client.sendDisconnect(DisconnectPacketTooLarge); err != nil {
		return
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

// Close stops the server and closes all connections. The hook of ConnectionObserver gets
// ErrServerClosed.
func (s *Server) Close() {
	s.shutdown(ErrServerClosed)
}

// Remove is Close for a server that goes away while the service it belongs to goes on, e.g. after
// a reload. The hook of ConnectionObserver gets ErrServerRemoved.
func (s *Server) Remove() {
	s.shutdown(ErrServerRemoved)
}

func (s *Server) shutdown(reason error) {
	if s.inShutdown.IsSet() {
		return
	}
	s.inShutdown.SetTrue()

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closeReason == nil {
		s.closeReason = reason
	}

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
