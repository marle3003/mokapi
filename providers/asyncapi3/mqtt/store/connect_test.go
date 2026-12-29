package store_test

import (
	"io"
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"mokapi/mqtt"
	"mokapi/mqtt/mqtttest"
	"mokapi/providers/asyncapi3/asyncapi3test"
	"mokapi/providers/asyncapi3/mqtt/store"
	"mokapi/runtime/events"
	"mokapi/runtime/events/eventstest"
	"mokapi/runtime/monitor"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestConnect(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T, s *store.Store)
	}{
		{
			name: "MQTT 3.1.1 empty clientId with clean session is accepted",
			test: func(t *testing.T, s *store.Store) {
				rr := mqtttest.NewRecorder()
				ctx, conn := mqtttest.NewTestClientContext()
				defer conn.Close()

				s.ServeMessage(rr, &mqtt.Message{
					Payload: &mqtt.ConnectRequest{Version: 4, CleanSession: true},
					Context: ctx,
				})

				res := rr.Message.Payload.(*mqtt.ConnectResponse)
				require.Equal(t, mqtt.Success, res.ReasonCode)
				require.True(t, strings.HasPrefix(mqtt.ClientFromContext(ctx).ClientId, "mokapi-"), "assigned id must be used for the session")
			},
		},
		{
			name: "MQTT 3.1.1 empty clientId without clean session is rejected",
			test: func(t *testing.T, s *store.Store) {
				rr := mqtttest.NewRecorder()
				s.ServeMessage(rr, &mqtt.Message{
					Payload: &mqtt.ConnectRequest{Version: 4},
				})
				res := rr.Message.Payload.(*mqtt.ConnectResponse)
				require.Equal(t, mqtt.ErrIdentifierRejected, res.ReasonCode)
			},
		},
		{
			name: "MQTT 3.1.1 rejected clientId closes the connection",
			test: func(t *testing.T, s *store.Store) {
				rr := mqtttest.NewRecorder()
				ctx, conn := mqtttest.NewTestClientContext()
				defer conn.Close()

				s.ServeMessage(rr, &mqtt.Message{
					Payload: &mqtt.ConnectRequest{Version: 4},
					Context: ctx,
				})

				require.Equal(t, mqtt.ErrIdentifierRejected, rr.Message.Payload.(*mqtt.ConnectResponse).ReasonCode)
				// conn is the peer of the client connection: it reads EOF once the store closed it
				// SetReadDeadline fails on a closed pipe, so its error is ignored. Read reports the state.
				_ = conn.SetReadDeadline(time.Now().Add(time.Second))
				_, err := conn.Read(make([]byte, 1))
				require.ErrorIs(t, err, io.EOF, "connection is still open after CONNACK with an error code")
			},
		},
		{
			name: "MQTT 5 empty clientId returns assigned client identifier",
			test: func(t *testing.T, s *store.Store) {
				rr := mqtttest.NewRecorder()
				ctx, conn := mqtttest.NewTestClientContext()
				defer conn.Close()

				s.ServeMessage(rr, &mqtt.Message{
					Payload: &mqtt.ConnectRequest{Version: 5, CleanSession: true},
					Context: ctx,
				})

				res := rr.Message.Payload.(*mqtt.ConnectResponse)
				require.Equal(t, mqtt.Success, res.ReasonCode)
				assigned, ok := res.Properties[mqtt.AssignedClientIdentifier].(string)
				require.True(t, ok, "CONNACK must contain Assigned Client Identifier")
				require.NotEmpty(t, assigned)
				require.Equal(t, assigned, mqtt.ClientFromContext(ctx).ClientId)
			},
		},
		{
			name: "MQTT 5 empty clientId without clean start is accepted",
			test: func(t *testing.T, s *store.Store) {
				rr := mqtttest.NewRecorder()
				ctx, conn := mqtttest.NewTestClientContext()
				defer conn.Close()

				s.ServeMessage(rr, &mqtt.Message{
					Payload: &mqtt.ConnectRequest{Version: 5},
					Context: ctx,
				})

				res := rr.Message.Payload.(*mqtt.ConnectResponse)
				require.Equal(t, mqtt.Success, res.ReasonCode)
				require.NotEmpty(t, res.Properties[mqtt.AssignedClientIdentifier])
			},
		},
		{
			name: "assigned client identifiers are unique",
			test: func(t *testing.T, s *store.Store) {
				ids := map[string]bool{}
				for i := 0; i < 3; i++ {
					rr := mqtttest.NewRecorder()
					ctx, conn := mqtttest.NewTestClientContext()
					defer conn.Close()
					s.ServeMessage(rr, &mqtt.Message{
						Payload: &mqtt.ConnectRequest{Version: 5, CleanSession: true},
						Context: ctx,
					})
					ids[mqtt.ClientFromContext(ctx).ClientId] = true
				}
				require.Len(t, ids, 3)
			},
		},
		{
			name: "clientId longer than 23 characters is accepted",
			test: func(t *testing.T, s *store.Store) {
				rr := mqtttest.NewRecorder()
				s.ServeMessage(rr, &mqtt.Message{
					Payload: &mqtt.ConnectRequest{
						ClientId: strings.Repeat("a", 24),
					},
				})
				res := rr.Message.Payload.(*mqtt.ConnectResponse)
				require.Equal(t, mqtt.Success, res.ReasonCode)
			},
		},
		{
			name: "given clientId is not reported as assigned",
			test: func(t *testing.T, s *store.Store) {
				rr := mqtttest.NewRecorder()
				s.ServeMessage(rr, &mqtt.Message{
					Payload: &mqtt.ConnectRequest{Version: 5, ClientId: "foo"},
				})
				res := rr.Message.Payload.(*mqtt.ConnectResponse)
				require.NotContains(t, res.Properties, mqtt.AssignedClientIdentifier)
			},
		},
		{
			name: "no session",
			test: func(t *testing.T, s *store.Store) {
				rr := mqtttest.NewRecorder()
				s.ServeMessage(rr, &mqtt.Message{
					Payload: &mqtt.ConnectRequest{
						ClientId: "foo",
					},
				})
				res := rr.Message.Payload.(*mqtt.ConnectResponse)
				require.False(t, res.SessionPresent, "SessionPresent should be false")
			},
		},
		{
			name: "with session",
			test: func(t *testing.T, s *store.Store) {
				rr := mqtttest.NewRecorder()
				s.ServeMessage(rr, &mqtt.Message{
					Payload: &mqtt.ConnectRequest{
						ClientId: "foo",
					},
				})
				res := rr.Message.Payload.(*mqtt.ConnectResponse)
				require.False(t, res.SessionPresent, "SessionPresent should be false")

				s.ServeMessage(rr, &mqtt.Message{
					Payload: &mqtt.ConnectRequest{
						ClientId: "foo",
					},
				})
				res = rr.Message.Payload.(*mqtt.ConnectResponse)
				require.True(t, res.SessionPresent, "SessionPresent should be true")
			},
		},
		{
			name: "clean session",
			test: func(t *testing.T, s *store.Store) {
				rr := mqtttest.NewRecorder()
				s.ServeMessage(rr, &mqtt.Message{
					Payload: &mqtt.ConnectRequest{
						ClientId: "foo",
					},
				})
				res := rr.Message.Payload.(*mqtt.ConnectResponse)
				require.False(t, res.SessionPresent, "SessionPresent should be false")

				s.ServeMessage(rr, &mqtt.Message{
					Payload: &mqtt.ConnectRequest{
						CleanSession: true,
						ClientId:     "foo",
					},
				})
				res = rr.Message.Payload.(*mqtt.ConnectResponse)
				require.False(t, res.SessionPresent, "SessionPresent should be false")
			},
		},
		{
			name: "unknown topic",
			test: func(t *testing.T, s *store.Store) {
				rr := mqtttest.NewRecorder()
				s.ServeMessage(rr, &mqtt.Message{
					Payload: &mqtt.ConnectRequest{
						Version:  5,
						ClientId: "foo",
						WillFlag: true,
						Topic:    "foo",
						Message:  []byte("bar"),
					},
				})
				res := rr.Message.Payload.(*mqtt.ConnectResponse)
				require.Equal(t, mqtt.ErrTopicNameInvalid, res.ReasonCode)
			},
		},
		{
			name: "topic exists",
			test: func(t *testing.T, s *store.Store) {
				s.Update(asyncapi3test.NewConfig(asyncapi3test.WithChannel("foo")))

				rr := mqtttest.NewRecorder()
				s.ServeMessage(rr, &mqtt.Message{
					Payload: &mqtt.ConnectRequest{
						ClientId: "foo",
						WillFlag: true,
						Topic:    "foo",
						Message:  []byte("bar"),
					},
				})
				res := rr.Message.Payload.(*mqtt.ConnectResponse)
				require.Equal(t, mqtt.Success, res.ReasonCode)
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

func TestConnect_RejectedClientIdentifierIsAFailedEvent(t *testing.T) {
	eh := &eventstest.Handler{}
	s := newQosStoreWith(t, time.Second, enginetest.NewEngine(), eh)

	s.ServeMessage(mqtttest.NewRecorder(), &mqtt.Message{Payload: &mqtt.ConnectRequest{Version: 4}})

	evts := eh.GetEvents(events.NewTraits().WithNamespace("mqtt"))
	require.Len(t, evts, 1)
	require.Equal(t,
		events.Rejected("empty client identifier requires CleanSession=1"),
		evts[0].Data.(events.FailureReporter).Failure())
}

func TestConnect_AcceptedIsNoFailure(t *testing.T) {
	eh := &eventstest.Handler{}
	s := newQosStoreWith(t, time.Second, enginetest.NewEngine(), eh)
	device := newClient("device", s)
	defer device.close()

	device.connect()

	evts := eh.GetEvents(events.NewTraits().WithNamespace("mqtt"))
	require.Len(t, evts, 1)
	require.Nil(t, evts[0].Data.(events.FailureReporter).Failure())
}

// writerFunc is a MessageWriter that lets a test look at the state of the store while the CONNACK is written.
type writerFunc func(msg *mqtt.Message) error

func (f writerFunc) Write(msg *mqtt.Message) error { return f(msg) }

// emitterFunc is an event emitter whose MQTT handler runs the function.
type emitterFunc struct {
	common.EventEmitter
	run func()
}

func (e emitterFunc) EmitMqtt(string, *common.MqttMessageEvent) []*common.Action {
	e.run()
	return nil
}

// requireClosed checks that the store closed the connection of c, the peer of the pipe reads EOF.
func requireClosed(t *testing.T, c *client) {
	t.Helper()
	_ = c.conn.SetReadDeadline(time.Now().Add(time.Second))
	_, err := c.conn.Read(make([]byte, 1))
	require.ErrorIs(t, err, io.EOF, "connection is still open")
}

func isClosed(c *client) bool {
	_ = c.conn.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
	_, err := c.conn.Read(make([]byte, 1))
	return err == io.EOF
}

func connectPersistent(c *client, will string) *mqtttest.MessageRecorder {
	connect := &mqtt.ConnectRequest{ClientId: c.clientCtx.ClientId}
	if will != "" {
		connect.WillFlag, connect.Topic, connect.Message = true, "foo", []byte(will)
	}
	return c.send(&mqtt.Message{Payload: connect, Context: c.ctx})
}

// A second CONNECT with the same client id ends the first connection (MQTT 3.1.1 3.1.4, MQTT 5 3.1.4).
func TestConnect_TakeOver(t *testing.T) {
	t.Run("the first connection is closed before the CONNACK", func(t *testing.T) {
		s, _, _ := newWillStore(t)
		first := newClient("device", s)
		defer first.close()
		connectPersistent(first, "")
		second := newClient("device", s)
		defer second.close()

		closedAtConnack := false
		s.ServeMessage(writerFunc(func(msg *mqtt.Message) error {
			closedAtConnack = isClosed(first)
			return nil
		}), &mqtt.Message{Payload: &mqtt.ConnectRequest{ClientId: "device"}, Context: second.ctx})

		require.True(t, closedAtConnack)
	})

	t.Run("an MQTT 5 client is told why", func(t *testing.T) {
		s, _, _ := newWillStore(t)
		first := newClient("device", s)
		defer first.close()
		first.clientCtx.ProtocolVersion = 5
		connectPersistent(first, "")
		second := newClient("device", s)
		defer second.close()

		received := make(chan *mqtt.Message, 1)
		go func() {
			_ = first.conn.SetReadDeadline(time.Now().Add(3 * time.Second))
			res := &mqtt.Message{}
			if err := res.Read(first.conn, first.clientCtx); err == nil {
				received <- res
			}
		}()
		connectPersistent(second, "")

		select {
		case msg := <-received:
			require.Equal(t, mqtt.DisconnectSessionTakenOver, msg.Payload.(*mqtt.DisconnectRequest).Reason)
		case <-time.After(3 * time.Second):
			t.Fatal("no DISCONNECT")
		}
	})

	t.Run("the CONNACK comes before the queued messages", func(t *testing.T) {
		s := newQosStore(t, time.Hour)
		first := newClient("device", s)
		defer first.close()
		connectPersistent(first, "")
		first.subscribe("/foo/bar", 1)
		publisher := newClient("publisher", s)
		defer publisher.close()
		publisher.connect()
		publisher.publishAt("/foo/bar", 1, 1, false)
		// sent, but never acknowledged: the new connection gets it again
		first.receiveMessage(t)

		second := newClient("device", s)
		defer second.close()
		readableAtConnack := true
		done := make(chan struct{})
		go func() {
			defer close(done)
			s.ServeMessage(writerFunc(func(msg *mqtt.Message) error {
				_ = second.conn.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
				_, err := second.conn.Read(make([]byte, 1))
				readableAtConnack = err == nil
				// the queued messages follow, a pipe blocks until somebody reads
				_ = second.conn.SetReadDeadline(time.Time{})
				go func() { _, _ = io.Copy(io.Discard, second.conn) }()
				return nil
			}), &mqtt.Message{Payload: &mqtt.ConnectRequest{ClientId: "device"}, Context: second.ctx})
		}()

		<-done
		require.False(t, readableAtConnack, "a packet reached the client before its CONNACK")
	})

	t.Run("the will of the first connection is published, a retained online of the new client stays", func(t *testing.T) {
		s, observer, _ := newWillStore(t)
		first := newClient("device", s)
		defer first.close()
		connectPersistent(first, "offline")
		second := newClient("device", s)
		defer second.close()
		received := readAfter(observer, 0, 2)

		connectPersistent(second, "")
		publishRetained(second, "foo", []byte("online"))

		topic, _ := s.Topic("foo")
		require.Equal(t, []byte("online"), topic.Retained.Data)
		require.Equal(t, "offline", <-received)
		require.Equal(t, "online", <-received)
	})

	t.Run("the new session keeps its subscriptions and its will", func(t *testing.T) {
		s, observer, _ := newWillStore(t)
		first := newClient("device", s)
		defer first.close()
		connectPersistent(first, "")
		first.subscribe("second", 0)
		second := newClient("device", s)
		defer second.close()

		rr := connectPersistent(second, "new will")

		require.True(t, rr.Message.Payload.(*mqtt.ConnectResponse).SessionPresent)
		_, _ = s.Publish(&mqtt.PublishRequest{Topic: "second", Data: []byte("hi")}, store.PublishArgs{})
		require.Equal(t, []byte("hi"), receive(t, second).Data)
		requireNoMessage(t, observer)
		s.ConnectionClosed(second.clientCtx, nil)
		require.Equal(t, []byte("new will"), receive(t, observer).Data)
	})

	t.Run("a session that ends with its connection is not resumed", func(t *testing.T) {
		s := newQosStore(t, time.Second)
		first := newClient("device", s)
		defer first.close()
		first.clientCtx.ProtocolVersion = 5
		first.send(&mqtt.Message{Payload: &mqtt.ConnectRequest{ClientId: "device", Version: 5}, Context: first.ctx})
		first.subscribe("/foo/bar", 1)
		go func() { _, _ = io.Copy(io.Discard, first.conn) }()
		second := newClient("device", s)
		defer second.close()

		rr := connectPersistent(second, "")

		require.False(t, rr.Message.Payload.(*mqtt.ConnectResponse).SessionPresent)
		require.Len(t, s.Clients(), 1)
		_, _ = s.Publish(&mqtt.PublishRequest{Topic: "/foo/bar", Data: []byte("hi")}, store.PublishArgs{})
		requireNoMessage(t, second)
	})

	t.Run("is logged with the client id", func(t *testing.T) {
		s, _, eh := newWillStore(t)
		first := newClient("device", s)
		defer first.close()
		connectPersistent(first, "")
		second := newClient("device", s)
		defer second.close()

		connectPersistent(second, "")

		evts := eh.GetEvents(events.NewTraits().WithNamespace("mqtt").With("type", "request").With("clientId", "device"))
		require.Len(t, evts, 3, "connect, take-over, connect")
		req := evts[1].Data.(*store.RequestLogEvent)
		require.Equal(t, mqtt.DisconnectSessionTakenOver, req.Request.(*store.DisconnectRequest).Reason)
		require.NotNil(t, req.Failure())
	})

	t.Run("a rejected CONNECT leaves the first connection alone", func(t *testing.T) {
		s, observer, _ := newWillStore(t)
		first := newClient("device", s)
		defer first.close()
		connectPersistent(first, "offline")
		second := newClient("device", s)
		defer second.close()

		second.send(&mqtt.Message{Payload: &mqtt.ConnectRequest{ClientId: "device", WillFlag: true, Topic: "unknown", Message: []byte("x")}, Context: second.ctx})

		requireClosed(t, second)
		require.False(t, isClosed(first))
		requireNoMessage(t, observer)
		s.ConnectionClosed(second.clientCtx, nil)
		requireNoMessage(t, observer)
		s.ConnectionClosed(first.clientCtx, nil)
		require.Equal(t, []byte("offline"), receive(t, observer).Data)
	})

	t.Run("a reconnect after a DISCONNECT is no take-over", func(t *testing.T) {
		s, _, eh := newWillStore(t)
		first := newClient("device", s)
		defer first.close()
		connectPersistent(first, "")
		disconnect(first, mqtt.DisconnectNormal)
		second := newClient("device", s)
		defer second.close()

		connectPersistent(second, "")

		require.False(t, isClosed(first), "the store doesn't touch a connection that said goodbye")
		for _, evt := range eh.GetEvents(events.NewTraits().WithNamespace("mqtt").With("type", "request")) {
			if req, ok := evt.Data.(*store.RequestLogEvent).Request.(*store.DisconnectRequest); ok {
				require.NotEqual(t, mqtt.DisconnectSessionTakenOver, req.Reason)
			}
		}
	})

	t.Run("a delivery between the CONNACK and the resume is not sent again", func(t *testing.T) {
		// While the will is handled, the new connection is attached and the resume has not started.
		// The handler publishes another message and waits until it is delivered to the new connection.
		var s *store.Store
		received := make(chan *mqtt.Message, 10)
		var started atomic.Bool
		emitter := emitterFunc{run: func() {
			// the publish below calls the handler again
			if started.CompareAndSwap(false, true) {
				_, _ = s.Publish(&mqtt.PublishRequest{Topic: "/foo/bar", Data: []byte("gap")}, store.PublishArgs{QoS: 1})
				deadline := time.Now().Add(time.Second)
				for len(received) == 0 && time.Now().Before(deadline) {
					time.Sleep(time.Millisecond)
				}
				if len(received) == 0 {
					t.Error("message not delivered during the gap")
				}
			}
		}}
		s = newQosStoreWith(t, time.Hour, emitter, &eventstest.Handler{})
		first := newClient("device", s)
		defer first.close()
		first.send(&mqtt.Message{Payload: &mqtt.ConnectRequest{
			ClientId: "device", WillFlag: true, Topic: "/foo/bar", Message: []byte("will"), WillQoS: 1,
		}, Context: first.ctx})
		first.subscribe("/foo/bar", 1)
		second := newClient("device", s)
		defer second.close()
		go func() {
			for {
				msg := &mqtt.Message{}
				if err := msg.Read(second.conn, second.clientCtx); err != nil {
					return
				}
				received <- msg
			}
		}()

		connectPersistent(second, "")

		// the message of the gap and the will, each of them once and without DUP
		var got []string
		for i := 0; i < 2; i++ {
			select {
			case msg := <-received:
				require.False(t, msg.Header.Dup, "sent again %v id %v", msg.Payload.(*mqtt.PublishRequest).Data, msg.Payload.(*mqtt.PublishRequest).MessageId)
				got = append(got, string(msg.Payload.(*mqtt.PublishRequest).Data))
			case <-time.After(time.Second):
				t.Fatalf("expected two messages, got %v", got)
			}
		}
		require.ElementsMatch(t, []string{"gap", "will"}, got)
		select {
		case msg := <-received:
			t.Fatalf("message sent again: dup=%v %v", msg.Header.Dup, msg.Payload)
		case <-time.After(300 * time.Millisecond):
		}
	})

	t.Run("two CONNECTs at the same time leave one connection", func(t *testing.T) {
		for i := 0; i < 20; i++ {
			s, observer, _ := newWillStore(t)
			// a subscriber that doesn't read delays the CONNECT, see takeOverWaitLimit
			received := readAfter(observer, 0, 2)
			clients := []*client{newClient("device", s), newClient("device", s)}
			wills := []string{"will of a", "will of b"}
			var wg sync.WaitGroup
			for n, c := range clients {
				wg.Add(1)
				go func() {
					defer wg.Done()
					connectPersistent(c, wills[n])
				}()
			}
			wg.Wait()

			closed := isClosed(clients[0])
			require.NotEqual(t, closed, isClosed(clients[1]), "exactly one connection is left")
			require.Len(t, s.Clients(), 2, "observer and device")
			loser := 0
			if !closed {
				loser = 1
			}
			require.Equal(t, wills[loser], <-received)
			select {
			case extra := <-received:
				t.Fatalf("no further message expected, got %q", extra)
			case <-time.After(100 * time.Millisecond):
			}
			for _, c := range clients {
				c.close()
			}
		}
	})
}

// A packet that arrives late from a connection that was taken over must not touch the new session.
func TestLatePacketsOfATakenOverConnection(t *testing.T) {
	// takeOver returns the old and the new connection of "device", a QoS 1 subscriber of /foo/bar
	// with an unacknowledged message of id 1.
	takeOver := func(t *testing.T) (s *store.Store, old *client, current *client) {
		s = newQosStore(t, time.Hour)
		old = newClient("device", s)
		t.Cleanup(old.close)
		connectPersistent(old, "")
		old.subscribe("/foo/bar", 1)
		publisher := newClient("publisher", s)
		t.Cleanup(publisher.close)
		publisher.connect()
		publisher.publishAt("/foo/bar", 1, 1, false)
		old.receiveMessage(t)

		current = newClient("device", s)
		t.Cleanup(current.close)
		connected := current.connectAsync()
		current.receiveMessage(t)
		<-connected
		return s, old, current
	}

	t.Run("SUBSCRIBE", func(t *testing.T) {
		s, old, _ := takeOver(t)

		rr := old.send(&mqtt.Message{
			Payload: &mqtt.SubscribeRequest{MessageId: 2, Topics: []mqtt.SubscribeTopic{{Name: "other", QoS: 1}}},
			Context: old.ctx,
		})

		require.Nil(t, rr.Message)
		for _, c := range s.Clients() {
			if c.Id == "device" {
				require.False(t, c.Unsubscribe("other"), "the new session has no subscription of the old connection")
			}
		}
	})

	t.Run("UNSUBSCRIBE", func(t *testing.T) {
		s, old, current := takeOver(t)

		rr := old.send(&mqtt.Message{
			Payload: &mqtt.UnsubscribeRequest{MessageId: 2, Topics: []string{"/foo/bar"}},
			Context: old.ctx,
		})

		require.Nil(t, rr.Message)
		publisher := newClient("publisher2", s)
		defer publisher.close()
		publisher.connect()
		publisher.publishAt("/foo/bar", 1, 2, false)
		require.Equal(t, mqtt.PUBLISH, current.receiveMessage(t).Header.Type, "the new session is still subscribed")
	})

	t.Run("PUBLISH", func(t *testing.T) {
		s, old, current := takeOver(t)

		rr := old.publishAt("/foo/bar", 1, 7, false)

		require.Nil(t, rr.Message, "no PUBACK")
		current.requireNothingReceived(t)
		topic, _ := s.Topic("/foo/bar")
		require.Nil(t, topic.Retained)
	})

	t.Run("PINGREQ", func(t *testing.T) {
		_, old, _ := takeOver(t)

		rr := old.send(&mqtt.Message{Payload: &mqtt.PingRequest{}, Context: old.ctx})

		require.Nil(t, rr.Message, "no PINGRESP")
	})

	t.Run("PUBACK doesn't acknowledge a delivery of the new session", func(t *testing.T) {
		s, old, current := takeOver(t)

		rr := old.acknowledge(mqtt.PUBACK, 1)
		require.Nil(t, rr.Message)

		for _, c := range s.Clients() {
			if c.Id == "device" {
				go c.ResendInflight(0)
			}
		}
		resent := current.receiveMessage(t)
		require.True(t, resent.Header.Dup, "the message is still waiting for its PUBACK")
	})

	t.Run("a connection that never connected", func(t *testing.T) {
		s := newQosStore(t, time.Hour)
		stranger := newClient("stranger", s)
		defer stranger.close()

		require.NotPanics(t, func() {
			stranger.publishAt("/foo/bar", 1, 1, false)
			stranger.acknowledge(mqtt.PUBACK, 1)
			stranger.send(&mqtt.Message{Payload: &mqtt.PingRequest{}, Context: stranger.ctx})
			stranger.send(&mqtt.Message{Payload: &mqtt.UnsubscribeRequest{Topics: []string{"/foo/bar"}}, Context: stranger.ctx})
		})
	})
}

// readAfter reads n PUBLISH packets of c, the first one after the delay.
func readAfter(c *client, delay time.Duration, n int) <-chan string {
	received := make(chan string, n)
	go func() {
		time.Sleep(delay)
		for i := 0; i < n; i++ {
			res := &mqtt.Message{}
			if err := res.Read(c.conn, c.clientCtx); err != nil {
				return
			}
			received <- string(res.Payload.(*mqtt.PublishRequest).Data)
		}
	}()
	return received
}

// A connected subscriber must get the will of the first connection before the next message of the
// new client. Every publish is delivered on a goroutine of its own, so the CONNECT waits until the will
// is delivered, before the client can send its next packet.
func TestConnect_TakeOverWaitsUntilTheOldWillIsDelivered(t *testing.T) {
	s, observer, _ := newWillStore(t)
	first := newClient("device", s)
	defer first.close()
	connectPersistent(first, "offline")
	second := newClient("device", s)
	defer second.close()
	received := readAfter(observer, 300*time.Millisecond, 2)

	start := time.Now()
	connectPersistent(second, "")
	waited := time.Since(start)
	publishRetained(second, "foo", []byte("online"))

	require.GreaterOrEqual(t, waited, 250*time.Millisecond, "the CONNECT didn't wait for the delivery of the will")
	require.Equal(t, "offline", <-received)
	require.Equal(t, "online", <-received)
}

// A subscriber that doesn't read must not block the new client for longer than the limit.
func TestConnect_TakeOverWaitsAtMostTwoSecondsForASubscriberThatDoesNotRead(t *testing.T) {
	s, _, _ := newWillStore(t)
	first := newClient("device", s)
	defer first.close()
	connectPersistent(first, "offline")
	second := newClient("device", s)
	defer second.close()

	start := time.Now()
	connectPersistent(second, "")
	waited := time.Since(start)

	require.GreaterOrEqual(t, waited, 1500*time.Millisecond)
	require.Less(t, waited, 4*time.Second)
}
