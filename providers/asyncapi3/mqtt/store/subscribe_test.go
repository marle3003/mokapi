package store_test

import (
	"fmt"
	"io"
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
					Context: ctx,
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

				require.NotPanics(t, func() {
					s.ServeMessage(rr, &mqtt.Message{
						Payload: &mqtt.SubscribeRequest{
							MessageId: 11,
							Topics: []mqtt.SubscribeTopic{
								{Name: "foo"},
							},
						},
						Context: ctx,
					})
				})

				require.Nil(t, rr.Message, "no SUBACK for a client that never connected")
				_ = conn.SetReadDeadline(time.Now().Add(time.Second))
				_, err := conn.Read(make([]byte, 1))
				require.ErrorIs(t, err, io.EOF, "the connection is closed")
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
					Context: ctx,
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
					Context: ctx,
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

// MQTT 3.1.1 3.3.1.3: a retained message that is sent because of a new subscription has the
// retain flag, so the client can tell it from a new message.
func TestSubscribe_RetainedMessageHasRetainFlag(t *testing.T) {
	for _, version := range []byte{4, 5} {
		for _, qos := range []byte{0, 1, 2} {
			t.Run(fmt.Sprintf("version %d QoS %d", version, qos), func(t *testing.T) {
				s := newQosStore(t, time.Hour)
				_, err := s.Publish(&mqtt.PublishRequest{Topic: "/foo/bar", Data: []byte("hello")}, store.PublishArgs{QoS: qos, Retain: true})
				require.NoError(t, err)
				consumer := newClient("consumer", s)
				defer consumer.close()
				consumer.clientCtx.ProtocolVersion = version
				consumer.connect()

				consumer.subscribe("/foo/bar", qos)

				msg := consumer.receiveMessage(t)
				require.Equal(t, "hello", string(msg.Payload.(*mqtt.PublishRequest).Data))
				require.Equal(t, qos, msg.Header.QoS)
				require.True(t, msg.Header.Retain)
			})
		}
	}
}

func TestInflight_ResendOfRetainedMessageKeepsRetainFlag(t *testing.T) {
	s := newQosStore(t, 200*time.Millisecond)
	_, err := s.Publish(&mqtt.PublishRequest{Topic: "/foo/bar", Data: []byte("hello")}, store.PublishArgs{QoS: 1, Retain: true})
	require.NoError(t, err)
	consumer := newClient("consumer", s)
	defer consumer.close()
	consumer.connect()

	consumer.subscribe("/foo/bar", 1)

	consumer.receiveMessage(t)
	resent := consumer.receiveMessage(t)
	require.True(t, resent.Header.Dup)
	require.True(t, resent.Header.Retain)
}

// A retained message belongs to the subscription it is sent for, other subscriptions of the client
// that match the topic don't get it again and don't change its QoS.
func TestSubscribe_RetainedMessageIsSentOncePerNewSubscription(t *testing.T) {
	newConsumer := func(t *testing.T) *client {
		s := newQosStore(t, time.Hour)
		_, err := s.Publish(&mqtt.PublishRequest{Topic: "/foo/bar", Data: []byte("hello")}, store.PublishArgs{QoS: 1, Retain: true})
		require.NoError(t, err)
		consumer := newClient("consumer", s)
		t.Cleanup(consumer.close)
		consumer.connect()
		return consumer
	}

	t.Run("client has another matching subscription", func(t *testing.T) {
		consumer := newConsumer(t)
		consumer.subscribe("/foo/bar", 1)
		require.Equal(t, byte(1), consumer.receiveMessage(t).Header.QoS)

		consumer.subscribe("/foo/+", 0)

		require.Equal(t, byte(0), consumer.receiveMessage(t).Header.QoS)
		consumer.requireNothingReceivedFor(t, 300*time.Millisecond)
	})

	t.Run("client subscribes to the same filter again", func(t *testing.T) {
		consumer := newConsumer(t)
		consumer.subscribe("/foo/bar", 1)
		require.Equal(t, byte(1), consumer.receiveMessage(t).Header.QoS)

		consumer.subscribe("/foo/bar", 0)

		msg := consumer.receiveMessage(t)
		require.Equal(t, byte(0), msg.Header.QoS)
		require.True(t, msg.Header.Retain)
		consumer.requireNothingReceivedFor(t, 300*time.Millisecond)
	})

	t.Run("two matching filters in one SUBSCRIBE", func(t *testing.T) {
		consumer := newConsumer(t)

		consumer.send(&mqtt.Message{
			Payload: &mqtt.SubscribeRequest{
				MessageId: 1,
				Topics:    []mqtt.SubscribeTopic{{Name: "/foo/bar", QoS: 1}, {Name: "/foo/+", QoS: 0}},
			},
			Context: consumer.ctx,
		})

		require.Equal(t, byte(1), consumer.receiveMessage(t).Header.QoS)
		require.Equal(t, byte(0), consumer.receiveMessage(t).Header.QoS)
		consumer.requireNothingReceivedFor(t, 300*time.Millisecond)
	})
}

// MQTT 3.1.1 3.10.4: after an UNSUBSCRIBE the server doesn't start to send further messages for the
// filter. The connection is a pipe, so one message may already wait for the client to read it.
func TestUnsubscribe_StopsPendingRetainedMessages(t *testing.T) {
	topics := []string{"foo/1", "foo/2", "foo/3", "foo/4"}
	var opts []asyncapi3test.ConfigOptions
	for _, topic := range topics {
		opts = append(opts, asyncapi3test.WithChannel(topic))
	}
	s := store.New(asyncapi3test.NewConfig(opts...), enginetest.NewEngine(), &eventstest.Handler{}, monitor.NewMqtt())
	defer s.Close()
	for _, topic := range topics {
		_, err := s.Publish(&mqtt.PublishRequest{Topic: topic, Data: []byte("hello")}, store.PublishArgs{Retain: true})
		require.NoError(t, err)
	}
	consumer := newClient("consumer", s)
	defer consumer.close()
	consumer.connect()

	consumer.subscribe("foo/+", 0)
	consumer.receiveMessage(t)
	consumer.send(&mqtt.Message{
		Payload: &mqtt.UnsubscribeRequest{MessageId: 2, Topics: []string{"foo/+"}},
		Context: consumer.ctx,
	})

	received := 1
	for {
		_ = consumer.conn.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
		if err := (&mqtt.Message{}).Read(consumer.conn, consumer.clientCtx); err != nil {
			break
		}
		received++
	}
	require.LessOrEqual(t, received, 2)
}
