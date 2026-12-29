package mqtt_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mokapi/mqtt"
	"mokapi/mqtt/mqtttest"
	"mokapi/try"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestServer(t *testing.T) {
	testcases := []struct {
		name    string
		handler func(t *testing.T) mqtt.HandlerFunc
		test    func(t *testing.T, c *mqtttest.Client)
	}{
		{
			name: "Ping",
			handler: func(t *testing.T) mqtt.HandlerFunc {
				return func(rw mqtt.MessageWriter, m *mqtt.Message) {
					err := rw.Write(&mqtt.Message{
						Header: &mqtt.Header{
							Type: mqtt.PINGRESP,
						},
						Payload: &mqtt.PingResponse{},
					})
					require.NoError(t, err)
				}
			},
			test: func(t *testing.T, c *mqtttest.Client) {
				res, err := c.Send(&mqtt.Message{
					Header: &mqtt.Header{
						Type: mqtt.PINGREQ,
					},
					Payload: &mqtt.PingRequest{},
				})
				require.NoError(t, err)
				require.NotNil(t, res)
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			addr := fmt.Sprintf(":%d", try.GetFreePort())
			s := &mqtt.Server{
				Addr:    addr,
				Handler: tc.handler(t),
			}
			go func() {
				err := s.ListenAndServe()
				if err != nil && !errors.Is(err, mqtt.ErrServerClosed) {
					panic(err)
				}
			}()
			defer s.Close()

			c := mqtttest.NewClient(addr)
			tc.test(t, c)
		})
	}
}

func TestServer_Close(t *testing.T) {
	t.Run("close while serve starts is race-free", func(t *testing.T) {
		for i := 0; i < 20; i++ {
			s := &mqtt.Server{Addr: "127.0.0.1:0"}

			done := make(chan error, 1)
			go func() { done <- s.ListenAndServe() }()
			go s.Close()

			select {
			case err := <-done:
				require.ErrorIs(t, err, mqtt.ErrServerClosed)
			case <-time.After(2 * time.Second):
				t.Fatal("ListenAndServe did not return after Close")
			}
		}
	})

	t.Run("close before listen", func(t *testing.T) {
		s := &mqtt.Server{Addr: "127.0.0.1:0"}
		s.Close()

		done := make(chan error, 1)
		go func() { done <- s.ListenAndServe() }()

		select {
		case err := <-done:
			require.ErrorIs(t, err, mqtt.ErrServerClosed)
		case <-time.After(2 * time.Second):
			t.Fatal("ListenAndServe did not return after Close")
		}
	})
}

func TestServer_Serve_ClosedServerClosesListener(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := l.Addr().String()

	s := &mqtt.Server{}
	s.Close()

	require.ErrorIs(t, s.Serve(l), mqtt.ErrServerClosed)

	l2, err := net.Listen("tcp", addr)
	require.NoError(t, err, "listener passed to Serve is still open")
	_ = l2.Close()
}

func TestServer_Close_ClosesListenerPassedToServe(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := l.Addr().String()

	s := &mqtt.Server{}
	done := make(chan error, 1)
	go func() { done <- s.Serve(l) }()

	// Serve registers the listener asynchronously, a successful dial shows it accepts
	conn, err := net.Dial("tcp", addr)
	require.NoError(t, err)
	_ = conn.Close()

	s.Close()
	select {
	case err = <-done:
		require.ErrorIs(t, err, mqtt.ErrServerClosed)
	case <-time.After(5 * time.Second):
		t.Fatal("Serve did not return after Close")
	}

	l2, err := net.Listen("tcp", addr)
	require.NoError(t, err, "Close did not close the listener passed to Serve")
	_ = l2.Close()
}

func TestServer_ListenAndServe_PortInUse(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer l.Close()

	s := &mqtt.Server{Addr: l.Addr().String()}
	err = s.ListenAndServe()
	require.Error(t, err)
	require.NotErrorIs(t, err, mqtt.ErrServerClosed)
}

func TestServer_ListenAndServe_ClosedServerDoesNotBind(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer l.Close()

	s := &mqtt.Server{Addr: l.Addr().String()}
	s.Close()
	require.ErrorIs(t, s.ListenAndServe(), mqtt.ErrServerClosed)
}

// sizeLimitHandler limits packets and records what the server reports.
type sizeLimitHandler struct {
	limit    int
	served   chan *mqtt.Message
	tooLarge chan [2]int
}

func newSizeLimitHandler(limit int) *sizeLimitHandler {
	return &sizeLimitHandler{limit: limit, served: make(chan *mqtt.Message, 10), tooLarge: make(chan [2]int, 10)}
}

func (h *sizeLimitHandler) ServeMessage(_ mqtt.MessageWriter, m *mqtt.Message) { h.served <- m }

func (h *sizeLimitHandler) MaxPacketSize(_ *mqtt.ClientContext) int { return h.limit }

func (h *sizeLimitHandler) PacketTooLarge(_ *mqtt.ClientContext, size, limit int) {
	h.tooLarge <- [2]int{size, limit}
}

func startServer(t *testing.T, h mqtt.Handler) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	s := &mqtt.Server{Handler: h}
	go func() { _ = s.Serve(l) }()
	t.Cleanup(s.Close)
	return l.Addr().String()
}

func dial(t *testing.T, addr string) net.Conn {
	t.Helper()
	conn, err := net.Dial("tcp", addr)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func connectPacket(version byte) []byte {
	return []byte{
		0x10, 0x10,
		0x00, 0x04, 'M', 'Q', 'T', 'T', version, 0x02, 0x00, 0x3c,
		0x00, 0x04, 'm', 'q', 't', 't',
	}
}

func v5ConnectPacket() []byte {
	return []byte{
		0x10, 0x11,
		0x00, 0x04, 'M', 'Q', 'T', 'T', 0x05, 0x02, 0x00, 0x3c,
		0x00, // properties
		0x00, 0x04, 'm', 'q', 't', 't',
	}
}

// oversizedPublish is a PUBLISH whose remaining length is size, followed by the whole body.
func oversizedPublish(size int) []byte {
	b := []byte{0x30}
	n := size
	for {
		d := byte(n % 128)
		n /= 128
		if n > 0 {
			d |= 0x80
		}
		b = append(b, d)
		if n == 0 {
			break
		}
	}
	body := make([]byte, size)
	copy(body, []byte{0x00, 0x03, 'f', 'o', 'o'})
	return append(b, body...)
}

func requireMessage(t *testing.T, c chan *mqtt.Message) *mqtt.Message {
	t.Helper()
	select {
	case m := <-c:
		return m
	case <-time.After(2 * time.Second):
		t.Fatal("handler was not called")
		return nil
	}
}

func readAll(t *testing.T, conn net.Conn) []byte {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	b, err := io.ReadAll(conn)
	require.NoError(t, err, "connection was reset or not closed by the server")
	return b
}

func TestServer_PacketSizeLimit(t *testing.T) {
	t.Run("MQTT 5 client gets DISCONNECT packet too large and the connection is closed", func(t *testing.T) {
		h := newSizeLimitHandler(100)
		conn := dial(t, startServer(t, h))

		_, err := conn.Write(v5ConnectPacket())
		require.NoError(t, err)
		requireMessage(t, h.served)

		_, err = conn.Write(oversizedPublish(2000))
		require.NoError(t, err)

		require.Equal(t, []byte{0xE0, 0x01, 0x95}, readAll(t, conn))
		select {
		case hook := <-h.tooLarge:
			require.Equal(t, [2]int{1 + 2 + 2000, 100}, hook)
		case <-time.After(2 * time.Second):
			t.Fatal("PacketTooLarge was not called")
		}
		require.Empty(t, h.served, "oversized packet must not reach the handler")
	})

	t.Run("DISCONNECT is delivered although the server did not read the body from the client", func(t *testing.T) {
		// A server that closes with unread data in its receive buffer resets the connection
		// and the client loses the DISCONNECT.
		h := newSizeLimitHandler(100)
		conn := dial(t, startServer(t, h))

		_, err := conn.Write(v5ConnectPacket())
		require.NoError(t, err)
		requireMessage(t, h.served)

		_, err = conn.Write(oversizedPublish(300_000))
		require.NoError(t, err)

		require.Equal(t, []byte{0xE0, 0x01, 0x95}, readAll(t, conn))
	})

	t.Run("MQTT 3.1.1 client connection is closed without a packet", func(t *testing.T) {
		h := newSizeLimitHandler(100)
		conn := dial(t, startServer(t, h))

		_, err := conn.Write(connectPacket(4))
		require.NoError(t, err)
		requireMessage(t, h.served)

		_, err = conn.Write(oversizedPublish(2000))
		require.NoError(t, err)

		require.Empty(t, readAll(t, conn))
		require.Len(t, h.tooLarge, 1)
	})

	t.Run("before CONNECT the connection is closed silently", func(t *testing.T) {
		h := newSizeLimitHandler(100)
		conn := dial(t, startServer(t, h))

		_, err := conn.Write(oversizedPublish(2000))
		require.NoError(t, err)

		require.Empty(t, readAll(t, conn))
		require.Len(t, h.tooLarge, 1)
	})

	t.Run("packet at the limit is served", func(t *testing.T) {
		h := newSizeLimitHandler(1 + 1 + 20)
		conn := dial(t, startServer(t, h))

		_, err := conn.Write(oversizedPublish(20))
		require.NoError(t, err)

		m := requireMessage(t, h.served)
		require.Equal(t, mqtt.PUBLISH, m.Header.Type)
		require.Empty(t, h.tooLarge)
	})

	t.Run("handler without limit interface is unlimited", func(t *testing.T) {
		served := make(chan *mqtt.Message, 1)
		conn := dial(t, startServer(t, mqtt.HandlerFunc(func(_ mqtt.MessageWriter, m *mqtt.Message) { served <- m })))

		_, err := conn.Write(oversizedPublish(5000))
		require.NoError(t, err)
		requireMessage(t, served)
	})
}

func TestClientContext_Close(t *testing.T) {
	client, server := net.Pipe()
	ctx := mqtt.ClientFromContext(mqtt.NewClientContext(context.Background(), server))

	done := make(chan struct{})
	go func() {
		ctx.Close()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Close blocks")
	}

	_ = client.SetReadDeadline(time.Now().Add(time.Second))
	_, err := client.Read(make([]byte, 1))
	require.ErrorIs(t, err, io.EOF)
}

// observingHandler records what the server reports about the end of a connection.
type observingHandler struct {
	serve  func(rw mqtt.MessageWriter, m *mqtt.Message)
	served chan *mqtt.Message
	closed chan error
	onEnd  func()
}

func newObservingHandler() *observingHandler {
	return &observingHandler{served: make(chan *mqtt.Message, 10), closed: make(chan error, 10)}
}

func (h *observingHandler) ServeMessage(rw mqtt.MessageWriter, m *mqtt.Message) {
	h.served <- m
	if h.serve != nil {
		h.serve(rw, m)
	}
}

func (h *observingHandler) ConnectionClosed(_ *mqtt.ClientContext, reason error) {
	h.closed <- reason
	if h.onEnd != nil {
		h.onEnd()
	}
}

// requireClosedOnce waits for the hook and checks that it is not called a second time.
func requireClosedOnce(t *testing.T, h *observingHandler) error {
	t.Helper()
	var reason error
	select {
	case reason = <-h.closed:
	case <-time.After(3 * time.Second):
		t.Fatal("ConnectionClosed was not called")
	}
	time.Sleep(50 * time.Millisecond)
	require.Empty(t, h.closed, "ConnectionClosed must be called once")
	return reason
}

func startServerOf(t *testing.T, h mqtt.Handler) (*mqtt.Server, string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	s := &mqtt.Server{Handler: h}
	go func() { _ = s.Serve(l) }()
	t.Cleanup(s.Close)
	return s, l.Addr().String()
}

func connectPacketWithKeepAlive(version byte, keepAlive uint16) []byte {
	p := []byte{
		0x10, 0x10,
		0x00, 0x04, 'M', 'Q', 'T', 'T', version, 0x02, byte(keepAlive >> 8), byte(keepAlive),
		0x00, 0x04, 'm', 'q', 't', 't',
	}
	if version == 5 {
		p[1] = 0x11
		p = append(p[:12], append([]byte{0x00}, p[12:]...)...)
	}
	return p
}

var (
	pingReq    = []byte{0xC0, 0x00}
	disconnect = []byte{0xE0, 0x00}
)

func TestServer_ConnectionClosed(t *testing.T) {
	t.Run("client closes the connection", func(t *testing.T) {
		h := newObservingHandler()
		conn := dial(t, startServer(t, h))
		_, err := conn.Write(connectPacket(4))
		require.NoError(t, err)
		requireMessage(t, h.served)

		_ = conn.Close()

		require.NoError(t, requireClosedOnce(t, h))
	})

	t.Run("DISCONNECT ends the connection from the server side", func(t *testing.T) {
		h := newObservingHandler()
		conn := dial(t, startServer(t, h))
		_, err := conn.Write(connectPacket(4))
		require.NoError(t, err)
		requireMessage(t, h.served)

		_, err = conn.Write(disconnect)
		require.NoError(t, err)

		require.Equal(t, mqtt.DISCONNECT, requireMessage(t, h.served).Header.Type)
		require.Empty(t, readAll(t, conn), "the server closes the connection")
		require.NoError(t, requireClosedOnce(t, h))
	})

	t.Run("panic of the handler", func(t *testing.T) {
		h := newObservingHandler()
		h.serve = func(mqtt.MessageWriter, *mqtt.Message) { panic("boom") }
		conn := dial(t, startServer(t, h))

		_, err := conn.Write(connectPacket(4))
		require.NoError(t, err)

		require.Empty(t, readAll(t, conn))
		require.NoError(t, requireClosedOnce(t, h))
	})

	t.Run("packet too large", func(t *testing.T) {
		h := &observingLimiter{observingHandler: newObservingHandler(), limit: 100}
		conn := dial(t, startServer(t, h))
		_, err := conn.Write(connectPacket(4))
		require.NoError(t, err)
		requireMessage(t, h.served)

		_, err = conn.Write(oversizedPublish(2000))
		require.NoError(t, err)

		require.Empty(t, readAll(t, conn))
		require.NoError(t, requireClosedOnce(t, h.observingHandler))
	})

	t.Run("server closed", func(t *testing.T) {
		h := newObservingHandler()
		s, addr := startServerOf(t, h)
		conn := dial(t, addr)
		_, err := conn.Write(connectPacket(4))
		require.NoError(t, err)
		requireMessage(t, h.served)

		s.Close()

		require.ErrorIs(t, requireClosedOnce(t, h), mqtt.ErrServerClosed)
	})

	t.Run("server removed", func(t *testing.T) {
		h := newObservingHandler()
		s, addr := startServerOf(t, h)
		conn := dial(t, addr)
		_, err := conn.Write(connectPacket(4))
		require.NoError(t, err)
		requireMessage(t, h.served)

		s.Remove()

		require.ErrorIs(t, requireClosedOnce(t, h), mqtt.ErrServerRemoved)
	})

	t.Run("hook is called after the server released its lock", func(t *testing.T) {
		h := newObservingHandler()
		s, addr := startServerOf(t, h)
		done := make(chan struct{})
		h.onEnd = func() {
			// Close takes the lock of the server, it would block if the hook ran under it
			go func() { s.Close(); close(done) }()
		}
		conn := dial(t, addr)
		_, err := conn.Write(connectPacket(4))
		require.NoError(t, err)
		requireMessage(t, h.served)

		_ = conn.Close()
		requireClosedOnce(t, h)

		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("server lock is held while the hook runs")
		}
	})

	t.Run("panic in the hook does not end the process", func(t *testing.T) {
		h := newObservingHandler()
		h.onEnd = func() { panic("boom in hook") }
		_, addr := startServerOf(t, h)

		conn := dial(t, addr)
		_, err := conn.Write(connectPacket(4))
		require.NoError(t, err)
		requireMessage(t, h.served)
		_ = conn.Close()
		requireClosedOnce(t, h)

		// the server still serves
		conn2 := dial(t, addr)
		_, err = conn2.Write(connectPacket(4))
		require.NoError(t, err)
		requireMessage(t, h.served)
	})

	t.Run("handler without the interface works", func(t *testing.T) {
		served := make(chan *mqtt.Message, 1)
		s, addr := startServerOf(t, mqtt.HandlerFunc(func(_ mqtt.MessageWriter, m *mqtt.Message) { served <- m }))
		conn := dial(t, addr)
		_, err := conn.Write(connectPacket(4))
		require.NoError(t, err)
		requireMessage(t, served)

		_ = conn.Close()
		s.Close()
	})
}

// observingLimiter limits packets and observes the end of the connection.
type observingLimiter struct {
	*observingHandler
	limit int
}

func (h *observingLimiter) MaxPacketSize(*mqtt.ClientContext) int { return h.limit }

func (h *observingLimiter) PacketTooLarge(*mqtt.ClientContext, int, int) {}

func TestServer_KeepAlive(t *testing.T) {
	t.Parallel()

	t.Run("silent MQTT 5 client gets DISCONNECT keep alive timeout", func(t *testing.T) {
		t.Parallel()
		h := newObservingHandler()
		conn := dial(t, startServer(t, h))
		start := time.Now()
		_, err := conn.Write(connectPacketWithKeepAlive(5, 1))
		require.NoError(t, err)
		requireMessage(t, h.served)

		_ = conn.SetReadDeadline(time.Now().Add(4 * time.Second))
		b, err := io.ReadAll(conn)
		require.NoError(t, err)

		require.Equal(t, []byte{0xE0, 0x01, 0x8D}, b)
		require.GreaterOrEqual(t, time.Since(start), 1400*time.Millisecond, "the timeout is 1.5 times the keep alive")
		require.ErrorIs(t, requireClosedOnce(t, h), mqtt.ErrKeepAliveTimeout)
	})

	t.Run("silent MQTT 3.1.1 client is closed without a packet", func(t *testing.T) {
		t.Parallel()
		h := newObservingHandler()
		conn := dial(t, startServer(t, h))
		_, err := conn.Write(connectPacketWithKeepAlive(4, 1))
		require.NoError(t, err)
		requireMessage(t, h.served)

		_ = conn.SetReadDeadline(time.Now().Add(4 * time.Second))
		b, err := io.ReadAll(conn)
		require.NoError(t, err)

		require.Empty(t, b)
		require.ErrorIs(t, requireClosedOnce(t, h), mqtt.ErrKeepAliveTimeout)
	})

	t.Run("PINGREQ in time keeps the connection", func(t *testing.T) {
		t.Parallel()
		h := newObservingHandler()
		conn := dial(t, startServer(t, h))
		_, err := conn.Write(connectPacketWithKeepAlive(4, 1))
		require.NoError(t, err)
		requireMessage(t, h.served)

		// 3 x 0.8 s is longer than the 1.5 s timeout
		for i := 0; i < 3; i++ {
			time.Sleep(800 * time.Millisecond)
			_, err = conn.Write(pingReq)
			require.NoError(t, err)
			require.Equal(t, mqtt.PINGREQ, requireMessage(t, h.served).Header.Type)
		}
		require.Empty(t, h.closed)
	})

	t.Run("time of the handler does not count", func(t *testing.T) {
		t.Parallel()
		h := newObservingHandler()
		h.serve = func(_ mqtt.MessageWriter, m *mqtt.Message) {
			if m.Header.Type == mqtt.PINGREQ {
				time.Sleep(1200 * time.Millisecond)
			}
		}
		conn := dial(t, startServer(t, h))
		_, err := conn.Write(connectPacketWithKeepAlive(4, 1))
		require.NoError(t, err)
		requireMessage(t, h.served)

		_, err = conn.Write(pingReq)
		require.NoError(t, err)
		requireMessage(t, h.served)
		time.Sleep(1300 * time.Millisecond) // handler 1.2 s plus 1.3 s is more than 1.5 s
		_, err = conn.Write(pingReq)
		require.NoError(t, err)

		require.Equal(t, mqtt.PINGREQ, requireMessage(t, h.served).Header.Type)
		require.Empty(t, h.closed)
	})

	t.Run("keep alive 0 means no timeout", func(t *testing.T) {
		t.Parallel()
		h := newObservingHandler()
		conn := dial(t, startServer(t, h))
		_, err := conn.Write(connectPacketWithKeepAlive(4, 0))
		require.NoError(t, err)
		requireMessage(t, h.served)

		time.Sleep(1700 * time.Millisecond)
		_, err = conn.Write(pingReq)
		require.NoError(t, err)

		require.Equal(t, mqtt.PINGREQ, requireMessage(t, h.served).Header.Type)
		require.Empty(t, h.closed)
	})

	t.Run("keep alive above 32767 is not negative", func(t *testing.T) {
		t.Parallel()
		h := newObservingHandler()
		conn := dial(t, startServer(t, h))
		_, err := conn.Write(connectPacketWithKeepAlive(4, 65535))
		require.NoError(t, err)
		requireMessage(t, h.served)

		time.Sleep(200 * time.Millisecond)
		require.Empty(t, h.closed, "a negative keep alive would end the connection at once")
	})

	t.Run("rejected CONNECT: the handler closes, the connection ends once", func(t *testing.T) {
		t.Parallel()
		h := newObservingHandler()
		h.serve = func(_ mqtt.MessageWriter, m *mqtt.Message) {
			mqtt.ClientFromContext(m.Context).Close()
		}
		conn := dial(t, startServer(t, h))
		_, err := conn.Write(connectPacketWithKeepAlive(4, 1))
		require.NoError(t, err)

		require.Empty(t, readAll(t, conn))
		require.NoError(t, requireClosedOnce(t, h), "no keep alive timeout for a connection the handler closed")
	})
}

func TestServer_SecondConnect(t *testing.T) {
	t.Run("MQTT 5 client gets DISCONNECT protocol error", func(t *testing.T) {
		h := newObservingHandler()
		conn := dial(t, startServer(t, h))
		_, err := conn.Write(v5ConnectPacket())
		require.NoError(t, err)
		requireMessage(t, h.served)

		_, err = conn.Write(v5ConnectPacket())
		require.NoError(t, err)

		require.Equal(t, []byte{0xE0, 0x01, 0x82}, readAll(t, conn))
		require.Empty(t, h.served, "the second CONNECT must not reach the handler")
		require.NoError(t, requireClosedOnce(t, h))
	})

	t.Run("the version stays the one of the first CONNECT", func(t *testing.T) {
		h := newObservingHandler()
		var ctx *mqtt.ClientContext
		h.serve = func(_ mqtt.MessageWriter, m *mqtt.Message) { ctx = mqtt.ClientFromContext(m.Context) }
		conn := dial(t, startServer(t, h))
		_, err := conn.Write(v5ConnectPacket())
		require.NoError(t, err)
		requireMessage(t, h.served)

		_, err = conn.Write(connectPacket(4))
		require.NoError(t, err)

		// a DISCONNECT in the format of MQTT 3.1.1 would be empty
		require.Equal(t, []byte{0xE0, 0x01, 0x82}, readAll(t, conn))
		require.NoError(t, requireClosedOnce(t, h))
		require.Equal(t, byte(5), ctx.ProtocolVersion)
	})

	t.Run("MQTT 3.1.1 connection is closed without a packet", func(t *testing.T) {
		h := newObservingHandler()
		conn := dial(t, startServer(t, h))
		_, err := conn.Write(connectPacket(4))
		require.NoError(t, err)
		requireMessage(t, h.served)

		_, err = conn.Write(connectPacket(4))
		require.NoError(t, err)

		require.Empty(t, readAll(t, conn))
		require.Empty(t, h.served)
		require.NoError(t, requireClosedOnce(t, h))
	})
}

func TestClientContext_Disconnect(t *testing.T) {
	newContext := func(version byte) (*mqtt.ClientContext, net.Conn) {
		client, server := net.Pipe()
		t.Cleanup(func() { _ = client.Close(); _ = server.Close() })
		ctx := mqtt.ClientFromContext(mqtt.NewClientContext(context.Background(), server))
		ctx.ProtocolVersion = version
		return ctx, client
	}

	t.Run("MQTT 5 sends the DISCONNECT, then closes", func(t *testing.T) {
		ctx, client := newContext(5)

		go ctx.Disconnect(mqtt.DisconnectSessionTakenOver)

		_ = client.SetReadDeadline(time.Now().Add(time.Second))
		b, err := io.ReadAll(client)
		require.NoError(t, err)
		require.Equal(t, []byte{0xE0, 0x01, 0x8E}, b)
	})

	t.Run("MQTT 3.1.1 only closes", func(t *testing.T) {
		ctx, client := newContext(4)

		go ctx.Disconnect(mqtt.DisconnectSessionTakenOver)

		_ = client.SetReadDeadline(time.Now().Add(time.Second))
		b, err := io.ReadAll(client)
		require.NoError(t, err)
		require.Empty(t, b)
	})

	t.Run("a client that does not read can't block it", func(t *testing.T) {
		ctx, client := newContext(5)

		done := make(chan struct{})
		go func() { ctx.Disconnect(mqtt.DisconnectSessionTakenOver); close(done) }()

		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("Disconnect blocks on a client that does not read")
		}
		_ = client.SetReadDeadline(time.Now().Add(time.Second))
		_, err := client.Read(make([]byte, 1))
		require.Error(t, err, "the connection is closed")
	})

	t.Run("safe with concurrent writes and concurrent calls", func(t *testing.T) {
		ctx, client := newContext(5)
		go func() { _, _ = io.Copy(io.Discard, client) }()

		var wg sync.WaitGroup
		for i := 0; i < 4; i++ {
			wg.Add(2)
			go func() {
				defer wg.Done()
				_ = ctx.Send(&mqtt.Message{Header: &mqtt.Header{Type: mqtt.PINGRESP}, Payload: &mqtt.PingResponse{}})
			}()
			go func() {
				defer wg.Done()
				ctx.Disconnect(mqtt.DisconnectSessionTakenOver)
			}()
		}
		wg.Wait()
	})
}
