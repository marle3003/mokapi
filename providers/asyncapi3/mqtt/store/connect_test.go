package store_test

import (
	"io"
	"mokapi/engine/enginetest"
	"mokapi/mqtt"
	"mokapi/mqtt/mqtttest"
	"mokapi/providers/asyncapi3/asyncapi3test"
	"mokapi/providers/asyncapi3/mqtt/store"
	"mokapi/runtime/events"
	"mokapi/runtime/events/eventstest"
	"mokapi/runtime/monitor"
	"strings"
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
