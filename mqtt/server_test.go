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
