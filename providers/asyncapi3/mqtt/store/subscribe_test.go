package store_test

import (
	"mokapi/engine/enginetest"
	"mokapi/mqtt"
	"mokapi/mqtt/mqtttest"
	"mokapi/providers/asyncapi3/asyncapi3test"
	"mokapi/providers/asyncapi3/mqtt/store"
	"mokapi/runtime/events/eventstest"
	"mokapi/runtime/monitor"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSubscribe(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T, s *store.Store)
	}{
		{
			name: "subscribe",
			test: func(t *testing.T, s *store.Store) {
				rr := mqtttest.NewRecorder()
				ctx, conn := mqtttest.NewTestClientContext()
				defer conn.Close()
				client := mqtt.ClientFromContext(ctx)
				client.ClientId = "foo"

				s.ServeMessage(rr, &mqtt.Message{
					Payload: &mqtt.ConnectRequest{
						ClientId: client.ClientId,
					},
				})

				s.ServeMessage(rr, &mqtt.Message{
					Payload: &mqtt.SubscribeRequest{
						MessageId: 11,
						Topics: []mqtt.SubscribeTopic{
							{Name: "foo"},
						},
					},
					Context: ctx,
				})
				res := rr.Message.Payload.(*mqtt.SubscribeResponse)
				require.Equal(t, uint16(11), res.MessageId)
				require.Len(t, res.ReasonCodes, 1)
				require.Equal(t, mqtt.GrantedQoS0, res.ReasonCodes[0])
			},
		},
		{
			name: "subscribe but no connect previously",
			test: func(t *testing.T, s *store.Store) {
				rr := mqtttest.NewRecorder()
				ctx, conn := mqtttest.NewTestClientContext()
				defer conn.Close()
				client := mqtt.ClientFromContext(ctx)
				client.ClientId = "foo"

				defer func() {
					r := recover()
					require.NotNil(t, r, "Test passed, panic was caught")
				}()

				s.ServeMessage(rr, &mqtt.Message{
					Payload: &mqtt.SubscribeRequest{
						MessageId: 11,
						Topics: []mqtt.SubscribeTopic{
							{Name: "foo"},
						},
					},
					Context: ctx,
				})
				t.Error("Test failed, panic was expected")
			},
		},
		{
			name: "unsubscribe",
			test: func(t *testing.T, s *store.Store) {
				rr := mqtttest.NewRecorder()
				ctx, conn := mqtttest.NewTestClientContext()
				defer conn.Close()
				client := mqtt.ClientFromContext(ctx)
				client.ClientId = "foo"

				s.ServeMessage(rr, &mqtt.Message{
					Payload: &mqtt.ConnectRequest{
						ClientId: client.ClientId,
					},
				})

				s.ServeMessage(rr, &mqtt.Message{
					Payload: &mqtt.SubscribeRequest{
						MessageId: 11,
						Topics: []mqtt.SubscribeTopic{
							{Name: "foo"},
						},
					},
					Context: ctx,
				})

				s.ServeMessage(rr, &mqtt.Message{
					Payload: &mqtt.UnsubscribeRequest{
						MessageId: 11,
						Topics:    []string{"foo"},
					},
					Context: ctx,
				})
				require.Equal(t, mqtt.UNSUBACK, rr.Message.Header.Type)
				res := rr.Message.Payload.(*mqtt.UnsubscribeResponse)
				require.Equal(t, uint16(11), res.MessageId)
				require.Len(t, res.ReasonCodes, 1)
				require.Equal(t, mqtt.UnsubscribeSuccess, res.ReasonCodes[0])
			},
		},
		{
			name: "unsubscribe but not existing",
			test: func(t *testing.T, s *store.Store) {
				rr := mqtttest.NewRecorder()
				ctx, conn := mqtttest.NewTestClientContext()
				defer conn.Close()
				client := mqtt.ClientFromContext(ctx)
				client.ClientId = "foo"

				s.ServeMessage(rr, &mqtt.Message{
					Payload: &mqtt.ConnectRequest{
						ClientId: client.ClientId,
					},
				})

				s.ServeMessage(rr, &mqtt.Message{
					Payload: &mqtt.UnsubscribeRequest{
						MessageId: 11,
						Topics:    []string{"foo"},
					},
					Context: ctx,
				})
				res := rr.Message.Payload.(*mqtt.UnsubscribeResponse)
				require.Equal(t, uint16(11), res.MessageId)
				require.Len(t, res.ReasonCodes, 1)
				require.Equal(t, mqtt.NoSubscriptionExisted, res.ReasonCodes[0])
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			s := store.New(asyncapi3test.NewConfig(), enginetest.NewEngine(), &eventstest.Handler{}, monitor.NewMqtt())
			defer s.Close()

			tc.test(t, s)
		})
	}
}

// The retained messages of a SUBSCRIBE are sent after its SUBACK, also if the client
// subscribes to several topics at once.
func TestSubscribe_RetainedMessagesFollowSuback(t *testing.T) {
	s := store.New(
		asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo"), asyncapi3test.WithChannel("bar")),
		enginetest.NewEngine(), &eventstest.Handler{}, monitor.NewMqtt())
	defer s.Close()

	publisher := newClient("publisher", s)
	defer publisher.close()
	publisher.connect()
	publishRetained(publisher, "foo", []byte("foo-data"))
	publishRetained(publisher, "bar", []byte("bar-data"))

	consumer := newClient("consumer", s)
	defer consumer.close()
	consumer.connect()

	w := &publishDetectingWriter{conn: consumer.conn, clientCtx: consumer.clientCtx}
	consumer.handler.ServeMessage(w, &mqtt.Message{
		Payload: &mqtt.SubscribeRequest{
			MessageId: 1,
			Topics:    []mqtt.SubscribeTopic{{Name: "foo"}, {Name: "bar"}},
		},
		Context: consumer.ctx,
	})

	require.False(t, w.publishedBeforeSuback, "retained message was sent before the SUBACK")
	data := map[string]bool{}
	for i := 0; i < 2; i++ {
		_ = consumer.conn.SetReadDeadline(time.Now().Add(time.Second))
		msg := &mqtt.Message{}
		require.NoError(t, msg.Read(consumer.conn, consumer.clientCtx))
		require.IsType(t, &mqtt.PublishRequest{}, msg.Payload)
		data[string(msg.Payload.(*mqtt.PublishRequest).Data)] = true
	}
	require.Equal(t, map[string]bool{"foo-data": true, "bar-data": true}, data)
}

// publishDetectingWriter checks, when the SUBACK is written, whether the server has
// already tried to send something else to the client. The connection is a pipe, so a
// send that happened earlier is still waiting for the client to read it.
type publishDetectingWriter struct {
	conn                  net.Conn
	clientCtx             *mqtt.ClientContext
	publishedBeforeSuback bool
}

func (w *publishDetectingWriter) Write(msg *mqtt.Message) error {
	_ = w.conn.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
	early := &mqtt.Message{}
	w.publishedBeforeSuback = early.Read(w.conn, w.clientCtx) == nil
	return nil
}
